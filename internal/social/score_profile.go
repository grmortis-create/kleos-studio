package social

import (
	"fmt"
	"regexp"
	"strings"

	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/socials"
)

// ---------------------------------------------------------------------------
// profile: name keyword, account type, photo, username
// ---------------------------------------------------------------------------

func scoreProfile(acc *Account, ctx *Context, topics []string) model.ElementScore {
	e := newElem(ElProfile)
	if acc.Platform == TikTok {
		ttUsername(e, acc.Handle)
		nameKeyword(e, "tt.profile.name_keyword", acc, topics, TTNicknameMax)
		photo(e, "tt.profile.photo", acc)
		return e.result("no profile data")
	}
	nameKeyword(e, "ig.profile.name_keyword", acc, topics, 0)
	switch {
	case acc.AccountType == TypeBusiness || acc.AccountType == TypeCreator:
		e.add("ig.profile.professional", 1, model.CheckPass, map[string]string{TypeBusiness: "Business", TypeCreator: "Creator"}[acc.AccountType]+" account", "")
	case acc.AccountType == TypePersonal:
		e.add("ig.profile.professional", 0, model.CheckFail, "Personal account", "")
	case acc.Source == SourceOAuth || acc.Source == SourceDiscovery:
		e.add("ig.profile.professional", 1, model.CheckPass, "Professional account (the Instagram API only reads those)", "")
	default:
		e.info("ig.profile.professional", "Account type unknown - set it in “Enter manually” or connect the account")
	}
	photo(e, "ig.profile.photo", acc)
	return e.result("no profile data")
}

// nameKeyword: the display name adds a topic keyword to the username.
func nameKeyword(e *elem, id string, acc *Account, topics []string, maxLen int) {
	name := strings.TrimSpace(acc.DisplayName)
	if name == "" {
		e.add(id, 0, model.CheckFail, "No name set", "")
		return
	}
	if maxLen > 0 && Runes(name) > maxLen {
		e.add(id, 0.3, model.CheckFail, fmt.Sprintf("%d characters (limit %d)", Runes(name), maxLen), "")
		return
	}
	glued := strings.Join(tokens(strings.NewReplacer(".", " ", "_", " ", "-", " ").Replace(acc.Handle)), "")
	var extra []string
	for _, w := range tokens(name) {
		if len([]rune(w)) >= 3 && !strings.Contains(glued, w) && !strings.Contains(glued, fold(scoring.Greeklish(w))) {
			extra = append(extra, w)
		}
	}
	if len(extra) == 0 {
		e.add(id, 0.2, model.CheckFail, "The name only repeats the username “"+name+"”", "")
		return
	}
	var fresh []string
	for _, t := range MatchTopics(name, topics) {
		if len(MatchTopics(strings.NewReplacer(".", " ", "_", " ").Replace(acc.Handle), []string{t})) == 0 {
			fresh = append(fresh, t)
		}
	}
	switch {
	case len(fresh) > 0:
		e.add(id, 1, model.CheckPass, "“"+name+"” has the keyword "+quote(fresh, 3), "")
	case len(topics) == 0:
		e.add(id, 0.6, model.CheckWarn, "“"+name+"” - ViewForge knows no topic keywords for this creator yet (audit the YouTube channel)", "")
	default:
		e.add(id, 0.5, model.CheckWarn, "“"+name+"” has no topic keyword (e.g. "+quote(topics, 3)+")", "")
	}
}

func photo(e *elem, id string, acc *Account) {
	switch {
	case acc.AvatarURL != "" || acc.HasPhoto:
		e.add(id, 1, model.CheckPass, "Profile photo set", "")
	case acc.Source == SourceOAuth || acc.Source == SourceDiscovery:
		e.add(id, 0, model.CheckFail, "No profile photo", "")
	default:
		e.info(id, "Unknown (not in this data source)")
	}
}

var reTTUsername = regexp.MustCompile(`^[a-z0-9_.]{2,24}$`)

func ttUsername(e *elem, handle string) {
	h := NormalizeHandle(handle)
	switch {
	case h == "":
		e.info("tt.profile.username", "No username known")
	case !reTTUsername.MatchString(h):
		e.add("tt.profile.username", 0, model.CheckFail, "“"+h+"” is not a valid TikTok username (2-24 of a-z 0-9 _ .)", "")
	case strings.HasSuffix(h, "."):
		e.add("tt.profile.username", 0.2, model.CheckFail, "Ends with a period", "")
	default:
		e.add("tt.profile.username", 1, model.CheckPass, "@"+h, "")
	}
}

// ---------------------------------------------------------------------------
// bio
// ---------------------------------------------------------------------------

// ScoreBio rates a bio (used for AI rewrites too).
func ScoreBio(acc *Account, ctx *Context, topics []string) model.ElementScore {
	e := newElem(ElBio)
	bio := strings.TrimSpace(acc.Bio)
	n := Runes(bio)
	limit := BioLimit(acc.Platform)
	lenID, valueID := "ig.bio.length", "ig.bio.value_cta"
	if acc.Platform == TikTok {
		lenID, valueID = "tt.bio.length", "tt.bio.value_cta"
	}
	switch {
	case n == 0:
		e.add(lenID, 0, model.CheckFail, "No bio", "")
	case n > limit:
		e.add(lenID, 0, model.CheckFail, fmt.Sprintf("%d characters - over the %d limit", n, limit), "")
	case acc.Platform == Instagram && n < 40:
		e.add(lenID, 0.5, model.CheckWarn, fmt.Sprintf("%d characters - room for the topic and a call to action", n), "")
	default:
		e.add(lenID, 1, model.CheckPass, fmt.Sprintf("%d / %d characters", n, limit), "")
	}
	if n == 0 {
		e.add(valueID, 0, model.CheckFail, "No bio", "")
		return e.result("")
	}
	kw := MatchTopics(plainText(bio), topics)
	cta, hasC := hasCTA(bio, bioCTA, bioCTASymbols)
	if !hasC && len(URLs(bio)) > 0 {
		cta, hasC = "a link", true
	}
	ratio := 0.0
	var parts []string
	switch {
	case len(kw) > 0:
		ratio += 0.5
		parts = append(parts, "keyword "+quote(kw, 2))
	case len(topics) == 0 && wordCount(plainText(bio)) >= 3:
		ratio += 0.25
		parts = append(parts, "topic keywords unknown")
	default:
		parts = append(parts, "no topic keyword")
	}
	if hasC {
		ratio += 0.5
		parts = append(parts, "call to action “"+cta+"”")
	} else {
		parts = append(parts, "no call to action")
	}
	e.auto(valueID, ratio, strings.Join(parts, ", "), "")
	return e.result("")
}

// ---------------------------------------------------------------------------
// links
// ---------------------------------------------------------------------------

// linkKind classifies the profile link for the "own channel or site" rules.
func linkKind(raw string, c *model.Creator) (kind, detail string) {
	u := socials.Unwrap(strings.TrimSpace(raw))
	if socials.IsShortener(u) || socials.IsWrapped(raw) {
		return "redirect", "a shortener / redirect link"
	}
	platform, handle := socials.Classify(u)
	switch platform {
	case model.PlatYouTube:
		if c == nil || handle == "" {
			return "own", "the YouTube channel"
		}
		yt := NormalizeHandle(c.Handle)
		if handle == yt || strings.EqualFold(handle, "channel/"+c.ChannelID) {
			return "own", "the creator's YouTube channel"
		}
		return "other_yt", "a YouTube link that is not this creator's channel"
	case model.PlatLinktree:
		return "hub", "a link hub"
	case model.PlatWebsite, model.PlatOther, "":
		if socials.IsAffiliate(u) {
			return "affiliate", "an affiliate / tracking link"
		}
		return "own", "a website"
	case model.PlatShop:
		return "own", "the creator's shop"
	}
	if socials.IsSocial(platform) {
		return "social", "another social app (" + socials.PlatformLabel(platform) + ")"
	}
	return "own", "a website"
}

func profileLinks(acc *Account) []string {
	var out []string
	if w := strings.TrimSpace(acc.Website); w != "" {
		out = append(out, w)
	}
	for _, u := range URLs(acc.Bio) {
		if len(out) == 0 || !strings.EqualFold(strings.TrimRight(out[0], "/"), strings.TrimRight(u, "/")) {
			out = append(out, u)
		}
	}
	return out
}

func scoreLinks(acc *Account, ctx *Context) model.ElementScore {
	e := newElem(ElLinks)
	links := profileLinks(acc)
	if acc.Platform == TikTok {
		switch {
		case strings.TrimSpace(acc.Website) != "":
			e.add("tt.links.eligible", 1, model.CheckPass, acc.Website, "")
		case acc.Followers > 0 && acc.Followers < TTLinkFollower && acc.AccountType != TypeBusiness:
			e.info("tt.links.eligible", fmt.Sprintf("Not available yet: %d followers (personal accounts need 1,000) - point to YouTube in the bio text", acc.Followers))
		case acc.Followers == 0 && acc.AccountType != TypeBusiness:
			e.info("tt.links.eligible", "No website link; the follower count is unknown (1,000 needed for personal accounts)")
		default:
			e.add("tt.links.eligible", 0, model.CheckFail, "No website link in the profile", "")
		}
		if w := strings.TrimSpace(acc.Website); w != "" {
			kind, d := linkKind(w, ctx.Creator)
			switch kind {
			case "own":
				e.add("tt.links.direct", 1, model.CheckPass, "Goes to "+d, "")
			case "hub":
				e.add("tt.links.direct", 0.5, model.CheckWarn, "Goes to "+d+" (one more tap to YouTube)", "")
			case "other_yt", "affiliate":
				e.add("tt.links.direct", 0.4, model.CheckWarn, "Goes to "+d, "")
			default:
				e.add("tt.links.direct", 0, model.CheckFail, "Goes to "+d, "")
			}
		}
		return e.result("no link data")
	}
	if len(links) == 0 {
		e.add("ig.links.count", 0, model.CheckFail, "No link in the profile", "")
		return e.result("")
	}
	e.add("ig.links.count", 1, model.CheckPass, trimRunes(links[0], 60)+" (ViewForge sees the first link only)", "")
	kind, d := linkKind(links[0], ctx.Creator)
	switch kind {
	case "own":
		e.add("ig.links.own_hub", 1, model.CheckPass, "Goes to "+d, "")
	case "hub":
		e.add("ig.links.own_hub", 0.5, model.CheckWarn, "Goes to "+d, "")
	default:
		e.add("ig.links.own_hub", 0.3, model.CheckFail, "Goes to "+d, "")
	}
	return e.result("")
}

// ---------------------------------------------------------------------------
// cross-platform consistency
// ---------------------------------------------------------------------------

// otherHandles returns the creator's handles on YouTube and the other app.
func otherHandles(acc *Account, ctx *Context) map[string]string {
	out := map[string]string{}
	if c := ctx.Creator; c != nil {
		if h := NormalizeHandle(c.Handle); h != "" {
			out[model.PlatYouTube] = h
		}
	}
	other := TikTok
	if acc.Platform == TikTok {
		other = Instagram
	}
	if o := ctx.Others[other]; o != nil && o.Handle != "" {
		out[other] = NormalizeHandle(o.Handle)
	} else if ctx.Creator != nil {
		if u := ctx.Creator.Socials[other]; u != "" {
			if _, h := socials.Classify(socials.CanonicalURL(other, u)); h != "" {
				out[other] = h
			}
		}
	}
	return out
}

func bare(h string) string {
	return strings.NewReplacer(".", "", "_", "", "-", "").Replace(strings.ToLower(h))
}

func scoreConsistency(acc *Account, ctx *Context) model.ElementScore {
	e := newElem(ElConsistency)
	mine := NormalizeHandle(acc.Handle)
	others := otherHandles(acc, ctx)
	if mine == "" || len(others) == 0 {
		e.info("cross.handle.same", "No other handle known")
	} else {
		sum := 0.0
		var diff []string
		for _, p := range []string{model.PlatYouTube, Instagram, TikTok} {
			h, ok := others[p]
			if !ok {
				continue
			}
			switch {
			case h == mine:
				sum++
			case bare(h) == bare(mine):
				sum += 0.6
				diff = append(diff, socials.PlatformLabel(p)+" @"+h)
			default:
				diff = append(diff, socials.PlatformLabel(p)+" @"+h)
			}
		}
		ratio := sum / float64(len(others))
		detail := "@" + mine + " everywhere"
		if len(diff) > 0 {
			detail = "@" + mine + " here, " + strings.Join(diff, ", ")
		}
		e.auto("cross.handle.same", ratio, detail, "")
	}

	c := ctx.Creator
	if c == nil {
		e.info("cross.links.mesh", "Not linked to a YouTube creator")
		return e.result("no other platform known")
	}
	var have, total float64
	var missing []string
	links := profileLinks(acc)
	// this app -> YouTube
	total++
	best := 0.0
	for _, l := range links {
		switch k, _ := linkKind(l, c); k {
		case "own":
			if p, _ := socials.Classify(socials.Unwrap(l)); p == model.PlatYouTube {
				best = 1
			} else if best < 0.5 {
				best = 0.5 // own site: may link on
			}
		case "hub":
			if best < 0.5 {
				best = 0.5
			}
		}
	}
	if best < 1 && strings.Contains(fold(acc.Bio), "youtube") {
		best = max(best, 0.5)
	}
	have += best
	if best < 1 {
		missing = append(missing, socials.PlatformLabel(acc.Platform)+" → YouTube")
	}
	// Instagram -> TikTok (TikTok does not support links that open other apps)
	if acc.Platform == Instagram {
		if _, ok := others[TikTok]; ok {
			total++
			hit := 0.0
			for _, l := range links {
				if p, _ := socials.Classify(socials.Unwrap(l)); p == model.PlatTikTok {
					hit = 1
				}
			}
			if hit == 0 && (strings.Contains(fold(acc.Bio), "tiktok") || hasHubLink(links, c)) {
				hit = 0.5
			}
			have += hit
			if hit < 1 {
				missing = append(missing, "Instagram → TikTok")
			}
		}
	}
	// YouTube -> this account (official socials of the creator)
	total++
	if u := c.Socials[acc.Platform]; u != "" {
		_, h := socials.Classify(socials.CanonicalURL(acc.Platform, u))
		if h == "" || h == NormalizeHandle(acc.Handle) {
			have++
		} else {
			missing = append(missing, "YouTube links to @"+h+", not this account")
		}
	} else {
		missing = append(missing, "YouTube → "+socials.PlatformLabel(acc.Platform)+" (not in the official socials)")
	}
	detail := "Linked both ways"
	if len(missing) > 0 {
		detail = "Missing: " + strings.Join(missing, "; ")
	}
	e.auto("cross.links.mesh", have/total, detail, "")
	return e.result("")
}

func hasHubLink(links []string, c *model.Creator) bool {
	for _, l := range links {
		if k, _ := linkKind(l, c); k == "hub" {
			return true
		}
	}
	return false
}
