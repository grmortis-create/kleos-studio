// Package review runs the AI vision review of thumbnails: a vision model
// answers a fixed checklist (1-5 per point) about what pixel metrics cannot
// see - emotion, story, readable words, fit with the title. A fixed checklist
// keeps the result consistent; the result is cached per image.
package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/model"
)

// ErrNoVision is returned when no vision-capable model is available.
var ErrNoVision = errors.New("no AI model that can see images is connected (Claude, OpenAI, Gemini or the Claude Code CLI)")

// Item weights of the checklist (sum is normalized).
var weights = map[string]float64{
	"subject": 1.3, "emotion": 1.0, "text_readable": 1.2, "story": 1.2,
	"contrast": 1.0, "simplicity": 1.0, "title_fit": 0.8, "quality": 0.7,
}

var labels = map[string]string{
	"subject":       "One clear focal subject",
	"emotion":       "Emotion / human connection",
	"text_readable": "Text readable on a phone",
	"story":         "Curiosity / story at a glance",
	"contrast":      "Stands out (contrast & color)",
	"simplicity":    "Simple, no clutter",
	"title_fit":     "Works with the title",
	"quality":       "Professional finish",
}

// Order is the display order of the checklist.
var Order = []string{"subject", "emotion", "text_readable", "story", "contrast", "simplicity", "title_fit", "quality"}

const system = `You are a world-class YouTube packaging strategist (the level of MrBeast's and Paddy Galloway's teams).
You judge ONE thumbnail the way a viewer sees it while scrolling on a phone, where it is about 168x94 pixels.
Be strict and calibrated: 5 = as good as the best thumbnails on YouTube, 3 = average creator, 1 = clearly hurts clicks.
Most thumbnails of small creators score 2-3 on several points. Do not be polite; be specific and useful.
Answer with ONE JSON object only.`

const prompt = `Review the attached thumbnail of this YouTube video.

VIDEO TITLE: %q
CHANNEL: %s (niche: %s, language: %s)

Score each checklist point from 1 to 5 with a short concrete note (max 20 words, English):
- subject: one clear focal subject (face or key object), big enough to recognize at phone size.
- emotion: strong, readable emotion or human connection (if there is no face: how intriguing the object/scene is).
- text_readable: overlay text is large, high-contrast and at most ~4 words, readable at phone size. If there is no text and the image works without it, give 3.
- story: creates curiosity or tells a story in one glance (a question in the viewer's head).
- contrast: the subject stands out from the background; colors pop on a dark and on a white YouTube page.
- simplicity: few elements, no clutter, eye goes straight to the point.
- title_fit: complements the title (adds information or emotion) instead of repeating it word for word or contradicting it.
- quality: professional finish: sharp, well lit, clean cut-outs, no artifacts.

Also report:
- text_read: the exact words written on the image ("" if none),
- text_words: how many words are written on the image,
- text_readable: true if a phone viewer can read the main text instantly,
- emotion: the main facial expression or mood in 1-3 words ("" if none),
- strengths: 1-3 short points, problems: 1-4 short points (most important first, each an actionable fix),
- verdict: one sentence.

JSON shape:
{"checklist":[{"key":"subject","score":4,"note":"..."}, ...all 8 keys...],
 "text_read":"", "text_words":0, "text_readable":true, "emotion":"", "strengths":[""], "problems":[""], "verdict":""}`

type raw struct {
	Checklist []struct {
		Key   string  `json:"key"`
		Score float64 `json:"score"`
		Note  string  `json:"note"`
	} `json:"checklist"`
	TextRead     string   `json:"text_read"`
	TextWords    int      `json:"text_words"`
	TextReadable *bool    `json:"text_readable"`
	Emotion      string   `json:"emotion"`
	Strengths    []string `json:"strengths"`
	Problems     []string `json:"problems"`
	Verdict      string   `json:"verdict"`
}

// Review asks a vision model to review the thumbnail image of a video.
func Review(ctx context.Context, m *ai.Manager, target model.AITarget, img []byte, v *model.Video, c *model.Creator, user string) (*model.ThumbReview, *ai.Response, error) {
	if len(img) == 0 {
		return nil, nil, errors.New("no thumbnail image")
	}
	niche, lang, channel := "", "", ""
	if c != nil {
		niche, lang, channel = c.Category, c.Language, c.Title
	}
	if niche == "" {
		niche = "unknown"
	}
	req := ai.Request{Provider: target.Provider, Model: target.Model, System: system,
		Prompt: fmt.Sprintf(prompt, v.Title, channel, niche, lang), Images: [][]byte{img}, JSON: true, MaxTokens: 2000,
		Task: "thumbnail_review", User: user}
	res, err := m.Complete(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	r, err := parse(res.Text)
	if err != nil {
		// one repair attempt
		req.Prompt = req.Prompt + "\n\nYour previous answer was not valid JSON. Return ONLY the JSON object."
		res2, err2 := m.Complete(ctx, req)
		if err2 != nil {
			return nil, res, err
		}
		res = res2
		if r, err = parse(res.Text); err != nil {
			return nil, res, fmt.Errorf("the model did not return a valid review: %w", err)
		}
	}
	r.Provider, r.Model = firstNonEmpty(res.Provider, target.Provider), firstNonEmpty(res.Model, target.Model)
	if v.Thumb != nil {
		r.Hash = v.Thumb.DHash
	}
	r.At = time.Now().UTC()
	return r, res, nil
}

func parse(text string) (*model.ThumbReview, error) {
	js, err := ai.ExtractJSON(text)
	if err != nil {
		return nil, err
	}
	var x raw
	if err := json.Unmarshal([]byte(js), &x); err != nil {
		return nil, err
	}
	out := &model.ThumbReview{TextRead: strings.TrimSpace(x.TextRead), TextWords: x.TextWords, Emotion: x.Emotion,
		Strengths: clean(x.Strengths), Problems: clean(x.Problems), Verdict: strings.TrimSpace(x.Verdict)}
	if x.TextReadable != nil {
		out.TextReadable = *x.TextReadable
	}
	seen := map[string]bool{}
	var sum, wsum float64
	for _, it := range x.Checklist {
		k := strings.ToLower(strings.TrimSpace(it.Key))
		w, ok := weights[k]
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		s := math.Max(1, math.Min(5, it.Score))
		out.Checklist = append(out.Checklist, model.ReviewItem{Key: k, Label: labels[k], Score: s, Note: strings.TrimSpace(it.Note)})
		sum += w * s
		wsum += w
	}
	if len(out.Checklist) < 5 {
		return nil, fmt.Errorf("the review has only %d checklist points", len(out.Checklist))
	}
	// order the checklist
	ordered := make([]model.ReviewItem, 0, len(out.Checklist))
	for _, k := range Order {
		for _, it := range out.Checklist {
			if it.Key == k {
				ordered = append(ordered, it)
			}
		}
	}
	out.Checklist = ordered
	avg := sum / wsum                               // 1-5
	out.Score = math.Round((1+9*(avg-1)/4)*10) / 10 // 1-10
	return out, nil
}

func clean(xs []string) []string {
	out := []string{}
	for _, x := range xs {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// Current reports whether a stored review still matches the thumbnail image.
func Current(v *model.Video) bool {
	if v == nil || v.ThumbReview == nil || v.Thumb == nil || v.ThumbReview.Score <= 0 {
		return false
	}
	return hamming(v.ThumbReview.Hash, v.Thumb.DHash) <= 6
}

func hamming(a, b string) int {
	if len(a) != len(b) || a == "" {
		return 64
	}
	d := 0
	for i := 0; i < len(a); i++ {
		x := hexVal(a[i]) ^ hexVal(b[i])
		for x > 0 {
			d += int(x & 1)
			x >>= 1
		}
	}
	return d
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

// PickTarget returns the model to use: the preferred one when it is ready
// and can see images, otherwise the first ready vision model (API first).
func PickTarget(ctx context.Context, m *ai.Manager, preferred model.AITarget) (model.AITarget, error) {
	providers := m.Providers(ctx)
	ready := func(id string) bool {
		for _, p := range providers {
			if p.ID == id {
				return p.Status == "ready" && p.Enabled
			}
		}
		return false
	}
	if preferred.Provider != "" && ready(preferred.Provider) && m.SupportsVision(preferred.Provider, preferred.Model) {
		return preferred, nil
	}
	order := []string{"anthropic", "gemini", "openai", "openrouter", "claude-cli", "gemini-cli", "codex-cli", "ollama", "custom"}
	for _, id := range order {
		for _, p := range providers {
			if p.ID == id && p.Status == "ready" && p.Enabled && m.SupportsVision(p.ID, p.DefaultModel) {
				return model.AITarget{Provider: p.ID, Model: p.DefaultModel}, nil
			}
		}
	}
	return model.AITarget{}, ErrNoVision
}

// Batch reviews the videos that have no current review (all of them when
// force is true), at most limit videos, two at a time. Videos are updated in
// place. It returns how many were reviewed and the total cost.
func Batch(ctx context.Context, m *ai.Manager, target model.AITarget, c *model.Creator, videos []model.Video, force bool, limit int,
	image func(ctx context.Context, videoID string) ([]byte, error), user string, progress func(done, total int)) (int, float64, error) {
	var idx []int
	for i := range videos {
		if videos[i].Thumb == nil || (!force && Current(&videos[i])) {
			continue
		}
		idx = append(idx, i)
		if limit > 0 && len(idx) >= limit {
			break
		}
	}
	if len(idx) == 0 {
		return 0, 0, nil
	}
	type res struct {
		i    int
		r    *model.ThumbReview
		cost float64
		err  error
	}
	jobs := make(chan int)
	out := make(chan res)
	for w := 0; w < 2; w++ {
		go func() {
			for i := range jobs {
				img, err := image(ctx, videos[i].ID)
				if err != nil {
					out <- res{i: i, err: err}
					continue
				}
				r, resp, err := Review(ctx, m, target, img, &videos[i], c, user)
				cost := 0.0
				if resp != nil {
					cost = resp.CostUSD
				}
				out <- res{i: i, r: r, cost: cost, err: err}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, i := range idx {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	done, ok := 0, 0
	var cost float64
	var lastErr error
	for range idx {
		select {
		case r := <-out:
			done++
			cost += r.cost
			if r.err != nil {
				lastErr = r.err
			} else {
				videos[r.i].ThumbReview = r.r
				ok++
			}
			if progress != nil {
				progress(done, len(idx))
			}
		case <-ctx.Done():
			return ok, cost, ctx.Err()
		}
	}
	if ok == 0 && lastErr != nil {
		return 0, cost, lastErr
	}
	return ok, cost, nil
}
