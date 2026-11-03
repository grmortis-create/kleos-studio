package ai

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// System prompt (shared by every task)
// ---------------------------------------------------------------------------

const systemCore = `You are ViewForge, a senior YouTube growth strategist who works with Greek creators: search (SEO), packaging (title + thumbnail), descriptions, tags, links and channel strategy. You know how Greek audiences search, click and watch on YouTube today.

Principles:
1. Truth first. Use only facts that are in the input. Never invent numbers, results, prices, dates, guests, quotes, timestamps/chapters, links, handles or e-mail addresses. If something is unknown, write around it - do not guess.
2. Packaging is one unit: the title adds what the thumbnail cannot show, the thumbnail shows what the title cannot say. Never promise what the video does not deliver.
3. Search: the main keyword - the words a viewer would actually type - goes in the first 3-5 words. One clear topic per title. Natural language, never keyword stuffing.
4. Greek market: viewers search in Greek, in Greeklish (Latin letters, e.g. "syntages", "pws na") and often without accents; many tech, gaming and beauty terms are searched in English. Write proper Greek: correct accents (τόνοι) and diaeresis, the Greek question mark ";" and «» quotes. Words written in ALL CAPS take no accents (ΑΠΙΣΤΕΥΤΟ, not ΑΠΊΣΤΕΥΤΟ). Sound like a Greek creator talking to their audience - direct, spoken, usually second person singular (εσύ) unless the channel uses the plural - never like a translation from English ("Σε αυτό το βίντεο θα σας δείξουμε..." is weak). Keep English terms the channel itself uses (vlog, setup, review, unboxing, gameplay).
5. Fix what the audit flags: every failing or warning check comes with a measurement and a fix. Address the high-impact ones explicitly.
6. Mobile first: most views come from phones (Home, Suggested, Shorts feed). Be short, specific and scannable.

Output: exactly ONE JSON object - no markdown code fences, no text before or after it. Use straight double quotes and escape line breaks inside strings as \n.`

// ---------------------------------------------------------------------------
// Reusable rule blocks
// ---------------------------------------------------------------------------

const titleRules = `TITLE RULES
- 40-70 characters each (hard maximum 100), counting spaces and emoji. For a Short: at most 60.
- Front-load the main keyword/topic in the first 3-5 words; be specific to THIS video (concrete nouns from the description, tags and current title). Add no detail the input does not support (occasions, ingredients, results, people).
- Vary the angle across variants: curiosity, benefit, how-to, list/number (only numbers the input supports), story/personal, contrarian/myth-busting, challenge/test, comparison.
- At most one emoji per title, only if it adds meaning. No hashtags. No sentence in ALL CAPS (one emphasised word is fine). No clickbait the video cannot pay off, no fake urgency.
- Fix the weaknesses the audit lists for the current title. Include one "safe" variant that stays close to the current title but fixes it.
- "why": one sentence on why it should beat the current title (search intent, click motivation, audit fix).`

const descriptionRules = `DESCRIPTION RULES (plain text - YouTube does not render markdown: no **bold**, no # headings)
1. Hook: 1-2 sentences, the main keyword within the first 150 characters (this shows in search and above "...more"). A reason to watch - not "In this video...".
2. 2-3 short paragraphs (2-4 sentences) on what the viewer gets: concrete, scannable, with secondary keywords used naturally. Only claims supported by the input.
3. Chapters: if the CURRENT description has timestamps/chapters, copy them VERBATIM (same times, labels and order) under a short heading. If it has none, do NOT create any.
4. Call to action: 1-2 specific lines (subscribe, a topic question to comment on, or what to watch next).
5. Socials block: a short heading, then one line per platform "Label: URL" with EXACTLY the URLs under "Canonical socials" (do not change, shorten or add any). If there are none, use the official channel links; if neither exists, omit the block. A social link in the current description that differs from the canonical URL of the same platform is outdated - drop it. Keep other legitimate links from the current description (sponsors, affiliate, gear) unchanged.
6. Last line: exactly 3 relevant hashtags (#keyword, no spaces).
Aim for 1,200-2,500 characters (max 5,000). Light emoji as bullet markers are fine.`

const tagRules = `TAG RULES
- 10-20 tags, all tags together <= 480 characters (a tag with spaces costs 2 extra characters).
- Tag 1 = the exact primary keyword. Then close variants, long-tail phrases (3-5 words) with real search intent, broader topic tags, and one channel brand tag (the channel name as written).
- Greek-language channel: include the Greek form (with accents), the Greeklish form (as Greeks type it, e.g. "syntages kotopoulo", "pws na") and the English term when Greeks also search in English. Never translate the brand name.
- No '#', no commas inside a tag, no duplicates, no unrelated trending terms, no other channels' names.`

const thumbConceptRules = `THUMBNAIL CONCEPT RULES
Goal: the thumbnail these viewers would actually click, true to what the video contains.
- "videoType": highlights | tutorial | review | reaction | vlog | challenge | gaming | news | podcast | comedy | other. Design for it: highlights - the peak moment and energy, heavy bold italic text, bright fill, thick dark stroke, glow; tutorial - the finished result, clean bold text; review - the product big, a verdict word; reaction/comedy - a big expressive face, one punchy word; challenge - the stakes or the number.
- "textOverlay": the best text, at most 4 words in the output language ("" for no text), from the content (title, description, chapters, tags) and the current image; it complements, not repeats, the title. Greek capitals take no accents.
- "textOptions": 4 options, best first (= textOverlay), at most 4 words each, different angles (curiosity, result or number, emotion, question), each with a short "why".
- "textStyle": the look of the text for this video type, bold and nice-looking like top creators: weight and case, fill hex, thick outline / glow / colored box, size (share of the height), position (not bottom-right).
- "composition": subject placement and scale, background, where the text sits; keep the bottom-right corner clear (duration badge); readable at 168x94 px.
- "colors": 2-3 dominant colors with hex codes that contrast with YouTube's white and dark themes.
- "emotion": the expression/feeling to show (only if a person fits the video).
- "concept": one short paragraph describing the idea.
- "prompt": an image-generation prompt in ENGLISH for a click-worthy thumbnail of this video - subject, expression, the key moment, lighting, background, palette, lens, style; one focal point, strong contrast; 16:9, 1280x720; clear space for the text. Do NOT write the words of the text in the prompt and add no other letters, logos or watermarks (the studio adds the chosen text itself).`

// ---------------------------------------------------------------------------
// Task definitions
// ---------------------------------------------------------------------------

// tasteTasks get the agency's earlier picks in the prompt.
var tasteTasks = map[string]bool{model.TaskTitles: true, model.TaskDescription: true, model.TaskFull: true, model.TaskQuick: true}

// taskDef is the instruction block and JSON shape of one task.
type taskDef struct {
	Elements []string // audit elements to show
	Intro    string
	Rules    string
	Schema   string
}

var taskDefs = map[string]taskDef{
	model.TaskTitles: {
		Elements: []string{model.ElTitle, model.ElThumbnail},
		Intro:    "TASK: Write {COUNT} title variants for this video, strongest first.",
		Rules:    titleRules,
		Schema:   `{"titles":[{"text":"...","angle":"curiosity|benefit|how-to|list|story|contrarian|challenge|comparison","why":"..."}]}`,
	},
	model.TaskDescription: {
		Elements: []string{model.ElDescription, model.ElLinks},
		Intro:    "TASK: Write the complete YouTube description for this video, ready to paste.",
		Rules:    descriptionRules,
		Schema:   `{"description":"full text with \n line breaks","hashtags":["#...","#...","#..."],"rationale":"what you fixed vs the audit, 1-3 sentences"}`,
	},
	model.TaskTags: {
		Elements: []string{model.ElTags, model.ElTitle},
		Intro:    "TASK: Write the tag set for this video.",
		Rules:    tagRules,
		Schema:   `{"tags":["primary keyword","..."],"rationale":"the keyword strategy in 1-2 sentences"}`,
	},
	model.TaskThumbnail: {
		Elements: []string{model.ElThumbnail, model.ElTitle},
		Intro:    "TASK: Critique the current thumbnail and design a better one.",
		Rules: `CRITIQUE (judge at phone size, about 168x94 px in the feed)
- Focal point: one clear subject? Faces and emotion: readable expression, eye contact, size? Text: <= 4 words, legible small, weight, contrast/outline? Contrast and color: does it pop on white and dark UI? Clutter? Does it complement the title or repeat it? Is the bottom-right corner (duration badge) clear?
- "strengths" and "problems": short, concrete bullet sentences, most important first.
- "aiScore": 1-10 (10 = top 1% thumbnail in this niche; 5 = average).

` + thumbConceptRules,
		Schema: `{"critique":"...","strengths":["..."],"problems":["..."],"aiScore":6.5,"concept":"...","videoType":"highlights","textOverlay":"...","textOptions":[{"text":"...","why":"..."}],"textStyle":"...","composition":"...","colors":"...","emotion":"...","prompt":"..."}`,
	},
	model.TaskLinks: {
		Elements: []string{model.ElLinks, model.ElDescription},
		Intro:    "TASK: Audit and fix the social / official links of this video's description.",
		Rules: `RULES
- The canonical socials are the source of truth: the correct set = every canonical social (URL verbatim) + official channel links whose platform is not already covered. Use the canonical URL even when the description has a different or outdated one.
- In "rationale", list what was wrong: missing platforms, outdated or wrong handles, shortened or broken-looking URLs, duplicates, links to a different account, tracking parameters, http instead of https. If nothing was wrong, say so.
- Never invent a URL or handle: a platform that is not in the inputs is not in the output.
- "platform" is one of: instagram, tiktok, facebook, x, threads, youtube, discord, twitch, kick, patreon, spotify, linkedin, snapchat, pinterest, telegram, whatsapp, linktree, email, website, shop, other. Use "mailto:" URLs for e-mail.
- Order: canonical socials first (in the given order), then the rest.`,
		Schema: `{"links":[{"platform":"instagram","url":"https://...","handle":"@...","label":"Instagram"}],"rationale":"what was wrong and what changed"}`,
	},
	model.TaskFull: {
		Elements: []string{model.ElTitle, model.ElThumbnail, model.ElDescription, model.ElTags, model.ElLinks},
		Intro:    "TASK: Optimize this video's full packaging and metadata in one pass: 5 titles (strongest first), the complete description, the tag set and a thumbnail concept. Keep them consistent: the same primary keyword, and a thumbnail that complements title 1.",
		Rules:    titleRules + "\n\n" + descriptionRules + "\n\n" + tagRules + "\n\n" + thumbConceptRules,
		Schema:   `{"titles":[{"text":"...","angle":"...","why":"..."}],"description":"...","hashtags":["#...","#...","#..."],"tags":["..."],"thumbnail":{"critique":"...","strengths":["..."],"problems":["..."],"aiScore":null,"concept":"...","videoType":"highlights","textOverlay":"...","textOptions":[{"text":"...","why":"..."}],"textStyle":"...","composition":"...","colors":"...","emotion":"...","prompt":"..."},"rationale":"the main fixes vs the audit, 2-3 sentences"}`,
	},
	model.TaskQuick: {
		Elements: []string{model.ElTitle, model.ElDescription, model.ElTags, model.ElLinks},
		Intro:    "TASK: One-click check. Write 3 title options and 3 complete description options for this video, each with a clearly different angle (strongest first), plus one tag set. The agency picks one title and one description.",
		Rules:    titleRules + "\n\n" + descriptionRules + "\n\n" + tagRules,
		Schema:   `{"titles":[{"text":"...","angle":"curiosity|benefit|how-to|list|story|contrarian|challenge|comparison","why":"..."}],"descriptions":[{"text":"full description with \n line breaks","angle":"story|benefit|keyword-first|list|hype","why":"..."}],"hashtags":["#...","#...","#..."],"tags":["..."]}`,
	},
	model.TaskChannelStrategy: {
		Elements: nil,
		Intro:    "TASK: Write the packaging & growth strategy for this channel - a markdown document for the agency team and the creator.",
		Rules: `Use the channel data, the aggregated audit (scores, most frequent issues) and the video list (performance vs the channel median) to find what already works and what holds the channel back. Be specific to this channel - no generic YouTube advice. Do not invent statistics; when data is missing, say what to measure.
Sections (## headings written in the output language, in this order):
1. Packaging diagnosis - 4-6 bullets grounded in the data (quote the given numbers).
2. Top 5 priorities ranked by impact - each with what, why (data), how (concrete steps) and effort (low/medium/high).
3. Title formulas - 5-8 formulas that fit the niche, each with one example built from the channel's real topics.
4. Thumbnail style guide - subject/face, text (<= 4 words), fonts, colors (hex), layout, branding consistency, what to stop doing.
5. Description template - fill-in template: hook, value, chapters, CTA, socials block with the canonical links, hashtags.
6. Tag strategy - primary / variants / Greeklish / English / brand, with examples for this niche.
7. 30-day action plan - week 1 to week 4; name the existing videos to repackage first (by title) and why.`,
		Schema: `{"text":"the full markdown document","rationale":"2-3 sentence executive summary"}`,
	},
	model.TaskOutreach: {
		Elements: []string{model.ElTitle, model.ElThumbnail, model.ElDescription, model.ElTags, model.ElLinks},
		Intro:    "TASK: Write a cold pitch e-mail from our agency to this creator (a lead). Goal: a short call (15-20 minutes).",
		Rules: `RULES
- Tone: warm, respectful, professional, peer to peer. No hype, no flattery overload, no guarantees, no invented numbers, clients or case studies.
- Open personally: show we actually watched the channel (name a real video or topic from the input).
- 2-3 concrete observations from the audit, phrased as opportunities, not criticism; use measured numbers only if they are given.
- 3 quick wins specific to this channel, one line each.
- Clear, low-friction CTA: a short call this week or next.
- Sign-off: {SENDER}
- Body <= 180 words, plain text. Subject <= 60 characters, specific, not spammy (no ALL CAPS, no "!!!", no emoji).
- Greek: use the polite plural (εσείς) for a first contact unless the channel is clearly informal; stay consistent.`,
		Schema: `{"subject":"...","text":"plain-text e-mail body with \n line breaks","rationale":"why this angle, 1-2 sentences"}`,
	},
	model.TaskShortsMetadata: {
		Elements: []string{model.ElTitle, model.ElDescription, model.ElTags},
		Intro:    "TASK: Write the metadata for this YouTube Short (a vertical clip).",
		Rules: `RULES
- "titles": 3 options, best first, each <= 60 characters, the hook in the first 3 words (curiosity or payoff), at most one emoji, no hashtags.
- "description": 1-3 short lines that add context and a soft CTA to the full video or channel (no URLs unless they are in the input), then 2-3 hashtags on the last line (#shorts is optional and counts as one of them).
- "hashtags": the same 2-3 hashtags.
- "tags": 8-12 tags - primary keyword first; Greek + Greeklish + English variants for Greek channels; the channel brand tag.`,
		Schema: `{"titles":[{"text":"...","angle":"...","why":"..."}],"description":"...","hashtags":["#..."],"tags":["..."]}`,
	},
	model.TaskJudge: {
		Elements: []string{model.ElTitle, model.ElThumbnail, model.ElDescription, model.ElTags, model.ElLinks},
		Intro:    "TASK: You are the judge of an A/B arena. Rank the candidate suggestions for this video and pick the winner.",
		Rules: `CRITERIA (in this order)
1. Faithfulness to the input - an invented fact, link or timestamp disqualifies a candidate.
2. Expected click-through and search performance in the Greek market.
3. How well it fixes the audit's failing checks.
4. Language quality: natural Greek (or the target language), correct accents.
5. Rule compliance: lengths, counts, formats.
Candidates are numbered [0] to [N-1]; refer to them by that index.`,
		Schema: `{"winner":0,"ranking":[{"index":0,"score":8.5,"reason":"..."}],"rationale":"why the winner wins, 2-4 sentences"}`,
	},
}

// SupportedTasks returns the task ids RunTask accepts.
func SupportedTasks() []string {
	out := make([]string, 0, len(taskDefs))
	for k := range taskDefs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// Prompt building
// ---------------------------------------------------------------------------

// ResolveLanguage returns "el" or "en" for a TaskInput ("auto" = the
// creator's language; Greek is the default for this market).
func ResolveLanguage(in TaskInput) string {
	switch l := strings.ToLower(strings.TrimSpace(in.Language)); l {
	case "el", "gr", "greek":
		return "el"
	case "en", "english":
		return "en"
	}
	if in.Creator != nil {
		switch strings.ToLower(in.Creator.Language) {
		case "el":
			return "el"
		case "en":
			return "en"
		case "mixed":
			if in.Creator.GreekRatio >= 0.35 || in.Creator.GreekRatio == 0 {
				return "el"
			}
			return "en"
		}
		if in.Creator.GreekRatio >= 0.35 {
			return "el"
		}
		if in.Creator.GreekRatio > 0 {
			return "en"
		}
	}
	if in.Video != nil {
		for _, l := range []string{in.Video.DefaultLanguage, in.Video.AudioLanguage} {
			l = strings.ToLower(l)
			if strings.HasPrefix(l, "el") {
				return "el"
			}
			if strings.HasPrefix(l, "en") {
				return "en"
			}
		}
	}
	return "el"
}

func languageLine(lang string) string {
	if lang == "en" {
		return "OUTPUT LANGUAGE: English. Write every text field (including explanations) in natural English."
	}
	return "OUTPUT LANGUAGE: Greek (Ελληνικά). Write every text field (including explanations) in natural Greek with correct accents. Exceptions: the image-generation \"prompt\" is always English; tags also carry Greeklish/English variants as the rules say."
}

// BuildTaskPrompt returns the system and user prompt for a task. vision says
// whether in.ThumbImage will be attached to the request.
func BuildTaskPrompt(in TaskInput, vision bool) (system, prompt string, err error) {
	def, ok := taskDefs[in.Task]
	if !ok {
		if in.Task == model.TaskThumbnailImage {
			return "", "", fmt.Errorf("ai: task %q is handled by the image generators (internal/creative)", in.Task)
		}
		return "", "", fmt.Errorf("ai: unknown task %q", in.Task)
	}
	switch in.Task {
	case model.TaskChannelStrategy:
		if in.Creator == nil {
			return "", "", fmt.Errorf("ai: task %s needs a creator", in.Task)
		}
	case model.TaskOutreach:
		if in.Creator == nil {
			return "", "", fmt.Errorf("ai: task %s needs a creator", in.Task)
		}
	case model.TaskJudge:
		if len(in.Candidates) < 2 {
			return "", "", fmt.Errorf("ai: task %s needs at least 2 candidates", in.Task)
		}
	default:
		if in.Video == nil {
			return "", "", fmt.Errorf("ai: task %s needs a video", in.Task)
		}
	}
	lang := ResolveLanguage(in)

	var b strings.Builder
	writeChannel(&b, in.Creator, in.Task)
	if in.Video != nil {
		writeVideo(&b, in.Video, in.Creator, in.Task)
	}
	if in.Task == model.TaskThumbnail || in.Task == model.TaskFull {
		writeThumbState(&b, in.Video, vision, len(in.ThumbImage) > 0)
	}
	if in.Scores != nil && len(def.Elements) > 0 {
		writeAudit(&b, in.Scores, def.Elements)
	}
	if in.Creator != nil && (in.Task == model.TaskChannelStrategy || in.Task == model.TaskOutreach) {
		writeChannelAudit(&b, in.Creator)
	}
	if len(in.Videos) > 0 && (in.Task == model.TaskChannelStrategy || in.Task == model.TaskOutreach || in.Task == model.TaskTitles) {
		writeVideoList(&b, in.Videos, in.Creator, in.Task)
	}
	if in.Task == model.TaskJudge {
		writeCandidates(&b, in.Candidates)
	}
	if t := strings.TrimSpace(in.Taste); t != "" && tasteTasks[in.Task] {
		b.WriteString("\n## What this agency picked before (learn its taste)\n" + truncate(t, 1800) +
			"\nWrite in the style, angle and length of the picked options; avoid the style of the ones it passed over.\n")
	}

	b.WriteString("\n---\n")
	intro := def.Intro
	count := in.Count
	if count <= 0 {
		count = 6
	}
	if count > 12 {
		count = 12
	}
	intro = strings.ReplaceAll(intro, "{COUNT}", fmt.Sprint(count))
	b.WriteString(intro + "\n\n")
	rules := def.Rules
	if in.Task == model.TaskOutreach {
		sender := strings.TrimSpace(in.User)
		if sender == "" {
			sender = `end with a friendly closing and the placeholder "[Όνομα]" (or "[Name]" in English) for the sender's name - do not invent a name or company`
		} else {
			sender = "end with a friendly closing and the sender's name: " + sender + " - do not invent a company name"
		}
		rules = strings.ReplaceAll(rules, "{SENDER}", sender)
	}
	if in.Task == model.TaskThumbnail || in.Task == model.TaskFull {
		if vision {
			rules = "The current thumbnail image is attached: critique what you actually see.\n" + rules
		} else {
			rules = "You cannot see the current image: base the critique ONLY on the measured metrics and the audit (say so briefly in \"critique\") and set \"aiScore\" to null.\n" + rules
		}
	}
	b.WriteString(rules + "\n\n")
	b.WriteString(languageLine(lang) + "\n")
	if t := strings.TrimSpace(in.Tone); t != "" {
		b.WriteString("TONE: " + t + "\n")
	}
	if ins := strings.TrimSpace(in.Instructions); ins != "" {
		b.WriteString("EXTRA INSTRUCTIONS FROM THE STRATEGIST (follow them unless they conflict with the truth rules):\n" + truncate(ins, 2000) + "\n")
	}
	b.WriteString("\nReturn exactly one JSON object with this shape:\n" + def.Schema + "\n")
	return systemCore, b.String(), nil
}

// ---------------------------------------------------------------------------
// Context writers
// ---------------------------------------------------------------------------

func writeChannel(b *strings.Builder, c *model.Creator, task string) {
	if c == nil {
		return
	}
	b.WriteString("## Channel\n")
	line(b, "Name", c.Title)
	if c.Handle != "" {
		h := c.Handle
		if !strings.HasPrefix(h, "@") {
			h = "@" + h
		}
		line(b, "Handle", h)
	}
	line(b, "Niche", c.Category)
	lang := c.Language
	if c.GreekRatio > 0 {
		lang = fmt.Sprintf("%s (Greek script in %.0f%% of titles/descriptions)", firstNonEmpty(lang, "unknown"), c.GreekRatio*100)
	}
	line(b, "Language", lang)
	line(b, "Country", c.Country)
	if c.Subscribers > 0 {
		line(b, "Subscribers", fmtInt(c.Subscribers))
	}
	if c.VideoCount > 0 {
		line(b, "Videos", fmtInt(c.VideoCount))
	}
	if c.MedianViews > 0 {
		line(b, "Median views per video", fmtInt(c.MedianViews))
	}
	if c.UploadsPerWeek > 0 {
		line(b, "Uploads per week", fmt.Sprintf("%.1f", c.UploadsPerWeek))
	}
	if c.LastUploadAt != nil && !c.LastUploadAt.IsZero() {
		line(b, "Last upload", c.LastUploadAt.Format("2006-01-02"))
	}
	if len(c.Keywords) > 0 {
		line(b, "Channel keywords", strings.Join(limitStrings(c.Keywords, 25), ", "))
	}
	if task == model.TaskChannelStrategy || task == model.TaskOutreach {
		if d := strings.TrimSpace(c.Description); d != "" {
			b.WriteString("- About text: \"\"\"" + truncate(d, 1200) + "\"\"\"\n")
		}
	}
	socials := sortedSocials(c.Socials)
	if len(socials) > 0 {
		b.WriteString("- Canonical socials (the ONLY URLs to use in a socials block, verbatim):\n")
		for _, kv := range socials {
			b.WriteString("  - " + kv[0] + ": " + kv[1] + "\n")
		}
	} else {
		b.WriteString("- Canonical socials: none configured\n")
	}
	if len(c.Links) > 0 {
		b.WriteString("- Official links (channel About section):\n")
		for i, l := range c.Links {
			if i >= 20 {
				break
			}
			label := firstNonEmpty(l.Label, l.Platform)
			b.WriteString("  - " + label + ": " + l.URL + "\n")
		}
	}
	if task == model.TaskOutreach && len(c.Emails) > 0 {
		line(b, "Public contact e-mail", strings.Join(limitStrings(c.Emails, 3), ", "))
	}
	b.WriteString("\n")
}

// socialOrder is the preferred display order of canonical socials.
var socialOrder = []string{
	model.PlatInstagram, model.PlatTikTok, model.PlatFacebook, model.PlatX, model.PlatThreads,
	model.PlatYouTube, model.PlatTwitch, model.PlatKick, model.PlatDiscord, model.PlatPatreon,
	model.PlatSpotify, model.PlatLinkedIn, model.PlatSnapchat, model.PlatPinterest, model.PlatTelegram,
	model.PlatWhatsApp, model.PlatLinktree, model.PlatWebsite, model.PlatShop, model.PlatEmail, model.PlatOther,
}

// sortedSocials returns canonical socials as [platform, url] pairs in a stable
// order.
func sortedSocials(sp model.SocialProfile) [][2]string {
	if len(sp) == 0 {
		return nil
	}
	rank := map[string]int{}
	for i, p := range socialOrder {
		rank[p] = i
	}
	keys := make([]string, 0, len(sp))
	for k, v := range sp {
		if strings.TrimSpace(v) != "" {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, iok := rank[keys[i]]
		rj, jok := rank[keys[j]]
		if !iok {
			ri = 1000
		}
		if !jok {
			rj = 1000
		}
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	out := make([][2]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, [2]string{k, strings.TrimSpace(sp[k])})
	}
	return out
}

func writeVideo(b *strings.Builder, v *model.Video, c *model.Creator, task string) {
	b.WriteString("## Video\n")
	format := "Long-form"
	if v.IsShort {
		format = "Short (vertical, <= 3 min)"
	}
	if v.IsLive {
		format = "Live stream / premiere"
	}
	if v.DurationSec > 0 {
		format += ", duration " + fmtDuration(v.DurationSec)
	}
	line(b, "Format", format)
	if !v.PublishedAt.IsZero() {
		line(b, "Published", v.PublishedAt.Format("2006-01-02"))
	}
	if v.Views > 0 || v.Likes > 0 {
		stats := fmt.Sprintf("%s views, %s likes, %s comments", fmtInt(v.Views), fmtInt(v.Likes), fmtInt(v.Comments))
		if v.EngagementRate > 0 {
			stats += fmt.Sprintf(" (engagement %.1f%%)", v.EngagementRate*100)
		}
		line(b, "Stats", stats)
	}
	if v.Performance > 0 {
		line(b, "Performance", fmt.Sprintf("%.2fx the channel median views (%s)", v.Performance, perfLabel(v.Performance)))
	}
	if v.CategoryID != "" {
		line(b, "YouTube category id", v.CategoryID)
	}
	b.WriteString(fmt.Sprintf("- Current title (%d characters): \"%s\"\n", runeLen(v.Title), v.Title))
	if v.TagsKnown || len(v.Tags) > 0 {
		if len(v.Tags) == 0 {
			b.WriteString("- Current tags: none\n")
		} else {
			b.WriteString(fmt.Sprintf("- Current tags (%d, %d characters): %s\n", len(v.Tags), tagsLen(v.Tags), strings.Join(v.Tags, ", ")))
		}
	} else {
		b.WriteString("- Current tags: unknown (not readable from the source)\n")
	}
	desc := strings.TrimSpace(v.Description)
	if desc == "" {
		b.WriteString("- Current description: empty\n")
	} else {
		b.WriteString(fmt.Sprintf("- Current description (%d characters):\n\"\"\"\n%s\n\"\"\"\n", runeLen(desc), truncate(desc, 5000)))
	}
	if task == model.TaskDescription || task == model.TaskFull || task == model.TaskQuick || task == model.TaskLinks {
		if ch := chapterLines(desc); len(ch) > 0 {
			b.WriteString("- Chapters found in the current description (keep VERBATIM):\n")
			for _, l := range ch {
				b.WriteString("  " + l + "\n")
			}
		} else {
			b.WriteString("- Chapters found in the current description: none (do not create timestamps)\n")
		}
	}
	b.WriteString("\n")
}

func writeThumbState(b *strings.Builder, v *model.Video, vision, haveImage bool) {
	b.WriteString("## Current thumbnail\n")
	switch {
	case vision && haveImage:
		b.WriteString("- The image is attached to this message.\n")
	case haveImage:
		b.WriteString("- The image exists but this model cannot see it.\n")
	default:
		b.WriteString("- No image available.\n")
	}
	if v != nil && v.Thumb != nil {
		t := v.Thumb
		var parts []string
		if t.Width > 0 {
			parts = append(parts, fmt.Sprintf("%dx%d", t.Width, t.Height))
		}
		parts = append(parts, "custom thumbnail: "+yesNo(t.CustomLikely))
		parts = append(parts,
			fmt.Sprintf("brightness %.2f", t.Brightness),
			fmt.Sprintf("contrast %.2f", t.Contrast),
			fmt.Sprintf("contrast at phone size %.2f", t.MobileContrast),
			fmt.Sprintf("colorfulness %.0f", t.Colorfulness),
			fmt.Sprintf("saturation %.2f", t.Saturation),
			fmt.Sprintf("sharpness %.2f", t.Sharpness),
			fmt.Sprintf("clutter %.2f", t.Clutter),
			fmt.Sprintf("text coverage %.0f%%", t.TextCoverage*100),
			fmt.Sprintf("faces %d", t.FaceCount),
		)
		if t.FaceCount > 0 {
			parts = append(parts, fmt.Sprintf("largest face %.0f%% of the frame", t.FaceArea*100))
		}
		parts = append(parts, fmt.Sprintf("subject focus %.2f", t.SubjectFocus))
		if len(t.DominantColors) > 0 {
			parts = append(parts, "dominant colors "+strings.Join(limitStrings(t.DominantColors, 5), " "))
		}
		b.WriteString("- Measured (0-1 scales unless noted): " + strings.Join(parts, "; ") + "\n")
	}
	b.WriteString("\n")
}

// writeAudit lists failing / warning checks of the given elements.
func writeAudit(b *strings.Builder, s *model.VideoScores, elements []string) {
	b.WriteString(fmt.Sprintf("## Current audit (overall %.1f/10, %s)\n", s.Overall, s.Band))
	found := false
	for _, el := range elements {
		es := elementScore(s, el)
		if es == nil || (!es.Available && len(es.Checks) == 0) {
			continue
		}
		found = true
		head := fmt.Sprintf("%s %.1f/10 (%s)", capitalize(el), es.Score, es.Band)
		if !es.Available {
			head = capitalize(el) + ": not available"
		}
		if es.Summary != "" {
			head += " - " + es.Summary
		}
		b.WriteString(head + "\n")
		checks := weakChecks(es.Checks, 10)
		if len(checks) == 0 {
			b.WriteString("  - all checks pass\n")
		}
		for _, c := range checks {
			l := fmt.Sprintf("  - [%s, %s impact] %s", strings.ToUpper(c.Status), c.Impact, c.Label)
			if c.Detail != "" {
				l += ": " + c.Detail
			}
			if c.Fix != "" {
				l += " -> Fix: " + c.Fix
			}
			b.WriteString(l + "\n")
		}
	}
	if !found {
		b.WriteString("- no audit data\n")
	}
	b.WriteString("\n")
}

func elementScore(s *model.VideoScores, el string) *model.ElementScore {
	switch el {
	case model.ElTitle:
		return &s.Title
	case model.ElDescription:
		return &s.Description
	case model.ElTags:
		return &s.Tags
	case model.ElThumbnail:
		return &s.Thumbnail
	case model.ElLinks:
		return &s.Links
	}
	return nil
}

var impactRank = map[string]int{model.ImpactHigh: 0, model.ImpactMedium: 1, model.ImpactLow: 2}

// weakChecks returns failing then warning checks, high impact first.
func weakChecks(checks []model.Check, max int) []model.Check {
	var out []model.Check
	for _, c := range checks {
		if c.Status == model.CheckFail || c.Status == model.CheckWarn {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := out[i].Status == model.CheckFail, out[j].Status == model.CheckFail
		if impactRank[out[i].Impact] != impactRank[out[j].Impact] {
			return impactRank[out[i].Impact] < impactRank[out[j].Impact]
		}
		return si && !sj
	})
	if len(out) > max {
		out = out[:max]
	}
	return out
}

func writeChannelAudit(b *strings.Builder, c *model.Creator) {
	cs := c.Scores
	if cs.VideosAnalyzed == 0 && cs.Overall == 0 {
		return
	}
	b.WriteString(fmt.Sprintf("## Channel audit (%d videos analysed)\n", cs.VideosAnalyzed))
	b.WriteString(fmt.Sprintf("- Overall %.1f/10 (%s). Titles %.1f, thumbnails %.1f, descriptions %.1f, tags %.1f, links %.1f, channel page %.1f\n",
		cs.Overall, cs.Band, cs.Title, cs.Thumbnail, cs.Description, cs.Tags, cs.Links, cs.Channel))
	if len(cs.TopIssues) > 0 {
		b.WriteString("- Most frequent issues:\n")
		for i, is := range cs.TopIssues {
			if i >= 10 {
				break
			}
			l := fmt.Sprintf("  - [%s, %s impact] %s: %d of %d videos", is.Element, is.Impact, is.Label, is.Count, is.Total)
			if is.Fix != "" {
				l += " -> Fix: " + is.Fix
			}
			b.WriteString(l + "\n")
		}
	}
	if checks := weakChecks(cs.ChannelElement.Checks, 8); len(checks) > 0 {
		b.WriteString("- Channel page issues:\n")
		for _, ch := range checks {
			l := fmt.Sprintf("  - [%s] %s", strings.ToUpper(ch.Status), ch.Label)
			if ch.Detail != "" {
				l += ": " + ch.Detail
			}
			b.WriteString(l + "\n")
		}
	}
	b.WriteString("\n")
}

func writeVideoList(b *strings.Builder, vids []model.Video, c *model.Creator, task string) {
	max := 15
	if task == model.TaskTitles {
		max = 8
		b.WriteString("## Other videos of the channel (style and what performs)\n")
	} else {
		b.WriteString("## Videos (title | format | views | performance vs median | overall score)\n")
	}
	for i, v := range vids {
		if i >= max {
			break
		}
		format := "long"
		if v.IsShort {
			format = "short"
		}
		l := fmt.Sprintf("- \"%s\" | %s %s | %s views", truncate(v.Title, 110), format, fmtDuration(v.DurationSec), fmtInt(v.Views))
		if v.Performance > 0 {
			l += fmt.Sprintf(" | %.2fx", v.Performance)
		}
		if v.Scores != nil && v.Scores.Overall > 0 {
			l += fmt.Sprintf(" | %.1f/10", v.Scores.Overall)
		}
		b.WriteString(l + "\n")
	}
	b.WriteString("\n")
}

func writeCandidates(b *strings.Builder, cands []model.SuggestionContent) {
	b.WriteString("## Candidates\n")
	for i, c := range cands {
		b.WriteString(fmt.Sprintf("[%d]\n", i))
		if len(c.Titles) > 0 {
			b.WriteString("Titles:\n")
			for _, t := range c.Titles {
				b.WriteString(fmt.Sprintf("  - %s (%d chars)\n", t.Text, runeLen(t.Text)))
			}
		}
		if c.Description != "" {
			b.WriteString("Description:\n\"\"\"\n" + truncate(c.Description, 3000) + "\n\"\"\"\n")
		}
		if len(c.Tags) > 0 {
			b.WriteString(fmt.Sprintf("Tags (%d, %d chars): %s\n", len(c.Tags), tagsLen(c.Tags), strings.Join(c.Tags, ", ")))
		}
		if len(c.Hashtags) > 0 {
			b.WriteString("Hashtags: " + strings.Join(c.Hashtags, " ") + "\n")
		}
		if t := c.Thumbnail; t != nil {
			b.WriteString(fmt.Sprintf("Thumbnail concept: %s | text: %q | composition: %s | colors: %s\n", t.Concept, t.TextOverlay, t.Composition, t.Colors))
		}
		if len(c.Links) > 0 {
			var ls []string
			for _, l := range c.Links {
				ls = append(ls, l.Platform+" "+l.URL)
			}
			b.WriteString("Links: " + strings.Join(ls, ", ") + "\n")
		}
		if c.Subject != "" {
			b.WriteString("Subject: " + c.Subject + "\n")
		}
		if c.Text != "" {
			b.WriteString("Text:\n\"\"\"\n" + truncate(c.Text, 3000) + "\n\"\"\"\n")
		}
		if c.Raw != "" && c.Text == "" && c.Description == "" && len(c.Titles) == 0 {
			b.WriteString("Raw:\n\"\"\"\n" + truncate(c.Raw, 2000) + "\n\"\"\"\n")
		}
		b.WriteString("\n")
	}
}

// ---------------------------------------------------------------------------
// Formatting helpers
// ---------------------------------------------------------------------------

func line(b *strings.Builder, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	b.WriteString("- " + label + ": " + strings.TrimSpace(value) + "\n")
}

func fmtInt(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprint(n)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func fmtDuration(sec int) string {
	if sec <= 0 {
		return ""
	}
	d := time.Duration(sec) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func perfLabel(p float64) string {
	switch {
	case p >= 1.5:
		return "outperforming"
	case p >= 0.7:
		return "typical"
	default:
		return "underperforming"
	}
}

func yesNo(b bool) string {
	if b {
		return "likely"
	}
	return "unlikely (looks like a frame grab)"
}

func runeLen(s string) int { return len([]rune(s)) }

// capitalize upper-cases the first ASCII letter (element ids).
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// tagsLen is the length YouTube counts for a tag list: characters + commas,
// +2 for a tag that contains a space (it gets quoted).
func tagsLen(tags []string) int {
	n := 0
	for i, t := range tags {
		n += runeLen(t)
		if strings.ContainsRune(t, ' ') {
			n += 2
		}
		if i > 0 {
			n++
		}
	}
	return n
}

func limitStrings(in []string, n int) []string {
	if len(in) > n {
		return in[:n]
	}
	return in
}

// chapterRe matches a description line that starts with a timestamp.
var chapterRe = regexp.MustCompile(`^\s*[\[(]?(?:\d{1,2}:)?\d{1,2}:\d{2}[\])]?(?:\s|$|[-–—:|.])`)

// chapterLines returns the timestamp lines of a description (verbatim,
// trimmed).
func chapterLines(desc string) []string {
	var out []string
	for _, l := range strings.Split(desc, "\n") {
		if chapterRe.MatchString(l) {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}
