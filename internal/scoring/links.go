package scoring

import (
	"fmt"
	"strings"

	"kleos/internal/model"
	"kleos/internal/socials"
)

func scoreLinks(v *model.Video, ctx *Context, p *prepared, a *analysis) model.ElementScore {
	e := newElem(model.ElLinks)
	short := v.IsShort
	var webLinks, socialLinks, emails []socials.Match
	for _, m := range a.links {
		switch {
		case m.IsEmail:
			emails = append(emails, m)
		default:
			webLinks = append(webLinks, m)
			if socials.IsSocial(m.Platform) || m.Platform == model.PlatLinktree {
				socialLinks = append(socialLinks, m)
			}
		}
	}
	canon := map[string]string{}
	canonSrc := ""
	if p != nil {
		canon, canonSrc = p.canon, p.canonSrc
	}
	matchCanon := func(m socials.Match, pl, cu string) bool {
		if pl == model.PlatEmail {
			return m.IsEmail && strings.EqualFold(m.Handle, strings.TrimPrefix(strings.ToLower(cu), "mailto:"))
		}
		return !m.IsEmail && socials.SameTarget(m.URL, cu)
	}
	present := map[string]bool{}
	for pl, cu := range canon {
		for _, m := range a.links {
			if matchCanon(m, pl, cu) {
				present[pl] = true
				break
			}
		}
	}

	// --- socials present
	switch {
	case short:
		e.info("links.socials_present", "Links in Shorts descriptions are not clickable; use channel profile links")
	case len(canon) > 0:
		// a platform linked to another account counts as covered here; the
		// wrong account is penalized by links.wrong_account
		linked := map[string]bool{}
		for _, m := range a.links {
			if m.IsEmail {
				linked[model.PlatEmail] = true
			} else if m.Handle != "" {
				linked[m.Platform] = true
			}
		}
		var missing []string
		var fixes []string
		for _, pl := range socials.Platforms() {
			cu, ok := canon[pl]
			if !ok || present[pl] || linked[pl] {
				continue
			}
			missing = append(missing, socials.PlatformLabel(pl))
			fixes = append(fixes, socials.PlatformLabel(pl)+" "+cu)
		}
		got := len(canon) - len(missing)
		ratio := float64(got) / float64(len(canon))
		d := fmt.Sprintf("%d of %d official socials linked", got, len(canon))
		if canonSrc == "about" {
			d += " (official = channel About links)"
		}
		fix := ""
		if len(missing) > 0 {
			d += "; missing: " + strings.Join(missing, ", ")
			fix = "Add the socials block (Fix links): " + strings.Join(fixes, ", ")
		}
		e.auto("links.socials_present", ratio, d, fix)
	default:
		plats := map[string]bool{}
		for _, m := range socialLinks {
			if m.Platform != model.PlatYouTube {
				plats[m.Platform] = true
			}
		}
		switch len(plats) {
		case 0:
			e.add("links.socials_present", 0.2, model.CheckFail, "No social links in the description", "Add a socials block with your main accounts (Instagram, TikTok ...).")
		case 1:
			e.add("links.socials_present", 0.6, model.CheckWarn, "Only 1 social platform linked", "Link your other main platforms too.")
		default:
			e.add("links.socials_present", 1, model.CheckPass, fmt.Sprintf("%d social platforms linked", len(plats)), "")
		}
	}

	// --- wrong / outdated accounts
	if len(canon) == 0 {
		e.info("links.wrong_account", "No official socials configured for the creator")
	} else {
		var wrong []string
		var fixes []string
		checked := 0
		for _, m := range a.links {
			pl := m.Platform
			cu, ok := canon[pl]
			if !ok {
				continue
			}
			if matchCanon(m, pl, cu) {
				checked++
				continue
			}
			if present[pl] {
				continue // a guest credit next to the official link
			}
			if pl == model.PlatYouTube || !(socials.IsSocial(pl) || pl == model.PlatEmail) {
				continue
			}
			if !m.IsEmail && m.Handle == "" {
				continue
			}
			checked++
			wrong = append(wrong, fmt.Sprintf("%s links to %s", socials.PlatformLabel(pl), m.Raw))
			fixes = append(fixes, fmt.Sprintf("replace %s with %s", m.Raw, cu))
		}
		switch {
		case len(wrong) > 0:
			e.add("links.wrong_account", 0, model.CheckFail, strings.Join(wrong, "; ")+" (not the official account)", "Use the official accounts: "+strings.Join(fixes, "; ")+".")
		case checked == 0:
			e.info("links.wrong_account", "No social links to verify")
		default:
			e.add("links.wrong_account", 1, model.CheckPass, fmt.Sprintf("%d social link(s) point to the official accounts", checked), "")
		}
	}

	// --- broken links
	if len(webLinks) == 0 {
		e.info("links.broken", "No links")
	} else {
		checked, unverifiable := 0, 0
		var broken []string
		for _, m := range webLinks {
			h, ok := p.health(m.Raw)
			if !ok {
				h, ok = p.health(m.URL)
			}
			if !ok {
				continue
			}
			switch socials.HealthState(h, m.URL) {
			case socials.HealthOK:
				checked++
			case socials.HealthUnverifiable:
				checked++
				unverifiable++
			case socials.HealthBroken:
				checked++
				st := "network error"
				if h.Status > 0 {
					st = fmt.Sprintf("HTTP %d", h.Status)
				}
				broken = append(broken, fmt.Sprintf("%s (%s)", m.Raw, st))
			}
		}
		uv := ""
		if unverifiable > 0 {
			uv = fmt.Sprintf(", %d unverifiable (bot-protected)", unverifiable)
		}
		switch {
		case checked == 0:
			e.info("links.broken", "Links not checked yet")
		case len(broken) > 0:
			ratio := 0.5 * (1 - float64(len(broken))/float64(checked))
			e.add("links.broken", ratio, model.CheckFail, fmt.Sprintf("%d broken: %s%s", len(broken), strings.Join(broken, ", "), uv), "Remove or update the broken links (Fix links removes them).")
		default:
			e.add("links.broken", 1, model.CheckPass, fmt.Sprintf("%d links OK%s", checked-unverifiable, uv), "")
		}
	}

	// --- link above the fold
	switch {
	case len(webLinks) == 0:
		e.info("links.above_fold", "No links")
	case short:
		e.info("links.above_fold", "Not judged for Shorts")
	default:
		first := webLinks[0]
		parts := strings.Split(v.Description[:first.Start], "\n")
		line := 0
		for _, ln := range parts[:len(parts)-1] {
			if strings.TrimSpace(ln) != "" {
				line++
			}
		}
		if line <= 2 {
			e.add("links.above_fold", 1, model.CheckPass, fmt.Sprintf("First link on line %d", line+1), "")
		} else {
			e.add("links.above_fold", 0.5, model.CheckWarn, fmt.Sprintf("First link on line %d (hidden behind 'more')", line+1), "Put the most important link (product, socials or Linktree) in line 2 or 3.")
		}
	}

	// --- consistency with the channel's socials block
	if short || p == nil {
		e.info("links.consistency", "Not judged")
	} else {
		self := p.self(v.ID)
		others := p.linkVideos
		if self != nil && len(self.platforms) > 0 {
			others--
		}
		if others < 3 {
			e.info("links.consistency", "Need 3+ other videos with social links")
		} else {
			mine := map[string]bool{}
			for _, m := range socialLinks {
				mine[m.Platform] = true
			}
			var missing []string
			for _, pl := range socials.Platforms() {
				f := p.platFreq[pl]
				if self != nil && self.platforms[pl] {
					f--
				}
				if f > 0 && float64(f) >= 0.6*float64(others) && !mine[pl] {
					missing = append(missing, socials.PlatformLabel(pl))
				}
			}
			if len(missing) > 0 {
				e.add("links.consistency", 0.5, model.CheckWarn, "Missing platforms your other videos link: "+strings.Join(missing, ", "), "Use the same socials block as your other videos.")
			} else {
				e.add("links.consistency", 1, model.CheckPass, "Same socials as the channel's other videos", "")
			}
		}
	}

	// --- shorteners
	if len(webLinks) == 0 {
		e.info("links.shorteners", "No links")
	} else {
		var sh []string
		for _, m := range webLinks {
			if socials.IsShortener(m.URL) {
				sh = append(sh, m.Raw)
			}
		}
		if len(sh) > 0 {
			e.add("links.shorteners", 0.5, model.CheckWarn, fmt.Sprintf("%d shortened link(s): %s", len(sh), quoteList(sh, 3)), "Use the full destination URL so viewers see where they go.")
		} else {
			e.add("links.shorteners", 1, model.CheckPass, "No hidden destinations", "")
		}
	}

	// --- link-in-bio only
	hasTree, direct := false, 0
	for _, m := range socialLinks {
		if m.Platform == model.PlatLinktree {
			hasTree = true
		} else if m.Platform != model.PlatYouTube {
			direct++
		}
	}
	switch {
	case short || len(socialLinks) == 0:
		e.info("links.linktree", "Not applicable")
	case hasTree && direct == 0:
		e.add("links.linktree", 0.5, model.CheckWarn, "Only a link-in-bio page, no direct social links", "Add direct links to your top 2-3 platforms next to the Linktree.")
	default:
		e.add("links.linktree", 1, model.CheckPass, "Direct social links", "")
	}

	// --- accounts written as plain text ("Instagram: name") are not clickable
	if plain := socials.FindPlainHandles(v.Description); len(plain) > 0 {
		ex := plain[0]
		label := socials.PlatformLabel(ex.Platform)
		link := socials.CanonicalURL(ex.Platform, ex.Handle)
		ratio := 0.0
		if len(plain) == 1 {
			ratio = 0.3
		}
		e.add("links.plain_handles", ratio, model.CheckFail,
			fmt.Sprintf("%d account(s) written as plain text, e.g. '%s: %s' - not clickable, YouTube shows no %s button", len(plain), ex.Label, ex.Handle, label),
			fmt.Sprintf("Write the full link, e.g. %s: %s - YouTube then shows the clickable %s button. 'Fix all descriptions' does it for every video.", label, link, label))
	} else if !short {
		e.add("links.plain_handles", 1, model.CheckPass, "Social accounts are written as full links", "")
	}

	// --- business e-mail
	channelEmail := false
	if ctx.Creator != nil && len(ctx.Creator.Emails) > 0 {
		channelEmail = true
	}
	if _, ok := canon[model.PlatEmail]; ok {
		channelEmail = true
	}
	switch {
	case short:
		e.info("links.email", "Not judged for Shorts")
	case len(emails) > 0:
		e.add("links.email", 1, model.CheckPass, "Contact e-mail: "+emails[0].Handle, "")
	case channelEmail:
		e.add("links.email", 0.6, model.CheckWarn, "E-mail only on the channel page", "Add the business e-mail to the description template too.")
	default:
		e.add("links.email", 0.35, model.CheckWarn, "No business e-mail", "Add a business e-mail, e.g. 'Για συνεργασίες: name@domain.gr'.")
	}

	reason := "no links to rate"
	if short {
		reason = "links in Shorts descriptions are not clickable"
	}
	return e.result(reason)
}
