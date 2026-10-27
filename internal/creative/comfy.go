package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// comfyPollInterval is how often /history is polled (a var for tests).
var comfyPollInterval = 1500 * time.Millisecond

const (
	comfyMaxRun      = 45 * time.Minute // hard cap for one prompt (video can be slow)
	comfyMaxDownload = 2 << 30          // 2 GB per output file
)

// ComfyStatus describes the ComfyUI server.
type ComfyStatus struct {
	Online       bool     `json:"online"`
	URL          string   `json:"url"`
	Version      string   `json:"version,omitempty"`
	Device       string   `json:"device,omitempty"`
	VRAMTotalMB  int      `json:"vramTotalMb"`
	VRAMFreeMB   int      `json:"vramFreeMb"`
	QueueRunning int      `json:"queueRunning"`
	QueuePending int      `json:"queuePending"`
	Checkpoints  []string `json:"checkpoints"`
	Error        string   `json:"error,omitempty"`
}

type comfySystemStats struct {
	System struct {
		ComfyUIVersion string `json:"comfyui_version"`
		PythonVersion  string `json:"python_version"`
		PytorchVersion string `json:"pytorch_version"`
		OS             string `json:"os"`
	} `json:"system"`
	Devices []struct {
		Name      string  `json:"name"`
		Type      string  `json:"type"`
		VRAMTotal float64 `json:"vram_total"`
		VRAMFree  float64 `json:"vram_free"`
	} `json:"devices"`
}

type comfyQueue struct {
	Running []json.RawMessage `json:"queue_running"`
	Pending []json.RawMessage `json:"queue_pending"`
}

// ComfyStatus checks the ComfyUI server (2.5 s timeout per request).
func (s *Service) ComfyStatus(ctx context.Context) ComfyStatus {
	cfg := s.conf()
	st := ComfyStatus{URL: cfg.ComfyURL, Checkpoints: []string{}}
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()

	var stats comfySystemStats
	if err := getJSON(ctx, cfg.HTTP, cfg.ComfyURL+"/system_stats", &stats); err != nil {
		st.Error = offlineErr("ComfyUI", cfg.ComfyURL, err).Error()
		return st
	}
	st.Online = true
	st.Version = stats.System.ComfyUIVersion
	if len(stats.Devices) > 0 {
		d := stats.Devices[0]
		st.Device = firstNonEmpty(d.Name, d.Type)
		st.VRAMTotalMB = int(d.VRAMTotal / (1 << 20))
		st.VRAMFreeMB = int(d.VRAMFree / (1 << 20))
	}
	var wg sync.WaitGroup
	var q comfyQueue
	var qErr, ckErr error
	var ckpts []string
	wg.Add(2)
	go func() {
		defer wg.Done()
		qErr = getJSON(ctx, cfg.HTTP, cfg.ComfyURL+"/queue", &q)
	}()
	go func() {
		defer wg.Done()
		ckpts, ckErr = comfyCheckpoints(ctx, cfg)
	}()
	wg.Wait()
	if qErr == nil {
		st.QueueRunning, st.QueuePending = len(q.Running), len(q.Pending)
	}
	if ckErr == nil {
		st.Checkpoints = ckpts
	} else if st.Error == "" {
		st.Error = "checkpoints: " + ckErr.Error()
	}
	return st
}

// comfyCheckpoints lists ckpt_name options of CheckpointLoaderSimple.
func comfyCheckpoints(ctx context.Context, cfg Config) ([]string, error) {
	var info map[string]struct {
		Input struct {
			Required map[string]json.RawMessage `json:"required"`
		} `json:"input"`
	}
	if err := getJSON(ctx, cfg.HTTP, cfg.ComfyURL+"/object_info/CheckpointLoaderSimple", &info); err != nil {
		return nil, err
	}
	return parseComboOptions(info["CheckpointLoaderSimple"].Input.Required["ckpt_name"]), nil
}

// parseComboOptions reads a COMBO input spec: either [[opt, ...], {...}] or
// the newer ["COMBO", {"options": [...]}].
func parseComboOptions(raw json.RawMessage) []string {
	out := []string{}
	var spec []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &spec) != nil || len(spec) == 0 {
		return out
	}
	var opts []string
	if json.Unmarshal(spec[0], &opts) == nil {
		return append(out, opts...)
	}
	if len(spec) > 1 {
		var cfg struct {
			Options []string `json:"options"`
		}
		if json.Unmarshal(spec[1], &cfg) == nil {
			return append(out, cfg.Options...)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Running workflows
// ---------------------------------------------------------------------------

// Output is one file produced by a workflow.
type Output struct {
	File string `json:"file"`
	URL  string `json:"url"`
	Kind string `json:"kind"` // image | video
}

// comfyFile is one output reported by /history.
type comfyFile struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
	Kind      string `json:"-"`
	Node      string `json:"-"`
}

// comfyHistory is one /history/<id> entry.
type comfyHistory struct {
	Outputs map[string]map[string]json.RawMessage `json:"outputs"`
	Status  struct {
		StatusStr string              `json:"status_str"`
		Completed bool                `json:"completed"`
		Messages  [][]json.RawMessage `json:"messages"`
	} `json:"status"`
}

var videoExts = map[string]bool{".mp4": true, ".webm": true, ".mov": true, ".mkv": true, ".gif": true, ".avi": true}

// parseHistory finds the entry of promptID in a /history response. found is
// false while the prompt has not finished. On an execution error err is set.
func parseHistory(raw []byte, promptID string) (files []comfyFile, found bool, err error) {
	var all map[string]comfyHistory
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, false, fmt.Errorf("decode history: %w", err)
	}
	h, ok := all[promptID]
	if !ok {
		return nil, false, nil
	}
	if h.Status.StatusStr == "error" {
		return nil, true, historyError(h)
	}
	nodeIDs := make([]string, 0, len(h.Outputs))
	for id := range h.Outputs {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	var temp []comfyFile
	for _, id := range nodeIDs {
		out := h.Outputs[id]
		animated := false
		if a, ok := out["animated"]; ok {
			var flags []bool
			if json.Unmarshal(a, &flags) == nil {
				for _, f := range flags {
					animated = animated || f
				}
			}
		}
		keys := make([]string, 0, len(out))
		for k := range out {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var items []comfyFile
			if json.Unmarshal(out[k], &items) != nil {
				continue // not a file list (e.g. "text", "animated")
			}
			for _, f := range items {
				if f.Filename == "" {
					continue
				}
				f.Node = id
				ext := strings.ToLower(path.Ext(f.Filename))
				f.Kind = "image"
				if videoExts[ext] || k == "video" || k == "videos" || k == "gifs" || animated {
					f.Kind = "video"
				}
				if f.Type == "temp" {
					temp = append(temp, f)
				} else {
					files = append(files, f)
				}
			}
		}
	}
	if len(files) == 0 {
		files = temp // only previews (e.g. PreviewImage graphs)
	}
	return files, true, nil
}

// historyError extracts the execution_error message of a failed prompt.
func historyError(h comfyHistory) error {
	for _, m := range h.Status.Messages {
		if len(m) < 2 {
			continue
		}
		var kind string
		if json.Unmarshal(m[0], &kind) != nil || kind != "execution_error" {
			continue
		}
		var e struct {
			NodeID           string `json:"node_id"`
			NodeType         string `json:"node_type"`
			ExceptionMessage string `json:"exception_message"`
			ExceptionType    string `json:"exception_type"`
		}
		if json.Unmarshal(m[1], &e) == nil {
			return fmt.Errorf("ComfyUI node %s (%s) failed: %s", e.NodeID, e.NodeType, truncate(firstNonEmpty(e.ExceptionMessage, e.ExceptionType), 400))
		}
	}
	return errors.New("ComfyUI execution failed")
}

// promptError formats a rejected /prompt (validation errors per node).
func promptError(body string) error {
	var r struct {
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Details string `json:"details"`
		} `json:"error"`
		NodeErrors map[string]struct {
			ClassType string `json:"class_type"`
			Errors    []struct {
				Message string `json:"message"`
				Details string `json:"details"`
			} `json:"errors"`
		} `json:"node_errors"`
	}
	if json.Unmarshal([]byte(body), &r) != nil || r.Error == nil {
		return fmt.Errorf("ComfyUI rejected the workflow: %s", truncate(body, 400))
	}
	parts := []string{strings.TrimSpace(r.Error.Message + " " + r.Error.Details)}
	ids := make([]string, 0, len(r.NodeErrors))
	for id := range r.NodeErrors {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ne := r.NodeErrors[id]
		for _, e := range ne.Errors {
			parts = append(parts, fmt.Sprintf("node %s (%s): %s %s", id, ne.ClassType, e.Message, e.Details))
		}
	}
	return fmt.Errorf("ComfyUI rejected the workflow: %s", truncate(strings.Join(parts, "; "), 800))
}

// comfyEvent is one websocket message.
type comfyEvent struct {
	Type string `json:"type"`
	Data struct {
		PromptID string  `json:"prompt_id"`
		Node     *string `json:"node"`
		Value    float64 `json:"value"`
		Max      float64 `json:"max"`
		Status   *struct {
			ExecInfo struct {
				QueueRemaining int `json:"queue_remaining"`
			} `json:"exec_info"`
		} `json:"status"`
	} `json:"data"`
}

// RunWorkflow fills the placeholders, queues the workflow, waits for it and
// downloads the outputs into MediaDir/generated.
//
// Inputs override the template defaults. Missing seed / negative / ckpt are
// filled automatically. An input whose value is []byte, a data: URL, a
// "/media/..." URL of our media dir or a local image/video file path is
// uploaded to ComfyUI (POST /upload/image) and replaced by the uploaded name.
func (s *Service) RunWorkflow(ctx context.Context, id string, inputs map[string]any, progress Progress) ([]Output, error) {
	cfg := s.conf()
	if cfg.MediaDir == "" {
		return nil, errors.New("creative: media dir not configured")
	}
	files, err := s.executeWorkflow(ctx, cfg, id, inputs, progress)
	if err != nil {
		return nil, err
	}
	var outs []Output
	for i, f := range files {
		progress.report(0.92+0.08*float64(i)/float64(len(files)), "Downloading "+f.Filename)
		o, err := s.downloadComfyFile(ctx, cfg, f)
		if err != nil {
			return outs, err
		}
		outs = append(outs, o)
	}
	progress.report(1, fmt.Sprintf("%d output(s) ready", len(outs)))
	return outs, nil
}

// executeWorkflow runs a template and returns the output file references.
func (s *Service) executeWorkflow(ctx context.Context, cfg Config, id string, inputs map[string]any, progress Progress) ([]comfyFile, error) {
	tpl, err := s.workflow(id)
	if err != nil {
		return nil, err
	}
	progress.report(0.02, "Preparing "+tpl.Info.Name)
	values, err := s.prepareInputs(ctx, cfg, tpl, inputs)
	if err != nil {
		return nil, err
	}
	graphJSON, err := FillWorkflow(tpl.Raw, values)
	if err != nil {
		return nil, fmt.Errorf("creative: workflow %s: %w", tpl.Info.ID, err)
	}
	ctx, cancel := context.WithTimeout(ctx, comfyMaxRun)
	defer cancel()

	clientID := randomID(16)
	// Progress websocket (best effort; history polling is authoritative).
	events := make(chan comfyEvent, 64)
	wsCtx, stopWS := context.WithCancel(ctx)
	defer stopWS()
	wsURL := strings.Replace(cfg.ComfyURL, "http", "ws", 1) + "/ws?clientId=" + clientID
	if ws, err := dialWS(wsCtx, wsURL); err == nil {
		go func() {
			<-wsCtx.Done()
			ws.Close()
		}()
		go func() {
			defer close(events)
			for {
				op, msg, err := ws.ReadMessage()
				if err != nil {
					return
				}
				if op != wsOpText {
					continue // binary preview frames
				}
				var ev comfyEvent
				if json.Unmarshal(msg, &ev) != nil {
					continue
				}
				select {
				case events <- ev:
				case <-wsCtx.Done():
					return
				default: // drop when the consumer lags; polling covers completion
				}
			}
		}()
	} else {
		close(events)
	}

	promptID, err := s.queuePrompt(ctx, cfg, graphJSON, clientID)
	if err != nil {
		return nil, err
	}
	progress.report(0.08, "Queued in ComfyUI")
	files, err := s.waitPrompt(ctx, cfg, promptID, tpl, events, progress)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelPrompt(cfg, promptID)
		}
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("creative: ComfyUI finished without outputs (does the workflow have a Save node?)")
	}
	return files, nil
}

// prepareInputs merges defaults, fills automatic values and uploads images.
func (s *Service) prepareInputs(ctx context.Context, cfg Config, tpl workflowTemplate, inputs map[string]any) (map[string]any, error) {
	values := map[string]any{}
	for k, v := range tpl.Defaults {
		values[k] = v
	}
	for k, v := range inputs {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && s == "" && k != "negative" && k != "prompt" {
			continue // empty form field: keep the default
		}
		values[k] = v
	}
	need := map[string]bool{}
	for _, in := range tpl.Info.Inputs {
		need[in] = true
	}
	if need["seed"] {
		if v, ok := values["seed"]; !ok || isNegativeNumber(v) {
			values["seed"] = randomSeed()
		}
	}
	if need["negative"] {
		if _, ok := values["negative"]; !ok {
			values["negative"] = ""
		}
	}
	if need["ckpt"] {
		if _, ok := values["ckpt"]; !ok {
			cctx, cancel := context.WithTimeout(ctx, statusTimeout)
			ck, err := comfyCheckpoints(cctx, cfg)
			cancel()
			if err != nil {
				return nil, offlineErr("ComfyUI", cfg.ComfyURL, err)
			}
			if len(ck) == 0 {
				return nil, errors.New("creative: ComfyUI has no checkpoints in models/checkpoints")
			}
			values["ckpt"] = ck[0]
		}
	}
	for k, v := range values {
		name, upload, err := s.uploadIfMedia(ctx, cfg, k, v)
		if err != nil {
			return nil, err
		}
		if upload {
			values[k] = name
		}
	}
	return values, nil
}

func isNegativeNumber(v any) bool {
	switch t := v.(type) {
	case int:
		return t < 0
	case int64:
		return t < 0
	case float64:
		return t < 0
	case json.Number:
		f, err := t.Float64()
		return err == nil && f < 0
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return err == nil && f < 0
	}
	return false
}

var uploadExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".bmp": true, ".mp4": true, ".webm": true, ".mov": true}

// uploadIfMedia uploads image/video inputs and returns the ComfyUI name.
func (s *Service) uploadIfMedia(ctx context.Context, cfg Config, key string, v any) (string, bool, error) {
	var data []byte
	switch t := v.(type) {
	case []byte:
		data = t
	case string:
		switch {
		case strings.HasPrefix(t, "data:"):
			i := strings.Index(t, ";base64,")
			if i < 0 {
				return "", false, fmt.Errorf("creative: input %s: unsupported data URL", key)
			}
			b, err := base64.StdEncoding.DecodeString(t[i+len(";base64,"):])
			if err != nil {
				return "", false, fmt.Errorf("creative: input %s: %w", key, err)
			}
			data = b
		case strings.HasPrefix(t, "/media/"):
			p, ok := resolveMediaURL(cfg.MediaDir, t)
			if !ok {
				return "", false, fmt.Errorf("creative: input %s: invalid media path", key)
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return "", false, fmt.Errorf("creative: input %s: %w", key, err)
			}
			data = b
		case filepath.IsAbs(t) && uploadExts[strings.ToLower(filepath.Ext(t))]:
			b, err := os.ReadFile(t)
			if err != nil {
				return "", false, fmt.Errorf("creative: input %s: %w", key, err)
			}
			data = b
		default:
			return "", false, nil
		}
	default:
		return "", false, nil
	}
	if len(data) == 0 {
		return "", false, fmt.Errorf("creative: input %s is empty", key)
	}
	name, err := s.uploadImage(ctx, cfg, data)
	if err != nil {
		return "", false, err
	}
	return name, true, nil
}

// uploadImage sends bytes to POST /upload/image and returns the input name.
func (s *Service) uploadImage(ctx context.Context, cfg Config, data []byte) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fname := "kleos_" + randomID(6) + mediaExt(data, ".png")
	ct := http.DetectContentType(data)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="image"; filename="`+fname+`"`)
	h.Set("Content-Type", ct)
	pw, err := mw.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := pw.Write(data); err != nil {
		return "", err
	}
	_ = mw.WriteField("type", "input")
	_ = mw.WriteField("overwrite", "true")
	if err := mw.Close(); err != nil {
		return "", err
	}
	uctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(uctx, http.MethodPost, cfg.ComfyURL+"/upload/image", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var resp struct {
		Name      string `json:"name"`
		Subfolder string `json:"subfolder"`
	}
	if err := doJSON(cfg.HTTP, req, &resp); err != nil {
		return "", offlineErr("ComfyUI upload", cfg.ComfyURL, err)
	}
	if resp.Name == "" {
		return "", errors.New("creative: ComfyUI upload returned no name")
	}
	if resp.Subfolder != "" {
		return resp.Subfolder + "/" + resp.Name, nil
	}
	return resp.Name, nil
}

// queuePrompt posts the graph to /prompt.
func (s *Service) queuePrompt(ctx context.Context, cfg Config, graph []byte, clientID string) (string, error) {
	body := []byte(`{"prompt":` + string(graph) + `,"client_id":` + strconv.Quote(clientID) + `}`)
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(qctx, http.MethodPost, cfg.ComfyURL+"/prompt", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var resp struct {
		PromptID   string          `json:"prompt_id"`
		Number     int             `json:"number"`
		NodeErrors json.RawMessage `json:"node_errors"`
	}
	if err := doJSON(cfg.HTTP, req, &resp); err != nil {
		var he *httpError
		if errors.As(err, &he) && he.Status == http.StatusBadRequest {
			return "", fmt.Errorf("creative: %w", promptError(he.Body))
		}
		return "", offlineErr("ComfyUI", cfg.ComfyURL, err)
	}
	if resp.PromptID == "" {
		return "", errors.New("creative: ComfyUI returned no prompt_id")
	}
	return resp.PromptID, nil
}

// waitPrompt follows websocket events and polls /history until done.
func (s *Service) waitPrompt(ctx context.Context, cfg Config, promptID string, tpl workflowTemplate, events <-chan comfyEvent, progress Progress) ([]comfyFile, error) {
	ticker := time.NewTicker(comfyPollInterval)
	defer ticker.Stop()
	nodeClass := map[string]string{}
	if nodes, err := parseAPIWorkflow(tpl.Raw); err == nil {
		for id, v := range nodes {
			n, _ := v.(map[string]any)
			nodeClass[id], _ = n["class_type"].(string)
		}
	}
	executed := map[string]bool{}
	polls, misses, connFailures := 0, 0, 0
	p := 0.1
	check := func() ([]comfyFile, bool, error) {
		hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(hctx, http.MethodGet, cfg.ComfyURL+"/history/"+url.PathEscape(promptID), nil)
		if err != nil {
			return nil, false, err
		}
		resp, err := cfg.HTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			// Transient errors are tolerated; a server that stays down
			// for ~30 s (20 polls) is reported as offline.
			if connFailures++; isConnError(err) && connFailures >= 20 {
				return nil, false, offlineErr("ComfyUI", cfg.ComfyURL, err)
			}
			return nil, false, nil
		}
		connFailures = 0
		raw, err := readLimited(resp.Body, maxJSONBytes)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			return nil, false, nil
		}
		files, found, herr := parseHistory(raw, promptID)
		if herr != nil {
			return nil, true, fmt.Errorf("creative: %w", herr)
		}
		return files, found, nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("creative: ComfyUI prompt %s: %w", promptID, ctx.Err())
		case ev, ok := <-events:
			if !ok {
				events = nil // websocket closed; rely on polling
				continue
			}
			if ev.Data.PromptID != "" && ev.Data.PromptID != promptID {
				continue
			}
			switch ev.Type {
			case "progress":
				if ev.Data.Max > 0 {
					frac := ev.Data.Value / ev.Data.Max
					node := ""
					if ev.Data.Node != nil {
						node = nodeClass[*ev.Data.Node]
					}
					p = 0.1 + 0.8*(float64(len(executed))-1+frac)/float64(max(len(nodeClass), 1))
					progress.report(max(p, 0.1), strings.TrimSpace(fmt.Sprintf("%s step %d/%d", node, int(ev.Data.Value), int(ev.Data.Max))))
				}
			case "executing":
				if ev.Data.Node == nil {
					if files, found, err := check(); found || err != nil {
						return files, err
					}
					continue
				}
				executed[*ev.Data.Node] = true
				p = 0.1 + 0.8*float64(len(executed)-1)/float64(max(len(nodeClass), 1))
				progress.report(p, "Running "+firstNonEmpty(nodeClass[*ev.Data.Node], "node "+*ev.Data.Node))
			case "execution_cached":
				progress.report(p, "Reusing cached nodes")
			case "execution_success", "execution_error", "execution_interrupted":
				if files, found, err := check(); found || err != nil {
					return files, err
				}
			}
		case <-ticker.C:
			polls++
			files, found, err := check()
			if found || err != nil {
				return files, err
			}
			// Every ~15 s make sure the prompt is still known to ComfyUI.
			if polls%10 == 0 {
				switch inQueue, qerr := s.promptQueued(ctx, cfg, promptID); {
				case qerr != nil:
				case inQueue:
					misses = 0
				default:
					misses++
					if misses >= 2 {
						return nil, fmt.Errorf("creative: ComfyUI prompt %s disappeared from the queue (server restarted?)", promptID)
					}
				}
			}
		}
	}
}

// promptQueued reports whether promptID is running or pending.
func (s *Service) promptQueued(ctx context.Context, cfg Config, promptID string) (bool, error) {
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var q comfyQueue
	if err := getJSON(qctx, cfg.HTTP, cfg.ComfyURL+"/queue", &q); err != nil {
		return false, err
	}
	for _, item := range append(q.Running, q.Pending...) {
		var arr []json.RawMessage
		if json.Unmarshal(item, &arr) == nil && len(arr) > 1 {
			var id string
			if json.Unmarshal(arr[1], &id) == nil && id == promptID {
				return true, nil
			}
		}
	}
	// It may have finished between the two calls.
	hctx, cancel2 := context.WithTimeout(ctx, 5*time.Second)
	defer cancel2()
	var h map[string]json.RawMessage
	if err := getJSON(hctx, cfg.HTTP, cfg.ComfyURL+"/history/"+url.PathEscape(promptID), &h); err == nil && len(h) > 0 {
		return true, nil
	}
	return false, nil
}

// cancelPrompt removes a pending prompt and interrupts it if running.
func (s *Service) cancelPrompt(cfg Config, promptID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = postJSON(ctx, cfg.HTTP, cfg.ComfyURL+"/queue", map[string]any{"delete": []string{promptID}}, nil, nil)
	_ = postJSON(ctx, cfg.HTTP, cfg.ComfyURL+"/interrupt", map[string]any{"prompt_id": promptID}, nil, nil)
}

// viewURL is the /view download URL of an output.
func viewURL(base string, f comfyFile) string {
	q := url.Values{}
	q.Set("filename", f.Filename)
	q.Set("subfolder", f.Subfolder)
	q.Set("type", firstNonEmpty(f.Type, "output"))
	return base + "/view?" + q.Encode()
}

// downloadComfyFile streams an output into MediaDir/generated.
func (s *Service) downloadComfyFile(ctx context.Context, cfg Config, f comfyFile) (Output, error) {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(dctx, http.MethodGet, viewURL(cfg.ComfyURL, f), nil)
	if err != nil {
		return Output{}, err
	}
	resp, err := cfg.HTTP.Do(req)
	if err != nil {
		return Output{}, offlineErr("ComfyUI", cfg.ComfyURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Output{}, fmt.Errorf("creative: download %s: HTTP %d", f.Filename, resp.StatusCode)
	}
	ext := strings.ToLower(path.Ext(f.Filename))
	if ext == "" {
		ext = ".bin"
	}
	abs, rel, err := newMediaPath(cfg.MediaDir, ext)
	if err != nil {
		return Output{}, err
	}
	if err := writeStreamAtomic(abs, http.MaxBytesReader(nil, resp.Body, comfyMaxDownload)); err != nil {
		return Output{}, fmt.Errorf("creative: save %s: %w", f.Filename, err)
	}
	return Output{File: rel, URL: mediaURL(rel), Kind: f.Kind}, nil
}

// generateComfy runs an image workflow Count times (seed+i) and converts the
// image outputs to thumbnails.
func (s *Service) generateComfy(ctx context.Context, cfg Config, req ImageRequest, progress Progress) ([]model.GeneratedImage, error) {
	wfID := req.WorkflowID
	if wfID == "" {
		wfID = WorkflowTxt2Img
		if len(req.Reference) > 0 {
			wfID = WorkflowImg2Img
		}
	}
	tpl, err := s.workflow(wfID)
	if err != nil {
		return nil, err
	}
	seed := req.Seed
	if seed <= 0 {
		seed = randomSeed()
	}
	var (
		imgs     []model.GeneratedImage
		firstErr error
	)
	for i := 0; i < req.Count; i++ {
		inputs := map[string]any{"prompt": req.Prompt, "seed": seed + int64(i)}
		if req.NegativePrompt != "" {
			inputs["negative"] = req.NegativePrompt
		}
		if req.Width != ThumbWidth || req.Height != ThumbHeight {
			inputs["width"], inputs["height"] = req.Width/8*8, req.Height/8*8
		}
		if req.Model != "" {
			inputs["ckpt"] = req.Model
		}
		if len(req.Reference) > 0 {
			inputs["image"] = req.Reference
		}
		for k, v := range req.Params {
			inputs[k] = v
		}
		sub := func(p float64, msg string) {
			progress.report((float64(i)+p)/float64(req.Count), fmt.Sprintf("[%d/%d] %s", i+1, req.Count, msg))
		}
		start := time.Now()
		files, err := s.executeWorkflow(ctx, cfg, wfID, inputs, sub)
		ev := model.AIUsageEvent{Provider: ProviderComfy, Model: firstNonEmpty(req.Model, tpl.Info.ID), User: req.User, LatencyMs: int(time.Since(start).Milliseconds())}
		if err == nil {
			var got int
			for _, f := range files {
				if f.Kind != "image" {
					continue
				}
				dctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				raw, _, derr := getBytes(dctx, cfg.HTTP, viewURL(cfg.ComfyURL, f), maxImageBytes)
				cancel()
				if derr != nil {
					err = fmt.Errorf("creative: download %s: %w", f.Filename, derr)
					continue
				}
				g, serr := saveThumbnail(cfg.MediaDir, raw, ProviderComfy, ev.Model, req.Prompt)
				if serr != nil {
					err = serr
					continue
				}
				imgs = append(imgs, g)
				got++
			}
			if got > 0 {
				err = nil
			} else if err == nil {
				err = errors.New("creative: workflow produced no image")
			}
		}
		ev.OK = err == nil
		if err != nil {
			ev.Error = err.Error()
			if firstErr == nil {
				firstErr = err
			}
		}
		cfg.record(ev)
		if ctx.Err() != nil || errors.Is(err, ErrOffline) {
			break
		}
	}
	if len(imgs) == 0 {
		return nil, firstErr
	}
	return imgs, nil
}
