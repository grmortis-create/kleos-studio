package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"kleos/internal/ai"
	"kleos/internal/model"
)

// The videos in the before / after section of the analysis page get a full proposal: the new
// title, and a description and tags that the AI writes from the title and the old description.
// Without this, only the title changes and the rating moves very little.

type videoProposal struct {
	Description string
	Tags        []string
}

// proposalsPrompt asks for a description and tags for each video. Only public data goes out.
func proposalsPrompt(vids []model.Video, newTitles map[string]string, socials map[string]string, lang string) (string, string) {
	language := "Greek"
	if lang == "en" {
		language = "English"
	}
	sys := "You are a YouTube optimization expert for Greek creators. For each video you write a better description and better tags, for a page that an agency sends to a creator.\n" +
		"Rules:\n" +
		"- Write in " + language + ". Greek must have the correct accents.\n" +
		"- Use only what the title, the new title, the old description and the old tags show. Never invent places, prices, products, people, numbers or events.\n" +
		"- Write like the creator: in the first person when the titles are in the first person, simple and direct. No marketing words.\n" +
		`- "description": 100 to 160 words. The first sentence has the main search phrase of the new title and says what the viewer gets. Then 2 or 3 sentences more about the topic, with other phrases that people search for. Keep the true and useful facts of the old description (for example a discount code or a product), not its template lines. No chapters and no times. Then the socials, one per line, as "Instagram: <link>" with the full links given. Then 2 or 3 hashtags.` + "\n" +
		`- "tags": 8 to 12 tags: the main search phrase of the new title first, then other forms that people search (Greek and Greeklish), the name of the channel last. All tags together under 400 characters.` + "\n" +
		`Return only JSON: {"videos":[{"id":"","description":"","tags":[]}]}`
	var b strings.Builder
	b.WriteString("SOCIALS (full links):\n")
	for k, v := range socials {
		fmt.Fprintf(&b, "- %s: %s\n", k, v)
	}
	b.WriteString("\nVIDEOS:\n")
	for _, v := range vids {
		fmt.Fprintf(&b, "\nid: %s\nold title: %s\nnew title: %s\nold description: %s\nold tags: %s\n",
			v.ID, v.Title, newTitles[v.ID], clip(strings.TrimSpace(v.Description), 1200), clip(strings.Join(v.Tags, ", "), 400))
	}
	return sys, b.String()
}

// firstJSON reads the first JSON object of an AI answer. Text before it, and anything after it
// (a second object, a comma, a note), is ignored.
func firstJSON(text string, v any) error {
	i := strings.Index(text, "{")
	if i < 0 {
		return errors.New("the answer has no JSON")
	}
	return json.NewDecoder(strings.NewReader(text[i:])).Decode(v)
}

// parseProposals reads the answer and keeps only the videos that were asked for.
func parseProposals(text string, want map[string]bool) (map[string]videoProposal, error) {
	var raw struct {
		Videos []struct {
			ID          string   `json:"id"`
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
		} `json:"videos"`
	}
	if err := firstJSON(text, &raw); err != nil {
		return nil, err
	}
	out := map[string]videoProposal{}
	for _, v := range raw.Videos {
		d := strings.TrimSpace(v.Description)
		if !want[v.ID] || len(strings.Fields(d)) < 30 {
			continue
		}
		var tags []string
		total := 0
		for _, tg := range v.Tags {
			tg = strings.TrimSpace(tg)
			if tg == "" || total+len(tg) > 450 {
				continue
			}
			tags = append(tags, tg)
			total += len(tg)
		}
		out[v.ID] = videoProposal{Description: clip(d, 3000), Tags: tags}
	}
	if len(out) == 0 {
		return nil, errors.New("the answer has no usable video")
	}
	return out, nil
}

// pitchProposals asks the AI for a description and tags of each video. A video without an
// answer gets none (the caller still adds the official links to its old description).
func (s *Server) pitchProposals(ctx context.Context, vids []model.Video, newTitles map[string]string, socials map[string]string, lang, user string) map[string]videoProposal {
	if len(vids) == 0 || s.AI == nil {
		return nil
	}
	targets := s.taskTargets(ctx, model.TaskChannelBrief)
	want := map[string]bool{}
	for _, v := range vids {
		want[v.ID] = true
	}
	sys, prompt := proposalsPrompt(vids, newTitles, socials, lang)
	for _, t := range targets {
		resp, err := s.AI.Complete(ctx, ai.Request{Provider: t.Provider, Model: t.Model, System: sys, Prompt: prompt, JSON: true, MaxTokens: 4000, Task: model.TaskChannelBrief, User: user})
		if err == nil {
			if out, perr := parseProposals(resp.Text, want); perr == nil {
				return out
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil
}
