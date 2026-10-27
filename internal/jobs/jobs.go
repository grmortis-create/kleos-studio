// Package jobs runs background work with progress reporting and publishes
// live events (job updates, activity, entity changes) to subscribers (SSE).
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"time"

	"kleos/internal/model"
)

// Persister saves jobs (implemented by store.Store).
type Persister interface {
	SaveJob(ctx context.Context, j *model.Job) error
}

// Event is a live event sent to the UI.
type Event struct {
	Type string `json:"type"` // job | activity | creator | video | suggestion | ping
	Data any    `json:"data"`
}

// Hub fans events out to subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// NewHub creates a hub.
func NewHub() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

// Subscribe returns a channel of events and a cancel func.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

// Publish sends an event to every subscriber (drops it for slow ones).
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// Ctl is given to a running job to report progress.
type Ctl struct {
	m   *Manager
	job *model.Job
	mu  *sync.Mutex
}

// Progress sets progress (0-1) and a message.
func (c *Ctl) Progress(p float64, msg string) {
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	c.mu.Lock()
	c.job.Progress = p
	if msg != "" {
		c.job.Message = msg
	}
	snap := *c.job
	c.mu.Unlock()
	c.m.emit(&snap, false)
}

// Message sets only the message.
func (c *Ctl) Message(msg string) {
	c.mu.Lock()
	c.job.Message = msg
	snap := *c.job
	c.mu.Unlock()
	c.m.emit(&snap, false)
}

// Job returns a copy of the job.
func (c *Ctl) Job() model.Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	return *c.job
}

// Func is the work of a job. The returned value becomes Job.Result (JSON).
type Func func(ctx context.Context, c *Ctl) (any, error)

type running struct {
	job    *model.Job
	mu     sync.Mutex
	cancel context.CancelFunc
}

// Manager schedules jobs with per-type concurrency limits.
type Manager struct {
	hub         *Hub
	persist     Persister
	mu          sync.Mutex
	active      map[string]*running
	limits      map[string]chan struct{}
	base        context.Context
	stop        context.CancelFunc
	wg          sync.WaitGroup
	lastPersist map[string]time.Time
}

// NewManager creates a manager. limits maps job type -> max concurrent jobs
// (types not listed get 3).
func NewManager(hub *Hub, persist Persister, limits map[string]int) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{hub: hub, persist: persist, active: map[string]*running{}, limits: map[string]chan struct{}{},
		base: ctx, stop: cancel, lastPersist: map[string]time.Time{}}
	for t, n := range limits {
		if n < 1 {
			n = 1
		}
		m.limits[t] = make(chan struct{}, n)
	}
	return m
}

func (m *Manager) sem(typ string) chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.limits[typ]
	if !ok {
		s = make(chan struct{}, 3)
		m.limits[typ] = s
	}
	return s
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start queues a job and returns it immediately.
func (m *Manager) Start(typ, title string, meta model.Job, fn Func) model.Job {
	job := meta
	job.ID = newID()
	job.Type = typ
	job.Title = title
	job.Status = model.JobQueued
	job.CreatedAt = time.Now().UTC()
	ctx, cancel := context.WithCancel(m.base)
	r := &running{job: &job, cancel: cancel}
	m.mu.Lock()
	m.active[job.ID] = r
	m.mu.Unlock()
	m.emit(&job, true)

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer cancel()
		sem := m.sem(typ)
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			m.finish(r, nil, ctx.Err())
			return
		}
		defer func() { <-sem }()

		now := time.Now().UTC()
		r.mu.Lock()
		r.job.Status = model.JobRunning
		r.job.StartedAt = &now
		if r.job.Message == "" {
			r.job.Message = "Started"
		}
		snap := *r.job
		r.mu.Unlock()
		m.emit(&snap, true)

		var result any
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("internal error: %v", p)
					log.Printf("job %s panic: %v\n%s", job.ID, p, debug.Stack())
				}
			}()
			result, err = fn(ctx, &Ctl{m: m, job: r.job, mu: &r.mu})
		}()
		m.finish(r, result, err)
	}()
	return job
}

func (m *Manager) finish(r *running, result any, err error) {
	now := time.Now().UTC()
	r.mu.Lock()
	r.job.FinishedAt = &now
	switch {
	case err != nil && (err == context.Canceled || r.job.Status == model.JobCanceled):
		r.job.Status = model.JobCanceled
		r.job.Message = "Canceled"
	case err != nil:
		r.job.Status = model.JobError
		r.job.Error = err.Error()
		r.job.Message = "Failed"
	default:
		r.job.Status = model.JobDone
		r.job.Progress = 1
		if r.job.Message == "" || r.job.Message == "Started" {
			r.job.Message = "Done"
		}
	}
	if result != nil {
		if b, e := json.Marshal(result); e == nil {
			r.job.Result = b
		}
	}
	snap := *r.job
	r.mu.Unlock()
	m.emit(&snap, true)
	m.mu.Lock()
	delete(m.active, snap.ID)
	delete(m.lastPersist, snap.ID)
	m.mu.Unlock()
}

// emit publishes a job event and persists it (throttled while running).
func (m *Manager) emit(j *model.Job, force bool) {
	m.hub.Publish(Event{Type: "job", Data: j})
	if m.persist == nil {
		return
	}
	m.mu.Lock()
	last := m.lastPersist[j.ID]
	due := force || time.Since(last) > 2*time.Second
	if due {
		m.lastPersist[j.ID] = time.Now()
	}
	m.mu.Unlock()
	if due {
		if err := m.persist.SaveJob(context.Background(), j); err != nil {
			log.Printf("persist job %s: %v", j.ID, err)
		}
	}
}

// Cancel stops a queued or running job.
func (m *Manager) Cancel(id string) bool {
	m.mu.Lock()
	r, ok := m.active[id]
	m.mu.Unlock()
	if !ok {
		return false
	}
	r.mu.Lock()
	r.job.Status = model.JobCanceled
	r.mu.Unlock()
	r.cancel()
	return true
}

// Active returns copies of queued and running jobs.
func (m *Manager) Active() []model.Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.Job, 0, len(m.active))
	for _, r := range m.active {
		r.mu.Lock()
		out = append(out, *r.job)
		r.mu.Unlock()
	}
	return out
}

// Get returns an active job.
func (m *Manager) Get(id string) (model.Job, bool) {
	m.mu.Lock()
	r, ok := m.active[id]
	m.mu.Unlock()
	if !ok {
		return model.Job{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return *r.job, true
}

// Shutdown cancels all jobs and waits up to timeout.
func (m *Manager) Shutdown(timeout time.Duration) {
	m.stop()
	done := make(chan struct{})
	go func() { m.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}
