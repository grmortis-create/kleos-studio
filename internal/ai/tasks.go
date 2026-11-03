package ai

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"kleos/internal/model"
)

// TaskInput is the context for an optimization task.
type TaskInput struct {
	Task         string                    // model.Task*
	Creator      *model.Creator            // channel context (socials, language, niche)
	Video        *model.Video              // the video to optimize (nil for channel tasks)
	Videos       []model.Video             // top / recent videos for channel tasks and style
	Scores       *model.VideoScores        // current audit of Video (failing checks guide the AI)
	ThumbImage   []byte                    // current thumbnail (vision tasks)
	Language     string                    // el | en | auto (auto = creator language)
	Tone         string                    // optional tone hint
	Count        int                       // number of variants (titles)
	Instructions string                    // extra user instructions
	Candidates   []model.SuggestionContent // TaskJudge: candidates to rank
	User         string
	Taste        string // what the agency picked before (titles, descriptions)
}

// TaskOutput is the parsed result of a task.
type TaskOutput struct {
	Content  model.SuggestionContent `json:"content"`
	Response Response                `json:"response"`
}

// RunTask builds the prompt for in.Task, calls the target and parses the
// structured answer into SuggestionContent. When the answer is not valid
// JSON it asks once for a JSON-only rewrite; if that also fails the raw text
// is returned in Content.Raw with a nil error.
func (m *Manager) RunTask(ctx context.Context, in TaskInput, target model.AITarget) (*TaskOutput, error) {
	if _, ok := taskDefs[in.Task]; !ok {
		_, _, err := BuildTaskPrompt(in, false)
		return nil, err
	}
	providerID, err := m.resolveProvider(ctx, target.Provider)
	if err != nil {
		return nil, err
	}
	vision := false
	if len(in.ThumbImage) > 0 && (in.Task == model.TaskThumbnail || in.Task == model.TaskFull) {
		vision = m.SupportsVision(providerID, target.Model)
	}
	system, prompt, err := BuildTaskPrompt(in, vision)
	if err != nil {
		return nil, err
	}
	req := Request{
		Provider: providerID, Model: target.Model, System: system, Prompt: prompt,
		JSON: true, MaxTokens: 16000, Task: in.Task, User: in.User,
	}
	if vision {
		req.Images = [][]byte{in.ThumbImage}
	}
	resp, err := m.Complete(ctx, req)
	if err != nil {
		return nil, err
	}
	out := &TaskOutput{Response: *resp}
	content, perr := ParseTaskOutput(in, resp.Text)
	if perr == nil {
		out.Content = content
		return out, nil
	}

	// One repair round: ask for a JSON-only rewrite of the same answer.
	fix, ferr := m.Complete(ctx, Request{
		Provider: providerID, Model: resp.Model, JSON: true, MaxTokens: 16000, Task: in.Task, User: in.User,
		System: "You convert text into strict JSON. Return exactly one valid JSON object and nothing else.",
		Prompt: "The answer below was supposed to be ONE valid JSON object with this shape:\n" + taskDefs[in.Task].Schema +
			"\n\nRewrite it as that JSON object with the same content (do not add, drop or change facts). Return only the JSON object.\n\nANSWER:\n" +
			truncate(resp.Text, 24000),
	})
	if ferr == nil {
		out.Response.InTokens += fix.InTokens
		out.Response.OutTokens += fix.OutTokens
		out.Response.CostUSD += fix.CostUSD
		out.Response.LatencyMs += fix.LatencyMs
		if content, perr = ParseTaskOutput(in, fix.Text); perr == nil {
			out.Response.Text = fix.Text
			out.Content = content
			return out, nil
		}
	}
	out.Content = model.SuggestionContent{Raw: resp.Text}
	if in.Task == model.TaskChannelStrategy && looksLikeMarkdown(resp.Text) {
		out.Content.Text = stripFences(resp.Text)
	}
	return out, nil
}

// ParseTaskOutput parses a model answer for a task into SuggestionContent and
// applies the safety rules (lengths, no invented links or timestamps). It is
// exported so answers produced elsewhere (e.g. an MCP agent) can be parsed
// the same way.
func ParseTaskOutput(in TaskInput, text string) (model.SuggestionContent, error) {
	obj, err := decodeObject(text)
	if err != nil {
		return model.SuggestionContent{}, err
	}
	var c model.SuggestionContent
	allowed := allowedURLs(in)
	switch in.Task {
	case model.TaskTitles:
		n := in.Count
		if n <= 0 {
			n = 6
		}
		c.Titles = parseTitles(obj, n, titleHardMax)
		c.Rationale = getString(obj, "rationale")
		if len(c.Titles) == 0 {
			return c, fmt.Errorf("ai: titles: %w", errEmpty)
		}
	case model.TaskDescription:
		c.Description = getString(obj, "description", "desc", "text")
		c.Hashtags = cleanHashtags(getStrings(obj, "hashtags"), 3)
		c.Rationale = getString(obj, "rationale")
		if c.Description == "" {
			return c, fmt.Errorf("ai: description: %w", errEmpty)
		}
		c.Description, c.Rationale = guardDescription(in, c.Description, c.Rationale, allowed)
	case model.TaskTags:
		c.Tags = cleanTags(getStrings(obj, "tags"), 20, 480)
		c.Rationale = getString(obj, "rationale")
		if len(c.Tags) == 0 {
			return c, fmt.Errorf("ai: tags: %w", errEmpty)
		}
	case model.TaskThumbnail:
		t := parseThumb(obj)
		if t == nil {
			return c, fmt.Errorf("ai: thumbnail: %w", errEmpty)
		}
		c.Thumbnail = t
		c.Rationale = getString(obj, "rationale")
	case model.TaskLinks:
		c.Links = parseLinks(obj, allowed)
		c.Rationale = getString(obj, "rationale", "notes")
		if len(c.Links) == 0 && c.Rationale == "" {
			return c, fmt.Errorf("ai: links: %w", errEmpty)
		}
	case model.TaskFull:
		c.Titles = parseTitles(obj, 5, titleHardMax)
		c.Description = getString(obj, "description", "desc")
		c.Hashtags = cleanHashtags(getStrings(obj, "hashtags"), 3)
		c.Tags = cleanTags(getStrings(obj, "tags"), 20, 480)
		if t := getObject(obj, "thumbnail", "thumb"); t != nil {
			c.Thumbnail = parseThumb(t)
		}
		c.Rationale = getString(obj, "rationale")
		if c.Description != "" {
			c.Description, c.Rationale = guardDescription(in, c.Description, c.Rationale, allowed)
		}
		if len(c.Titles) == 0 && c.Description == "" && len(c.Tags) == 0 {
			return c, fmt.Errorf("ai: full: %w", errEmpty)
		}
	case model.TaskQuick:
		c.Titles = parseTitles(obj, 3, titleHardMax)
		c.Descriptions = parseDescriptions(obj, 3)
		for i := range c.Descriptions {
			c.Descriptions[i].Text, _ = guardDescription(in, c.Descriptions[i].Text, "", allowed)
		}
		c.Hashtags = cleanHashtags(getStrings(obj, "hashtags"), 3)
		c.Tags = cleanTags(getStrings(obj, "tags"), 20, 480)
		if len(c.Descriptions) > 0 {
			c.Description = c.Descriptions[0].Text
		}
		if len(c.Titles) == 0 && len(c.Descriptions) == 0 {
			return c, fmt.Errorf("ai: quick: %w", errEmpty)
		}
	case model.TaskChannelStrategy:
		c.Text = stripFences(getString(obj, "text", "markdown", "strategy", "document"))
		c.Rationale = getString(obj, "rationale", "summary")
		if c.Text == "" {
			return c, fmt.Errorf("ai: channel_strategy: %w", errEmpty)
		}
	case model.TaskOutreach:
		c.Subject = getString(obj, "subject")
		c.Text = getString(obj, "text", "body", "email")
		c.Rationale = getString(obj, "rationale")
		if c.Text == "" {
			return c, fmt.Errorf("ai: outreach: %w", errEmpty)
		}
		c.Text = dropInventedURLLines(c.Text, allowed, nil)
	case model.TaskShortsMetadata:
		c.Titles = parseTitles(obj, 3, 60)
		c.Description = getString(obj, "description", "desc")
		c.Hashtags = cleanHashtags(getStrings(obj, "hashtags"), 3)
		c.Tags = cleanTags(getStrings(obj, "tags"), 12, 480)
		if len(c.Titles) == 0 && len(c.Tags) == 0 {
			return c, fmt.Errorf("ai: shorts_metadata: %w", errEmpty)
		}
		if c.Description != "" {
			c.Description = dropInventedURLLines(c.Description, allowed, nil)
		}
	case model.TaskJudge:
		winner, ok := getInt(obj, "winner", "winnerIndex", "best")
		if !ok || winner < 0 || winner >= len(in.Candidates) {
			return c, fmt.Errorf("ai: judge: invalid winner index")
		}
		var b strings.Builder
		fmt.Fprintf(&b, "WINNER: %d\n", winner)
		for _, r := range getObjects(obj, "ranking", "ranks") {
			idx, ok := getInt(r, "index", "candidate", "id")
			if !ok {
				continue
			}
			score, hasScore := getFloat(r, "score")
			reason := getString(r, "reason", "why")
			if hasScore {
				fmt.Fprintf(&b, "- [%d] %.1f/10 - %s\n", idx, score, reason)
			} else {
				fmt.Fprintf(&b, "- [%d] %s\n", idx, reason)
			}
		}
		c.Text = strings.TrimRight(b.String(), "\n")
		c.Rationale = getString(obj, "rationale", "why")
	default:
		return c, fmt.Errorf("ai: unknown task %q", in.Task)
	}
	return c, nil
}

var errEmpty = fmt.Errorf("the answer has no usable content")

// judgeWinnerRe reads the first line written by the judge task.
var judgeWinnerRe = regexp.MustCompile(`(?m)^\s*WINNER:\s*(\d+)`)

// ParseJudgeWinner returns the 0-based winner index from a judge Text.
func ParseJudgeWinner(text string) (int, bool) {
	m := judgeWinnerRe.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// titleHardMax is YouTube's hard title limit (the prompts ask for 40-70).
const titleHardMax = 100

// parseTitles reads titles as objects or plain strings, trims quotes, drops
// titles over the hard limit and duplicates.
func parseTitles(obj map[string]any, max, hardMax int) []model.TitleIdea {
	items := getObjects(obj, "titles", "title_ideas", "variants", "options")
	if len(items) == 0 {
		if s := getString(obj, "title"); s != "" {
			items = []map[string]any{{"text": s}}
		}
	}
	seen := map[string]bool{}
	var out []model.TitleIdea
	for _, it := range items {
		t := cleanTitle(getString(it, "text", "title", "value"))
		if t == "" || runeLen(t) > hardMax {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, model.TitleIdea{
			Text:  t,
			Angle: strings.ToLower(getString(it, "angle", "type")),
			Why:   getString(it, "why", "reason", "rationale"),
		})
		if len(out) >= max {
			break
		}
	}
	return out
}

func cleanTitle(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	for _, q := range [][2]string{{`"`, `"`}, {"«", "»"}, {"“", "”"}, {"'", "'"}} {
		if strings.HasPrefix(s, q[0]) && strings.HasSuffix(s, q[1]) && runeLen(s) > 2 {
			s = strings.TrimSuffix(strings.TrimPrefix(s, q[0]), q[1])
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

// cleanTags trims, removes '#', commas and duplicates (case-insensitive) and
// caps the list by count and by YouTube's counted length.
func cleanTags(in []string, maxCount, maxLen int) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#"))
		t = strings.Trim(strings.ReplaceAll(t, ",", " "), `"'`)
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || runeLen(t) > 100 {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		next := append(append([]string(nil), out...), t)
		if tagsLen(next) > maxLen {
			continue
		}
		seen[k] = true
		out = next
		if len(out) >= maxCount {
			break
		}
	}
	return out
}

// cleanHashtags normalizes "#tag" entries (no spaces), deduped, at most n.
func cleanHashtags(in []string, n int) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range in {
		for _, part := range strings.Fields(h) {
			part = strings.Trim(part, ",.;")
			part = strings.TrimLeft(part, "#")
			if part == "" {
				continue
			}
			tag := "#" + part
			k := strings.ToLower(tag)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, tag)
			if len(out) >= n {
				return out
			}
		}
	}
	return out
}

// parseDescriptions reads the description options (objects or plain strings).
func parseDescriptions(o map[string]any, max int) []model.DescriptionIdea {
	v, _ := field(o, "descriptions", "description_options", "descs")
	list, _ := v.([]any)
	var out []model.DescriptionIdea
	for _, x := range list {
		var d model.DescriptionIdea
		if m, ok := x.(map[string]any); ok {
			d = model.DescriptionIdea{Text: getString(m, "text", "description", "body"), Angle: strings.ToLower(getString(m, "angle", "style")), Why: getString(m, "why", "reason")}
		} else {
			d.Text = asString(x)
		}
		d.Text = strings.TrimSpace(d.Text)
		if d.Text == "" {
			continue
		}
		out = append(out, d)
		if len(out) >= max {
			break
		}
	}
	if len(out) == 0 { // a model that wrote one "description" only
		if s := getString(o, "description", "desc"); s != "" {
			out = append(out, model.DescriptionIdea{Text: s})
		}
	}
	return out
}

// parseThumb reads a thumbnail critique / concept object.
func parseThumb(o map[string]any) *model.ThumbnailIdea {
	t := &model.ThumbnailIdea{
		Critique:    getString(o, "critique", "review"),
		Strengths:   getStrings(o, "strengths"),
		Problems:    getStrings(o, "problems", "weaknesses", "issues"),
		Concept:     getString(o, "concept", "idea"),
		TextOverlay: strings.TrimSpace(getString(o, "textOverlay", "text_overlay", "overlay", "text")),
		Composition: getString(o, "composition", "layout"),
		Colors:      getString(o, "colors", "colours", "palette"),
		Emotion:     getString(o, "emotion", "expression"),
		Prompt:      getString(o, "prompt", "imagePrompt", "image_prompt"),
		TextStyle:   getString(o, "textStyle", "text_style", "typography", "fontStyle"),
		VideoType:   strings.ToLower(getString(o, "videoType", "video_type", "type", "genre")),
	}
	t.TextOptions = parseThumbTexts(o, t.TextOverlay)
	if t.TextOverlay == "" && len(t.TextOptions) > 0 {
		t.TextOverlay = t.TextOptions[0].Text
	}
	if s, ok := getFloat(o, "aiScore", "score", "rating"); ok && s > 0 {
		if s > 10 && s <= 100 {
			s /= 10 // 0-100 scale
		}
		if s >= 1 && s <= 10 {
			t.AIScore = float64(int(s*10+0.5)) / 10
		}
	}
	if t.Critique == "" && t.Concept == "" && t.Prompt == "" && t.TextOverlay == "" && len(t.Problems) == 0 {
		return nil
	}
	return t
}

// parseThumbTexts reads the text options (objects or plain strings), keeps
// the best text first and drops duplicates.
func parseThumbTexts(o map[string]any, best string) []model.ThumbText {
	var out []model.ThumbText
	seen := map[string]bool{}
	add := func(text, why string) {
		text = strings.Trim(strings.TrimSpace(text), `"“”«»`)
		k := strings.ToLower(text)
		if text == "" || seen[k] || len(out) >= 6 {
			return
		}
		seen[k] = true
		out = append(out, model.ThumbText{Text: text, Why: strings.TrimSpace(why)})
	}
	add(best, "")
	v, _ := field(o, "textOptions", "text_options", "texts", "overlayOptions")
	if list, ok := v.([]any); ok {
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				text, why := getString(m, "text", "overlay", "value"), getString(m, "why", "reason", "angle")
				if text == strings.Trim(strings.TrimSpace(best), `"“”«»`) && len(out) > 0 && out[0].Why == "" {
					out[0].Why = why
				}
				add(text, why)
			} else {
				add(asString(x), "")
			}
		}
	}
	if len(out) == 1 && out[0].Why == "" && best != "" {
		return nil // only the best text: textOverlay already carries it
	}
	return out
}

// platformAliases maps loose platform names to model.Plat* ids.
var platformAliases = map[string]string{
	"ig": model.PlatInstagram, "insta": model.PlatInstagram, "twitter": model.PlatX, "x.com": model.PlatX,
	"fb": model.PlatFacebook, "yt": model.PlatYouTube, "mail": model.PlatEmail, "e-mail": model.PlatEmail,
	"site": model.PlatWebsite, "web": model.PlatWebsite, "store": model.PlatShop, "merch": model.PlatShop,
	"linktr.ee": model.PlatLinktree,
}

var knownPlatforms = map[string]bool{}

func init() {
	for _, p := range socialOrder {
		knownPlatforms[p] = true
	}
}

func normPlatform(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if knownPlatforms[p] {
		return p
	}
	if a, ok := platformAliases[p]; ok {
		return a
	}
	return model.PlatOther
}

// parseLinks reads links and keeps only URLs that exist in the inputs.
func parseLinks(obj map[string]any, allowed map[string]bool) []model.SocialLink {
	var out []model.SocialLink
	seen := map[string]bool{}
	for _, o := range getObjects(obj, "links", "socials") {
		u := strings.TrimSpace(getString(o, "url", "href", "link"))
		if u == "" {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(u), "mailto:") {
			pu, err := url.Parse(u)
			if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
				continue
			}
		}
		k := normURL(u)
		if seen[k] || (len(allowed) > 0 && !allowed[k]) {
			continue
		}
		seen[k] = true
		out = append(out, model.SocialLink{
			Platform: normPlatform(getString(o, "platform", "network")),
			URL:      u,
			Handle:   getString(o, "handle", "username"),
			Label:    getString(o, "label", "name"),
			Source:   "ai",
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// Fact guards
// ---------------------------------------------------------------------------

var urlRe = regexp.MustCompile(`(?i)\b(?:https?://|mailto:)[^\s<>"'«»()\[\]]+`)

// normURL normalizes a URL for comparison (scheme-less, no www, no trailing
// slash, lower case).
func normURL(u string) string {
	s := strings.ToLower(strings.TrimSpace(u))
	s = strings.TrimRight(s, ".,;:!?)")
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	return strings.TrimRight(s, "/")
}

// allowedURLs collects every URL that appears in the task inputs.
func allowedURLs(in TaskInput) map[string]bool {
	set := map[string]bool{}
	add := func(u string) {
		if u = strings.TrimSpace(u); u != "" {
			set[normURL(u)] = true
		}
	}
	addText := func(t string) {
		for _, u := range urlRe.FindAllString(t, -1) {
			add(u)
		}
	}
	if c := in.Creator; c != nil {
		for _, u := range c.Socials {
			if strings.Contains(u, "@") && !strings.Contains(u, "/") && !strings.HasPrefix(strings.ToLower(u), "mailto:") {
				add("mailto:" + u)
			}
			add(u)
		}
		for _, l := range c.Links {
			add(l.URL)
		}
		for _, e := range c.Emails {
			add("mailto:" + e)
		}
		addText(c.Description)
	}
	if v := in.Video; v != nil {
		addText(v.Description)
		if v.ID != "" {
			add("https://youtu.be/" + v.ID)
			add("https://www.youtube.com/watch?v=" + v.ID)
		}
	}
	if c := in.Creator; c != nil {
		if c.Handle != "" {
			add("https://www.youtube.com/" + ensureAt(c.Handle))
			add("https://www.youtube.com/" + ensureAt(c.Handle) + "?sub_confirmation=1")
		}
		if c.ChannelID != "" {
			add("https://www.youtube.com/channel/" + c.ChannelID)
			add("https://www.youtube.com/channel/" + c.ChannelID + "?sub_confirmation=1")
		}
	}
	return set
}

func ensureAt(h string) string {
	if strings.HasPrefix(h, "@") {
		return h
	}
	return "@" + h
}

// dropInventedURLLines removes lines that contain a URL not present in the
// inputs. removed (optional) collects the dropped URLs.
func dropInventedURLLines(text string, allowed map[string]bool, removed *[]string) string {
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, l := range lines {
		bad := false
		for _, u := range urlRe.FindAllString(l, -1) {
			if !allowed[normURL(u)] {
				bad = true
				if removed != nil {
					*removed = append(*removed, u)
				}
			}
		}
		if !bad {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// guardDescription enforces the truth rules on a generated description:
// existing chapters kept verbatim, no invented chapters, no invented links.
func guardDescription(in TaskInput, desc, rationale string, allowed map[string]bool) (string, string) {
	var notes []string
	orig := ""
	if in.Video != nil {
		orig = in.Video.Description
	}
	src := chapterLines(orig)
	lines := strings.Split(strings.ReplaceAll(desc, "\r\n", "\n"), "\n")
	var outLines []string
	firstTS := -1
	have := map[string]bool{}
	for _, l := range lines {
		if chapterRe.MatchString(l) {
			if firstTS < 0 {
				firstTS = len(outLines)
			}
			have[strings.TrimSpace(l)] = true
			if len(src) == 0 {
				continue // invented timestamps are dropped
			}
		}
		outLines = append(outLines, l)
	}
	if len(src) == 0 && firstTS >= 0 {
		notes = append(notes, "removed timestamps that were not in the original description")
	}
	if len(src) > 0 {
		missing := false
		for _, s := range src {
			if !have[s] {
				missing = true
				break
			}
		}
		if missing {
			// Replace whatever the model wrote with the original block.
			var kept []string
			insertAt := -1
			for _, l := range outLines {
				if chapterRe.MatchString(l) {
					if insertAt < 0 {
						insertAt = len(kept)
					}
					continue
				}
				kept = append(kept, l)
			}
			if insertAt < 0 {
				insertAt = len(kept)
				// before the trailing hashtags line, if any
				for i := len(kept) - 1; i >= 0; i-- {
					t := strings.TrimSpace(kept[i])
					if t == "" {
						continue
					}
					if strings.HasPrefix(t, "#") {
						insertAt = i
					}
					break
				}
				src = append(append([]string{}, src...), "")
			}
			outLines = append(kept[:insertAt:insertAt], append(src, kept[insertAt:]...)...)
			notes = append(notes, "restored the original chapters verbatim")
		}
	}
	text := strings.Join(outLines, "\n")
	var removed []string
	text = dropInventedURLLines(text, allowed, &removed)
	if len(removed) > 0 {
		notes = append(notes, "removed link(s) not found in the inputs: "+strings.Join(removed, ", "))
	}
	text = collapseBlankLines(strings.TrimSpace(text))
	if len(notes) > 0 {
		rationale = strings.TrimSpace(rationale + " [ViewForge: " + strings.Join(notes, "; ") + "]")
	}
	return text, rationale
}

func collapseBlankLines(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

func stripFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

func looksLikeMarkdown(s string) bool {
	s = stripFences(s)
	return strings.HasPrefix(s, "#") || strings.Contains(s, "\n## ") || strings.Contains(s, "\n# ")
}
