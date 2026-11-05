package api

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/brands"
	"kleos/internal/jobs"
	"kleos/internal/model"
)

// Find sponsors: the brands that really work with Greek YouTube channels, from
// the public evidence in video descriptions. The agency also keeps its contact
// work here. TikTok and Instagram can come later on the same list.

// GET /api/brands
func (s *Server) listBrands(w http.ResponseWriter, r *http.Request) {
	s.brandSeedOnce.Do(func() {
		if err := brands.SeedResearch(r.Context(), s.Store); err != nil {
			log.Printf("sponsor research list: %v", err)
		}
	})
	list, err := s.Store.ListBrands(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	s.addBrandMatches(r.Context(), list)
	ok(w, list)
}

// addBrandMatches scores each brand for each connected channel. Each score uses
// the numbers of one channel: nothing is combined over channels.
func (s *Server) addBrandMatches(ctx context.Context, list []model.Brand) {
	accs, err := s.Store.ListYouTubeAccounts(ctx)
	if err != nil {
		return
	}
	type channel struct {
		id    int64
		title string
		facts model.SponsorFacts
	}
	var channels []channel
	for _, a := range accs {
		c, err := s.Store.GetCreatorByChannel(ctx, a.ChannelID)
		if err != nil {
			continue
		}
		f, err := s.sponsorFacts(ctx, c, false)
		if err != nil {
			continue
		}
		channels = append(channels, channel{c.ID, c.Title, f})
	}
	for i := range list {
		for _, c := range channels {
			m := brands.MatchBrand(list[i], c.facts)
			m.CreatorID, m.Title = c.id, c.title
			list[i].Matches = append(list[i].Matches, m)
		}
		sort.SliceStable(list[i].Matches, func(a, b int) bool { return list[i].Matches[a].Score > list[i].Matches[b].Score })
	}
}

// POST /api/brands/scan {maxChannels, niche, again}
func (s *Server) scanBrands(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MaxChannels int    `json:"maxChannels"`
		Niche       string `json:"niche"`
		Again       bool   `json:"again"`
	}
	_ = decode(r, &in)
	if in.MaxChannels <= 0 || in.MaxChannels > 500 {
		in.MaxChannels = brands.DefaultChannels
	}
	user := userName(r)
	var ask brands.AskFunc
	if targets := s.brandTargets(r.Context()); len(targets) > 0 {
		ask = func(ctx context.Context, system, prompt string) (string, error) {
			var last error
			for _, target := range targets {
				resp, err := s.AI.Complete(ctx, ai.Request{Provider: target.Provider, Model: target.Model, System: system, Prompt: prompt, JSON: true, MaxTokens: 8000, Task: model.TaskBrands, User: user})
				if err == nil {
					return resp.Text, nil
				}
				last = err
				if ctx.Err() != nil {
					break
				}
			}
			return "", last
		}
	}
	scan := brands.Scanner{Store: s.Store, YT: s.Audit.YouTube(), Ask: ask}
	job := s.Jobs.Start("sponsors", "Find sponsors", model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		if in.Again {
			_ = s.Store.ClearBrandScans(ctx)
		}
		res, err := scan.Run(ctx, in.MaxChannels, in.Niche, ctl.Progress)
		if err != nil {
			return nil, err
		}
		s.Hub.Publish(jobs.Event{Type: "brands", Data: map[string]any{}})
		summary := fmt.Sprintf("Read %d Greek channels and %d brand searches: %d brands with evidence", res.GreekChannels, res.BrandSearches, res.Brands)
		if res.AIFailed > 0 {
			summary += fmt.Sprintf(". The AI did not read %d groups, so the rule read them", res.AIFailed)
		}
		s.activityAs(user, "sponsor.scan", summary, 0, "")
		ctl.Progress(1, summary)
		return res, nil
	})
	ok(w, job)
}

// brandTargets returns the AI for a sponsor search. The text is public, so if the
// agency did not choose an AI for this task, the other ready AIs can take over
// when the first one is at its limit.
func (s *Server) brandTargets(ctx context.Context) []model.AITarget {
	targets := s.defaultTargets(ctx, model.TaskBrands)
	if len(targets) == 0 {
		return nil
	}
	if t, chosen := s.Settings.Get().Routing[model.TaskBrands]; chosen && t.Provider != "" {
		return targets
	}
	for _, p := range s.readyTextProviders(ctx) {
		if p.ID != targets[0].Provider {
			targets = append(targets, model.AITarget{Provider: p.ID, Model: p.DefaultModel})
		}
	}
	return targets
}

// POST /api/brands {name, website, category, greek}: a brand that the agency knows.
func (s *Server) addBrand(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Website  string `json:"website"`
		Category string `json:"category"`
		Greek    bool   `json:"greek"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "write the name of the brand")
		return
	}
	in.Website = strings.TrimSpace(in.Website)
	known, err := s.Store.ListBrands(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	// A brand that is already on the list stays one brand.
	key, _ := brands.NewIndex(known).Resolve(in.Name, in.Website)
	b := &model.Brand{Key: key, Name: in.Name, Website: in.Website, Category: in.Category, Greek: in.Greek || brands.IsGreekSite(in.Website), Manual: true}
	if b.Key == "" {
		writeErr(w, http.StatusBadRequest, "this name has no letters")
		return
	}
	if err := s.Store.UpsertBrand(r.Context(), b); err != nil {
		fail(w, err)
		return
	}
	ok(w, b)
}

// PATCH /api/brands/{id} {status, notes, emails, website, name, category, greek}
func (s *Server) patchBrand(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Status   *string   `json:"status"`
		Notes    *string   `json:"notes"`
		Emails   *[]string `json:"emails"`
		Website  *string   `json:"website"`
		Name     *string   `json:"name"`
		Category *string   `json:"category"`
		Greek    *bool     `json:"greek"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	b, err := s.Store.GetBrand(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Status != nil {
		switch *in.Status {
		case model.BrandNew, model.BrandContacted, model.BrandTalking, model.BrandDeal, model.BrandNo:
			b.Status = *in.Status
		default:
			writeErr(w, http.StatusBadRequest, "unknown status")
			return
		}
	}
	if in.Notes != nil {
		b.Notes = *in.Notes
	}
	if in.Emails != nil {
		b.Emails = *in.Emails
	}
	if in.Website != nil {
		b.Website = strings.TrimSpace(*in.Website)
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		b.Name = strings.TrimSpace(*in.Name)
	}
	if in.Category != nil {
		b.Category = *in.Category
	}
	if in.Greek != nil {
		b.Greek = *in.Greek
	}
	if err := s.Store.UpdateBrand(r.Context(), b); err != nil {
		fail(w, err)
		return
	}
	ok(w, b)
}

// DELETE /api/brands/{id}
func (s *Server) deleteBrand(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.DeleteBrand(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	// Business addresses first: the page of a brand can also hold other addresses.
	emailOrder = []string{"marketing", "partner", "sponsor", "pr@", "press", "media", "business", "collab", "sales", "info", "contact", "hello", "support"}
)

// machineEmailRe finds an address of an error tracker: a long hex name, not a person.
var machineEmailRe = regexp.MustCompile(`^[0-9a-f]{16,}@`)

// cfEmailRe finds an address that Cloudflare hides on a public page.
var cfEmailRe = regexp.MustCompile(`data-cfemail="([0-9a-fA-F]+)"|/cdn-cgi/l/email-protection#([0-9a-fA-F]+)`)

// decodeCFEmail reads such an address: the first byte is the key of an XOR.
func decodeCFEmail(s string) string {
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) < 2 {
		return ""
	}
	out := make([]byte, len(raw)-1)
	for i, b := range raw[1:] {
		out[i] = b ^ raw[0]
	}
	return string(out)
}

// brandUserAgent is a browser: many websites refuse any other client.
const brandUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// brandEmails picks the public business addresses from a page.
func brandEmails(html, host string) []string {
	seen := map[string]bool{}
	var out []string
	found := emailRe.FindAllString(html, 200)
	for _, m := range cfEmailRe.FindAllStringSubmatch(html, 50) {
		// The address can end with "?subject=...".
		if e := emailRe.FindString(decodeCFEmail(m[1] + m[2])); e != "" {
			found = append(found, e)
		}
	}
	for _, e := range found {
		e = strings.ToLower(strings.TrimRight(e, "."))
		if seen[e] || strings.HasSuffix(e, ".png") || strings.HasSuffix(e, ".jpg") || strings.HasSuffix(e, ".svg") || strings.HasSuffix(e, ".webp") ||
			strings.Contains(e, "sentry") || strings.Contains(e, "example.") || strings.Contains(e, "wixpress") || strings.Contains(e, "@debug.") || machineEmailRe.MatchString(e) {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	rank := func(e string) int {
		score := len(emailOrder) + 1
		for i, w := range emailOrder {
			if strings.Contains(e, w) {
				score = i
				break
			}
		}
		if host != "" && !strings.HasSuffix(e, host) {
			score += 50 // an address of another company
		}
		return score
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// guessBrandWebsite tries the usual addresses. A page counts only if it has the
// name of the brand, so that a stranger's website is not taken for it.
func (s *Server) guessBrandWebsite(ctx context.Context, b *model.Brand) string {
	if b.Key == "" {
		return ""
	}
	name := brands.Fold(b.Name)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, site := range []string{"www." + b.Key + ".gr", "www." + b.Key + ".com", b.Key + ".gr", b.Key + ".com"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+site, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", brandUserAgent)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		resp.Body.Close()
		page := brands.Fold(string(data))
		if resp.StatusCode < 400 && (strings.Contains(page, name) || strings.Contains(page, b.Key)) {
			return site
		}
	}
	return ""
}

// contactPaths are the usual places of an address on a website.
var contactPaths = []string{"", "/contact", "/contact-us", "/contact-us/", "/epikoinonia", "/epikoinonia/", "/el/epikoinonia", "/el/contact", "/en/contact", "/en/contact-us", "/pages/contact", "/about", "/about-us"}

// readBrandPages reads the public pages of one address. It returns the text, how
// many pages it read, and if the website answered at all.
func readBrandPages(ctx context.Context, root string) (string, int, bool) {
	var page strings.Builder
	read := 0
	answered := false
	for _, path := range contactPaths {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+path, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", brandUserAgent)
		req.Header.Set("Accept-Language", "el,en")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		answered = true
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode < 400 {
			page.Write(data)
			read++
		}
	}
	return page.String(), read, answered
}

// POST /api/brands/{id}/contact: reads the public contact pages of the brand.
func (s *Server) findBrandContact(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	b, err := s.Store.GetBrand(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(b.Website) == "" {
		guess := s.guessBrandWebsite(r.Context(), b)
		if guess == "" {
			writeErr(w, http.StatusBadRequest, "ViewForge did not find a website for this brand - write it yourself")
			return
		}
		b.Website = guess
	}
	base := strings.TrimSpace(b.Website)
	if !strings.Contains(base, "://") {
		base = "https://" + base
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		writeErr(w, http.StatusBadRequest, "this website is not correct")
		return
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	// Some websites answer only with www, and some only without it.
	page, read, answered := readBrandPages(ctx, u.Scheme+"://"+u.Host)
	if read == 0 {
		other := "www." + host
		if strings.HasPrefix(strings.ToLower(u.Host), "www.") {
			other = host
		}
		var a2 bool
		page, read, a2 = readBrandPages(ctx, u.Scheme+"://"+other)
		answered = answered || a2
	}
	if read == 0 {
		if answered {
			writeErr(w, http.StatusBadGateway, "this website refuses automatic reads - open it yourself")
			return
		}
		writeErr(w, http.StatusBadGateway, "this website does not answer")
		return
	}
	b.Website = strings.TrimPrefix(strings.TrimSpace(b.Website), "www.")
	found := brandEmails(page, host)
	seen := map[string]bool{}
	for _, e := range b.Emails {
		seen[e] = true
	}
	for _, e := range found {
		if !seen[e] {
			b.Emails = append(b.Emails, e)
		}
	}
	if err := s.Store.UpdateBrand(r.Context(), b); err != nil {
		fail(w, err)
		return
	}
	ok(w, b)
}

// outreachSponsorNote lets an outreach e-mail say what the agency really offers:
// it finds sponsors, and it has the exact numbers once a channel is connected.
// The brands are real, from public evidence, and the AI may promise nothing.
func (s *Server) outreachSponsorNote(ctx context.Context, c *model.Creator) string {
	if c == nil {
		return ""
	}
	p, err := s.buildSponsorPreview(ctx, c)
	if err != nil {
		return ""
	}
	// The names were chosen with proof and without regulated brands, for this channel.
	var names []string
	for _, line := range strings.Split(p.MessageEn, "\n") {
		if rest, found := strings.CutPrefix(line, "• "); found {
			if name, _, cut := strings.Cut(rest, " ("); cut {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Mention this one offer of the agency in one or two sentences: the agency also looks for sponsors for its partners, because a connected channel gives exact numbers that a brand can trust. " +
		"Brands that fit this channel and work with Greek creators, from public proof: " + strings.Join(names, ", ") + ". " +
		"You may name some of them as examples of brands that work with creators. Never say that they will pay this creator, and promise no deal and no amount of money."
}
