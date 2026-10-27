// Package mcpserver exposes Kleos Studio to AI agents (Claude Code, Codex,
// Claude Desktop, Gemini CLI, ...) through the Model Context Protocol over
// stdio. Every tool calls the running studio's REST API, so the agent sees the
// same data as the team and its suggestions appear in the UI for review.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) do(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Kleos Studio at %s (is it running?): %w", c.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return nil, fmt.Errorf("studio API %s %s: %s", method, path, e.Error)
	}
	return data, nil
}

// text wraps JSON as a tool result.
func text(raw json.RawMessage) *mcp.CallToolResult {
	var v any
	if json.Unmarshal(raw, &v) == nil {
		if b, err := json.MarshalIndent(v, "", " "); err == nil {
			raw = b
		}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}
}

// trimVideo removes bulky fields so agents get compact context.
func trimVideos(raw json.RawMessage, keepChecks bool) json.RawMessage {
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) != nil {
		return raw
	}
	for _, v := range arr {
		delete(v, "thumb")
		if !keepChecks {
			if sc, ok := v["scores"].(map[string]any); ok {
				for _, el := range []string{"title", "description", "tags", "thumbnail", "links"} {
					if e, ok := sc[el].(map[string]any); ok {
						delete(e, "checks")
					}
				}
			}
		}
	}
	b, _ := json.Marshal(arr)
	return b
}

// Args types (input schemas are inferred from them).
type (
	noArgs       struct{}
	listCreators struct {
		Tracked *bool  `json:"tracked,omitempty" jsonschema:"true = workspace creators, false = leads, omit = all"`
		Status  string `json:"status,omitempty" jsonschema:"pipeline status: lead, contacted, negotiating, client, paused, lost"`
		Query   string `json:"query,omitempty" jsonschema:"search by name, @handle or channel id"`
		Sort    string `json:"sort,omitempty" jsonschema:"overall (worst first), -overall, -subs, opportunity, updated"`
		Limit   int    `json:"limit,omitempty" jsonschema:"max results (default 30)"`
	}
	creatorID struct {
		CreatorID int64 `json:"creatorId" jsonschema:"Kleos creator id (from list_creators)"`
	}
	auditArgs struct {
		CreatorID int64  `json:"creatorId" jsonschema:"Kleos creator id (from list_creators)"`
		MaxVideos int    `json:"maxVideos,omitempty" jsonschema:"uploads to read (default: the creator's last choice, else the studio setting)"`
		Content   string `json:"content,omitempty" jsonschema:"videos (long-form only), shorts (Shorts only) or both; default: the creator's last choice"`
	}
	listVideos struct {
		CreatorID int64  `json:"creatorId" jsonschema:"Kleos creator id"`
		Sort      string `json:"sort,omitempty" jsonschema:"newest (default), score (worst first), -score, -views"`
		Limit     int    `json:"limit,omitempty" jsonschema:"max videos (default 30)"`
	}
	videoID struct {
		VideoID string `json:"videoId" jsonschema:"YouTube video id"`
	}
	scoreDraft struct {
		CreatorID   int64    `json:"creatorId,omitempty" jsonschema:"creator id for channel context (recommended)"`
		VideoID     string   `json:"videoId,omitempty" jsonschema:"video to start from; omitted fields keep the current value"`
		Title       *string  `json:"title,omitempty" jsonschema:"draft title"`
		Description *string  `json:"description,omitempty" jsonschema:"draft description"`
		Tags        []string `json:"tags,omitempty" jsonschema:"draft tags"`
	}
	saveSuggestion struct {
		VideoID     string   `json:"videoId,omitempty" jsonschema:"video the suggestion is for"`
		CreatorID   int64    `json:"creatorId,omitempty" jsonschema:"creator (for channel-level suggestions)"`
		Task        string   `json:"task" jsonschema:"titles, description, tags, links, full, thumbnail, channel_strategy or outreach"`
		Titles      []string `json:"titles,omitempty" jsonschema:"proposed titles, best first"`
		Description string   `json:"description,omitempty" jsonschema:"proposed full description"`
		Tags        []string `json:"tags,omitempty" jsonschema:"proposed tags"`
		Text        string   `json:"text,omitempty" jsonschema:"markdown notes, strategy or e-mail body"`
		Subject     string   `json:"subject,omitempty" jsonschema:"e-mail subject (outreach)"`
		Rationale   string   `json:"rationale,omitempty" jsonschema:"why this is better"`
		Agent       string   `json:"agent,omitempty" jsonschema:"your name/model, e.g. claude-code or codex"`
	}
	addCreator struct {
		Input   string `json:"input" jsonschema:"channel URL, @handle or channel id"`
		Tracked *bool  `json:"tracked,omitempty" jsonschema:"add to the workspace (default true) or as a lead (false)"`
		Videos  int    `json:"videos,omitempty" jsonschema:"uploads to audit (default: the studio setting, e.g. 30)"`
		Content string `json:"content,omitempty" jsonschema:"videos (long-form only), shorts (Shorts only) or both (default: the studio setting)"`
	}
	leads struct {
		Status   string  `json:"status,omitempty" jsonschema:"pipeline status filter"`
		MinSubs  int64   `json:"minSubs,omitempty" jsonschema:"minimum subscribers"`
		MaxSubs  int64   `json:"maxSubs,omitempty" jsonschema:"maximum subscribers"`
		MaxScore float64 `json:"maxScore,omitempty" jsonschema:"only creators with overall score <= this"`
		Weak     string  `json:"weak,omitempty" jsonschema:"element that must score below 6: title, thumbnail, description, tags, links"`
		Limit    int     `json:"limit,omitempty" jsonschema:"max results (default 25)"`
	}
	radar struct {
		Niches      []string `json:"niches,omitempty" jsonschema:"niche ids (see list_niches)"`
		Keywords    []string `json:"keywords,omitempty" jsonschema:"search keywords (Greek or Greeklish)"`
		Trending    bool     `json:"includeTrending,omitempty" jsonschema:"also scan the Greek trending charts"`
		MaxChannels int      `json:"maxChannels,omitempty" jsonschema:"stop after N leads (default 25)"`
		MinSubs     int64    `json:"minSubs,omitempty" jsonschema:"minimum subscribers"`
	}
	jobID struct {
		JobID string `json:"jobId" jsonschema:"job id returned by a tool"`
	}
	generate struct {
		Task      string   `json:"task" jsonschema:"titles, description, tags, thumbnail, links, full, channel_strategy, outreach"`
		VideoID   string   `json:"videoId,omitempty" jsonschema:"video id (video tasks)"`
		CreatorID int64    `json:"creatorId,omitempty" jsonschema:"creator id (channel tasks)"`
		Providers []string `json:"providers,omitempty" jsonschema:"provider ids to compare, e.g. anthropic, openai, deepseek, gemini, claude-cli, codex-cli"`
		Language  string   `json:"language,omitempty" jsonschema:"el, en or auto"`
	}
)

const instructions = `Kleos Studio is a YouTube optimization studio for an agency that works with Greek creators.
Every video element (title, thumbnail, description, tags, links) is rated 1-10 by a research-based rubric.
Typical flow: list_creators -> get_creator (top issues) -> list_videos sort=score -> get_video_audit (failing checks with fixes)
-> draft improvements -> score_draft to measure them against the rubric (iterate until the score is clearly higher)
-> save_suggestion so the team can review and apply it in the studio. Write Greek with correct accents for Greek channels.
Never invent facts, links or timestamps that are not in the data.`

// Run serves MCP over stdio until ctx is done.
func Run(ctx context.Context, baseURL, token, version string) error {
	c := &client{base: strings.TrimRight(baseURL, "/"), token: token, http: &http.Client{Timeout: 120 * time.Second}}
	s := mcp.NewServer(&mcp.Implementation{Name: "kleos-studio", Title: "Kleos Studio", Version: version},
		&mcp.ServerOptions{Instructions: instructions})

	get := func(path string) func(ctx context.Context) (*mcp.CallToolResult, any, error) {
		return func(ctx context.Context) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "GET", path, nil)
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		}
	}

	mcp.AddTool(s, &mcp.Tool{Name: "studio_overview", Description: "Portfolio KPIs: average scores per element, top issues, creators that need attention, best lead opportunities, pipeline counts."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "GET", "/api/dashboard", nil)
			if err != nil {
				return nil, nil, err
			}
			var d map[string]any
			if json.Unmarshal(raw, &d) == nil {
				delete(d, "activity")
				delete(d, "aiUsage")
				raw, _ = json.Marshal(d)
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "list_creators", Description: "List creators (YouTube channels) with their 1-10 scores per element, subscribers, status and opportunity."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a listCreators) (*mcp.CallToolResult, any, error) {
			q := url.Values{}
			if a.Tracked != nil {
				q.Set("tracked", map[bool]string{true: "1", false: "0"}[*a.Tracked])
			}
			if a.Status != "" {
				q.Set("status", a.Status)
			}
			if a.Query != "" {
				q.Set("q", a.Query)
			}
			if a.Sort != "" {
				q.Set("sort", a.Sort)
			}
			lim := a.Limit
			if lim <= 0 {
				lim = 30
			}
			q.Set("limit", strconv.Itoa(lim))
			return get("/api/creators?" + q.Encode())(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "get_creator", Description: "Full creator profile: channel data, official links, canonical socials, fix goals, scores per element, top issues with fixes."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a creatorID) (*mcp.CallToolResult, any, error) {
			return get(fmt.Sprintf("/api/creators/%d", a.CreatorID))(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "list_videos", Description: "Videos of a creator with title, views, performance vs channel median and 1-10 scores per element (no check details)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a listVideos) (*mcp.CallToolResult, any, error) {
			lim := a.Limit
			if lim <= 0 {
				lim = 30
			}
			raw, err := c.do(ctx, "GET", fmt.Sprintf("/api/creators/%d/videos?sort=%s&limit=%d", a.CreatorID, url.QueryEscape(a.Sort), lim), nil)
			if err != nil {
				return nil, nil, err
			}
			return text(trimVideos(raw, false)), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "get_video_audit", Description: "One video with full metadata (title, description, tags) and every rubric check: status, measured detail and the concrete fix. Also lists earlier suggestions."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a videoID) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "GET", "/api/videos/"+url.PathEscape(a.VideoID), nil)
			if err != nil {
				return nil, nil, err
			}
			var d map[string]any
			if json.Unmarshal(raw, &d) == nil {
				if v, ok := d["video"].(map[string]any); ok {
					delete(v, "thumb")
				}
				delete(d, "changes")
				raw, _ = json.Marshal(d)
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "score_draft", Description: "Score a draft title / description / tags with the studio rubric (same engine the team uses). Use it to iterate: change the draft until the element scores improve. Returns all element scores and checks."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a scoreDraft) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "POST", "/api/score/preview", a)
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "save_suggestion", Description: "Save your optimization as a suggestion in the studio. The studio re-scores it and the team reviews/applies it. Put the best title first."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a saveSuggestion) (*mcp.CallToolResult, any, error) {
			content := map[string]any{"description": a.Description, "tags": a.Tags, "text": a.Text, "subject": a.Subject, "rationale": a.Rationale}
			var titles []map[string]any
			for _, t := range a.Titles {
				titles = append(titles, map[string]any{"text": t})
			}
			content["titles"] = titles
			body := map[string]any{"videoId": a.VideoID, "creatorId": a.CreatorID, "task": a.Task, "provider": firstNonEmpty(a.Agent, "mcp-agent"), "mode": "mcp", "content": content}
			raw, err := c.do(ctx, "POST", "/api/suggestions", body)
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "generate_with_studio_ai", Description: "Ask the studio's connected AI models (API or CLI) to generate an optimization; several providers can be compared. Returns a job id; use job_status, then list suggestions with get_video_audit."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a generate) (*mcp.CallToolResult, any, error) {
			var targets []map[string]string
			for _, p := range a.Providers {
				targets = append(targets, map[string]string{"provider": p})
			}
			raw, err := c.do(ctx, "POST", "/api/ai/generate", map[string]any{"task": a.Task, "videoId": a.VideoID, "creatorId": a.CreatorID, "targets": targets, "language": a.Language})
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "get_link_report", Description: "Social links of a creator: official About links, canonical socials, per-platform usage across videos (correct / wrong account / broken) and per-video missing links."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a creatorID) (*mcp.CallToolResult, any, error) {
			return get(fmt.Sprintf("/api/creators/%d/links", a.CreatorID))(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "get_keywords", Description: "Top keywords of a creator with counts in titles/tags/descriptions and average performance."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a creatorID) (*mcp.CallToolResult, any, error) {
			return get(fmt.Sprintf("/api/creators/%d/keywords?limit=40", a.CreatorID))(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "add_creator", Description: "Add a YouTube channel to the studio and start its audit. Returns the creator and the audit job."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a addCreator) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "POST", "/api/creators", a)
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "audit_creator", Description: "Re-read a creator's channel and videos from YouTube and re-score everything. Returns a job id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a auditArgs) (*mcp.CallToolResult, any, error) {
			raw, err := c.do(ctx, "POST", fmt.Sprintf("/api/creators/%d/audit", a.CreatorID), map[string]any{"maxVideos": a.MaxVideos, "content": a.Content})
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "find_leads", Description: "Leads (creators not yet in the workspace) ranked by opportunity: big audience + weak optimization."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a leads) (*mcp.CallToolResult, any, error) {
			q := url.Values{}
			if a.Status != "" {
				q.Set("status", a.Status)
			}
			if a.MinSubs > 0 {
				q.Set("minSubs", strconv.FormatInt(a.MinSubs, 10))
			}
			if a.MaxSubs > 0 {
				q.Set("maxSubs", strconv.FormatInt(a.MaxSubs, 10))
			}
			if a.MaxScore > 0 {
				q.Set("maxScore", strconv.FormatFloat(a.MaxScore, 'f', 1, 64))
			}
			if a.Weak != "" {
				q.Set("weak", a.Weak)
			}
			lim := a.Limit
			if lim <= 0 {
				lim = 25
			}
			q.Set("limit", strconv.Itoa(lim))
			return get("/api/leads?" + q.Encode())(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "list_niches", Description: "Greek Radar niche presets (ids and search keywords)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			return get("/api/discovery/niches")(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "run_greek_radar", Description: "Search YouTube for Greek creators in niches/keywords, quick-audit them and add them as leads. Returns a job id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a radar) (*mcp.CallToolResult, any, error) {
			body := map[string]any{"niches": a.Niches, "keywords": a.Keywords, "includeTrending": a.Trending, "maxChannels": a.MaxChannels, "minSubs": a.MinSubs}
			raw, err := c.do(ctx, "POST", "/api/discovery/run", body)
			if err != nil {
				return nil, nil, err
			}
			return text(raw), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "job_status", Description: "Progress and result of a background job (audit, discovery, AI generation)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a jobID) (*mcp.CallToolResult, any, error) {
			return get("/api/jobs/" + url.PathEscape(a.JobID))(ctx)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "get_methodology", Description: "Every scoring rule with thresholds, weights, rationale and research sources."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			return get("/api/methodology")(ctx)
		})

	return s.Run(ctx, &mcp.StdioTransport{})
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}
