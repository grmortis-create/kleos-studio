package social

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"kleos/internal/ai"
	"kleos/internal/model"
)

// AI rewrites: this file builds the prompts and parses + re-scores the
// answers; the API layer runs them through the studio's AI manager.

// Rewrite targets.
const (
	TargetBio     = "bio"
	TargetCaption = "caption"
)

// RewriteInput is what the prompts need.
type RewriteInput struct {
	Account      *Account
	Post         *Post // caption rewrites
	Creator      *model.Creator
	Context      *Context
	Language     string // el | en
	Tone         string
	Instructions string
	Count        int // options to ask for (1-5, default 3)
}

const systemSocial = `You are ViewForge, a senior short-form strategist who works with Greek creators on Instagram and TikTok: profiles, bios, captions, hashtags and search. You know how Greek audiences search on both apps today (Greek script, Greeklish, English terms).

Principles:
1. Truth first. Use only facts that are in the input. Never invent numbers, results, prices, dates, guests, quotes, links, handles, e-mail addresses or offers. If something is unknown, write around it.
2. Search: both apps match the words people type against names, bios and captions. Put the main topic word early, in natural language, never keyword stuffing.
3. Greek: correct accents (τόνοι), the Greek question mark ";", natural spoken Greek, second person singular (εσύ) unless the creator uses the plural. Keep English terms the creator uses.
4. Fix what the audit flags: every failing or warning check comes with a measurement and a fix.
5. Respect the platform limits exactly (characters are counted as the apps count them, emoji included).

Output: exactly ONE JSON object - no markdown code fences, no text before or after it. Use straight double quotes and escape line breaks inside strings as \n.`

func languageLine(lang string) string {
	if lang == "en" {
		return "OUTPUT LANGUAGE: English."
	}
	return "OUTPUT LANGUAGE: Greek (Ελληνικά) with correct accents. Hashtags may also use Greeklish or English forms people search for."
}

func (in RewriteInput) count() int {
	switch {
	case in.Count <= 0:
		return 3
	case in.Count > 5:
		return 5
	}
	return in.Count
}

func platformName(p string) string {
	if p == TikTok {
		return "TikTok"
	}
	return "Instagram"
}

func writeCreator(b *strings.Builder, in RewriteInput) {
	if c := in.Creator; c != nil {
		fmt.Fprintf(b, "YOUTUBE CHANNEL: %s", c.Title)
		if c.Handle != "" {
			fmt.Fprintf(b, " (%s)", c.Handle)
		}
		if c.Category != "" {
			fmt.Fprintf(b, " · niche: %s", c.Category)
		}
		b.WriteString("\n")
		if u := c.Socials[model.PlatYouTube]; u != "" {
			fmt.Fprintf(b, "YouTube URL: %s\n", u)
		} else if c.Handle != "" {
			fmt.Fprintf(b, "YouTube URL: https://www.youtube.com/%s\n", "@"+strings.TrimPrefix(c.Handle, "@"))
		}
	}
	if in.Context != nil {
		if ts := in.Context.topics(nil); len(ts) > 0 {
			fmt.Fprintf(b, "TOPIC KEYWORDS (what this creator is searched for): %s\n", strings.Join(ts, ", "))
		}
	}
}

func writeChecks(b *strings.Builder, title string, es model.ElementScore) {
	fmt.Fprintf(b, "\n%s - score %.1f/10\n", title, es.Score)
	n := 0
	for _, c := range es.Checks {
		if c.Status != model.CheckFail && c.Status != model.CheckWarn {
			continue
		}
		n++
		fmt.Fprintf(b, "- [%s, %s impact] %s: %s", c.Status, c.Impact, c.Label, c.Detail)
		if c.Fix != "" {
			fmt.Fprintf(b, " → fix: %s", c.Fix)
		}
		b.WriteString("\n")
	}
	if n == 0 {
		b.WriteString("- every check passes; improve clarity and search without breaking any rule\n")
	}
}

// BioPrompt builds the prompt for better bios (and display names).
func BioPrompt(in RewriteInput) (system, prompt string, err error) {
	acc := in.Account
	if acc == nil {
		return "", "", errors.New("no account")
	}
	ctx := in.Context
	if ctx == nil {
		ctx = &Context{Creator: in.Creator}
	}
	topics := ctx.topics(nil)
	var b strings.Builder
	writeCreator(&b, in)
	fmt.Fprintf(&b, "\n%s PROFILE @%s\n", strings.ToUpper(platformName(acc.Platform)), acc.Handle)
	fmt.Fprintf(&b, "Name: %s\nBio (%d characters): %s\nLink in bio: %s\n", orNone(acc.DisplayName), Runes(acc.Bio), orNone(acc.Bio), orNone(acc.Website))
	if acc.Followers > 0 {
		fmt.Fprintf(&b, "Followers: %d\n", acc.Followers)
	}
	writeChecks(&b, "BIO AUDIT", ScoreBio(acc, ctx, topics))
	writeChecks(&b, "PROFILE AUDIT", scoreProfile(acc, ctx, topics))
	limit, nameMax := BioLimit(acc.Platform), 64
	if acc.Platform == TikTok {
		nameMax = TTNicknameMax
	}
	fmt.Fprintf(&b, "\n---\nTASK: Write %d better %s bios for this creator, each with a matching display name.\n\n", in.count(), platformName(acc.Platform))
	fmt.Fprintf(&b, `RULES
- Bio: at most %d characters including spaces, emoji and line breaks (hard limit). Use the space: who the creator is, the topic (main keyword in the first line), and a call to action that points at the link.
- Name: at most %d characters, the creator's name plus one topic keyword not already in the username (e.g. "Maria | Greek recipes").
- Only links, handles and facts from the input. Do not write a URL into the bio unless it is in the input.
- At most 3 emoji. No hashtags unless the creator uses one as a brand.
- Vary the angle across options; one option stays close to the current bio but fixes it.
`, limit, nameMax)
	if in.Tone != "" {
		fmt.Fprintf(&b, "- Tone: %s\n", in.Tone)
	}
	if s := strings.TrimSpace(in.Instructions); s != "" {
		fmt.Fprintf(&b, "- Extra instructions from the team: %s\n", s)
	}
	b.WriteString("\n" + languageLine(in.Language) + "\n")
	b.WriteString(`Return JSON: {"options":[{"bio":"...","name":"...","why":"one sentence"}]}`)
	return systemSocial, b.String(), nil
}

// CaptionPrompt builds the prompt for a better caption + hashtags of a post.
func CaptionPrompt(in RewriteInput) (system, prompt string, err error) {
	acc, p := in.Account, in.Post
	if acc == nil || p == nil {
		return "", "", errors.New("no post")
	}
	ctx := in.Context
	if ctx == nil {
		ctx = &Context{Creator: in.Creator}
	}
	topics := ctx.topics(nil)
	capES, tagES := ScoreCaption(acc, p, ctx, topics)
	var b strings.Builder
	writeCreator(&b, in)
	fmt.Fprintf(&b, "\n%s POST (%s", strings.ToUpper(platformName(acc.Platform)), p.Kind)
	if p.DurationSec > 0 {
		fmt.Fprintf(&b, ", %.0f s", p.DurationSec)
	}
	if !p.PostedAt.IsZero() {
		fmt.Fprintf(&b, ", posted %s", p.PostedAt.Format("2006-01-02"))
	}
	b.WriteString(")\n")
	fmt.Fprintf(&b, "Current caption (%d characters):\n%s\n", Runes(p.Caption), orNone(p.Caption))
	writeChecks(&b, "CAPTION AUDIT", capES)
	writeChecks(&b, "HASHTAG AUDIT", tagES)
	limit := CaptionLimit(acc.Platform)
	tagRule := "3-5 topical hashtags (Instagram allows at most 5); never #explore, #reels, #viral style tags"
	if acc.Platform == TikTok {
		tagRule = "2-3 topical hashtags (TikTok's advice; at most 5); never #fyp, #foryou, #viral style tags"
	}
	fmt.Fprintf(&b, "\n---\nTASK: Write %d better captions for this post, each with its hashtags.\n\n", in.count())
	fmt.Fprintf(&b, `RULES
- Caption: at most %d characters including the hashtags. The first line (under 125 characters) holds the main search keyword and the hook.
- Describe only what the current caption says the post is about; do not invent details.
- End with one ask: send it to a friend, save it, or answer a question.
- Hashtags: %s. Put them in "hashtags" (with #), not inside "caption"; they are appended at the end.
`, limit, tagRule)
	if in.Tone != "" {
		fmt.Fprintf(&b, "- Tone: %s\n", in.Tone)
	}
	if s := strings.TrimSpace(in.Instructions); s != "" {
		fmt.Fprintf(&b, "- Extra instructions from the team: %s\n", s)
	}
	b.WriteString("\n" + languageLine(in.Language) + "\n")
	b.WriteString(`Return JSON: {"options":[{"caption":"...","hashtags":["#..."],"why":"one sentence"}]}`)
	return systemSocial, b.String(), nil
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(none)"
	}
	return s
}

// BioOption is one AI bio with its score.
type BioOption struct {
	Bio         string             `json:"bio"`
	Name        string             `json:"name,omitempty"`
	Why         string             `json:"why,omitempty"`
	Chars       int                `json:"chars"`
	Score       model.ElementScore `json:"score"`       // bio element
	Profile     model.ElementScore `json:"profile"`     // profile element with the new name
	ScoreBefore float64            `json:"scoreBefore"` // current bio
	OverLimit   bool               `json:"overLimit"`
}

// CaptionOption is one AI caption with its score.
type CaptionOption struct {
	Caption      string             `json:"caption"` // with the hashtags appended
	Text         string             `json:"text"`    // without hashtags
	Hashtags     []string           `json:"hashtags"`
	Why          string             `json:"why,omitempty"`
	Chars        int                `json:"chars"`
	Score        float64            `json:"score"` // caption + hashtags (post weights)
	CaptionScore model.ElementScore `json:"captionScore"`
	HashtagScore model.ElementScore `json:"hashtagScore"`
	ScoreBefore  float64            `json:"scoreBefore"`
	OverLimit    bool               `json:"overLimit"`
}

// ParseBioAnswer reads the AI answer and re-scores every option with the
// rubric, best first.
func ParseBioAnswer(text string, acc *Account, ctx *Context) ([]BioOption, error) {
	var res struct {
		Options []struct {
			Bio  string `json:"bio"`
			Name string `json:"name"`
			Why  string `json:"why"`
		} `json:"options"`
	}
	if err := decodeAnswer(text, &res); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = &Context{}
	}
	topics := ctx.topics(nil)
	before := ScoreBio(acc, ctx, topics).Score
	var out []BioOption
	for _, o := range res.Options {
		bio := strings.TrimSpace(o.Bio)
		if bio == "" {
			continue
		}
		cand := *acc
		cand.Bio = bio
		if n := strings.TrimSpace(o.Name); n != "" {
			cand.DisplayName = n
		}
		opt := BioOption{Bio: bio, Name: strings.TrimSpace(o.Name), Why: strings.TrimSpace(o.Why), Chars: Runes(bio),
			Score: ScoreBio(&cand, ctx, topics), Profile: scoreProfile(&cand, ctx, topics), ScoreBefore: before}
		opt.OverLimit = opt.Chars > BioLimit(acc.Platform)
		out = append(out, opt)
	}
	if len(out) == 0 {
		return nil, errors.New("the AI answer has no bio")
	}
	sortStable(out, func(a, b BioOption) bool {
		if a.OverLimit != b.OverLimit {
			return !a.OverLimit
		}
		return a.Score.Score+a.Profile.Score > b.Score.Score+b.Profile.Score
	})
	return out, nil
}

// ParseCaptionAnswer reads the AI answer and re-scores every option.
func ParseCaptionAnswer(text string, acc *Account, p *Post, ctx *Context) ([]CaptionOption, error) {
	var res struct {
		Options []struct {
			Caption  string   `json:"caption"`
			Hashtags []string `json:"hashtags"`
			Why      string   `json:"why"`
		} `json:"options"`
	}
	if err := decodeAnswer(text, &res); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = &Context{}
	}
	topics := ctx.topics(nil)
	bc, bh := ScoreCaption(acc, p, ctx, topics)
	before := postScore(bc, bh)
	var out []CaptionOption
	for _, o := range res.Options {
		body := strings.TrimSpace(o.Caption)
		if body == "" {
			continue
		}
		var tags []string
		seen := map[string]bool{}
		for _, t := range append(o.Hashtags, hashList(body)...) {
			t = "#" + strings.TrimLeft(strings.TrimSpace(t), "#")
			if t == "#" || seen[strings.ToLower(t)] {
				continue
			}
			seen[strings.ToLower(t)] = true
			tags = append(tags, t)
		}
		full := body
		missing := []string{}
		for _, t := range tags {
			if !strings.Contains(strings.ToLower(body), strings.ToLower(t)) {
				missing = append(missing, t)
			}
		}
		if len(missing) > 0 {
			full += "\n\n" + strings.Join(missing, " ")
		}
		cand := *p
		cand.Caption, cand.NoCaption = full, false
		c, h := ScoreCaption(acc, &cand, ctx, topics)
		opt := CaptionOption{Caption: full, Text: strings.TrimSpace(plainTags(body)), Hashtags: tags, Why: strings.TrimSpace(o.Why),
			Chars: Runes(full), Score: postScore(c, h), CaptionScore: c, HashtagScore: h, ScoreBefore: before}
		if acc.Platform == TikTok {
			opt.OverLimit = UTF16Len(full) > TTCaptionAPI
		} else {
			opt.OverLimit = opt.Chars > IGCaptionMax
		}
		out = append(out, opt)
	}
	if len(out) == 0 {
		return nil, errors.New("the AI answer has no caption")
	}
	sortStable(out, func(a, b CaptionOption) bool {
		if a.OverLimit != b.OverLimit {
			return !a.OverLimit
		}
		return a.Score > b.Score
	})
	return out, nil
}

func hashList(s string) []string {
	var out []string
	for _, t := range Hashtags(s) {
		out = append(out, "#"+t)
	}
	return out
}

// plainTags removes trailing hashtag lines from a caption body.
func plainTags(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 {
		l := strings.TrimSpace(lines[len(lines)-1])
		if l != "" && strings.TrimSpace(reHashtag.ReplaceAllString(l, "")) != "" {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func postScore(c, h model.ElementScore) float64 {
	sum, w := 0.0, 0.0
	for _, e := range []model.ElementScore{c, h} {
		if e.Available {
			sum += e.Score * postWeights[e.Element]
			w += postWeights[e.Element]
		}
	}
	if w == 0 {
		return 0
	}
	return round1(sum / w)
}

func decodeAnswer(text string, v any) error {
	js, err := ai.ExtractJSON(text)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(js), v); err != nil {
		return fmt.Errorf("the AI answer is not the expected JSON: %w", err)
	}
	return nil
}

func sortStable[T any](xs []T, less func(a, b T) bool) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && less(xs[j], xs[j-1]); j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
