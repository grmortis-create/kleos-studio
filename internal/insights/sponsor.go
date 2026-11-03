package insights

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

// Sponsor facts: the numbers of ONE channel that a sponsor asks for, with the
// latest views first, and the audience at each moment of a video, which says
// where a sponsorship reaches the most viewers. Numbers of different channels
// are never combined.

const (
	sponsorLatestLong   = 10 // the latest long videos in the averages
	sponsorLatestShorts = 5
	sponsorMinAgeDays   = 3 // newer videos are still growing
	// SponsorAdShareWarn: from this share of views from ads, the numbers need a warning.
	SponsorAdShareWarn = 0.3
)

// sponsorSlotShares are the moments of a video that a sponsorship can use.
var sponsorSlotShares = []float64{0.05, 0.10, 0.25, 0.50, 0.75, 0.90}

// sponsorSlotSeconds are the fixed moments in the first minutes of a video.
var sponsorSlotSeconds = []int{60, 120}

// sponsorSlotMinLength: a fixed moment counts only in a video at least this
// many times longer, because in a short video it is one of the other slots.
const sponsorSlotMinLength = 4

// SponsorInput is what the facts come from.
type SponsorInput struct {
	Creator   *model.Creator
	Videos    []model.Video
	Rows      []model.VideoDay // per video
	Channel   []model.VideoDay // the whole channel per day
	LastDay   string
	AgeGender []youtube.AgeGenderRow
	Countries []youtube.CountryRow
	Traffic   []youtube.NamedViews
	Devices   []youtube.NamedViews
	Content   []youtube.NamedViews
	Curves    [][]youtube.RetentionPoint // retention of the latest long videos
	CurveSecs []int                      // their lengths
	Now       time.Time
}

func shares(rows []youtube.NamedViews) []model.NamedShare {
	var total int64
	for _, r := range rows {
		total += r.Views
	}
	if total <= 0 {
		return nil
	}
	out := make([]model.NamedShare, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.NamedShare{Name: r.Name, Share: float64(r.Views) / float64(total)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Share > out[j].Share })
	return out
}

// BuildSponsorFacts makes the facts of one channel.
func BuildSponsorFacts(in SponsorInput) model.SponsorFacts {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	c := in.Creator
	f := model.SponsorFacts{Channel: c.Title, Handle: c.Handle, Category: c.Category, Country: c.Country, Language: c.Language,
		Subscribers: c.Subscribers, TotalViews: c.TotalViews, VideoCount: c.VideoCount, LastDay: in.LastDay}

	// The latest videos, the newest first.
	sorted := append([]model.Video(nil), in.Videos...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].PublishedAt.After(sorted[j].PublishedAt) })
	var uploads int
	for _, v := range sorted {
		if v.PublishedAt.IsZero() || v.IsLive || (v.Privacy != "" && v.Privacy != "public") {
			continue
		}
		age := int(now.Sub(v.PublishedAt).Hours() / 24)
		if age <= 90 {
			uploads++
		}
		if age < sponsorMinAgeDays {
			continue
		}
		row := model.SponsorVideo{ID: v.ID, Title: v.Title, Views: v.Views, AgeDays: age, Thumb: v.ThumbnailURL}
		if v.IsShort {
			if len(f.LatestShorts) < sponsorLatestShorts {
				f.LatestShorts = append(f.LatestShorts, row)
			}
		} else if len(f.LatestVideos) < sponsorLatestLong {
			f.LatestVideos = append(f.LatestVideos, row)
		}
	}
	f.UploadsPerMonth = float64(uploads) / 3
	f.AvgViews, f.MedianViews, f.MinViews, f.MaxViews = viewStats(f.LatestVideos)
	f.AvgShortViews, _, _, _ = viewStats(f.LatestShorts)
	// The trend: the 5 newest against the 5 before them.
	if n := len(f.LatestVideos); n >= 6 {
		half := n / 2
		a, _, _, _ := viewStats(f.LatestVideos[:half])
		b, _, _, _ := viewStats(f.LatestVideos[half:])
		if b > 0 {
			f.ViewsTrend = float64(a)/float64(b) - 1
		}
	}

	// The whole channel, with impressions and CTR from the videos.
	if end, err := time.Parse(dayLayout, in.LastDay); err == nil {
		period := func(days int) Summary {
			from := end.AddDate(0, 0, -(days - 1)).Format(dayLayout)
			return MergeChannel(Summarize(in.Channel, from, in.LastDay, days), Summarize(in.Rows, from, in.LastDay, days), len(in.Channel) > 0)
		}
		s28, s90 := period(28), period(90)
		f.Views28, f.Views90, f.WatchHours90 = s28.Views, s90.Views, s90.WatchHours
		f.AvgViewSec, f.AvgViewPct = s90.AvgViewDuration, s90.AvgViewPercentage
		if s90.HasReach && s90.Impressions > 0 {
			f.CTR, f.Impressions90 = s90.CTR, s90.Impressions
		}
		// YouTube counts removed likes as negative days, so a total can be below zero.
		if n := s90.Likes + s90.Comments + s90.Shares; s90.Views > 0 && n > 0 {
			f.Engagement = float64(n) / float64(s90.Views)
		}
		f.SubsGained90 = s90.SubscribersGained - s90.SubscribersLost
	}

	// The audience.
	ages, genders := map[string]float64{}, map[string]float64{}
	for _, r := range in.AgeGender {
		ages[r.Age] += r.Percent / 100
		genders[r.Gender] += r.Percent / 100
	}
	for k, v := range ages {
		f.Ages = append(f.Ages, model.NamedShare{Name: strings.TrimPrefix(k, "age"), Share: v})
	}
	sort.Slice(f.Ages, func(i, j int) bool { return f.Ages[i].Name < f.Ages[j].Name })
	for k, v := range genders {
		f.Genders = append(f.Genders, model.NamedShare{Name: k, Share: v})
	}
	sort.Slice(f.Genders, func(i, j int) bool { return f.Genders[i].Share > f.Genders[j].Share })
	country := make([]youtube.NamedViews, 0, len(in.Countries))
	for _, r := range in.Countries {
		country = append(country, youtube.NamedViews{Name: r.Country, Views: r.Views})
	}
	f.Countries = trimShares(shares(country), 6)
	f.Traffic = trimShares(shares(in.Traffic), 6)
	f.Devices = shares(in.Devices)
	f.Content = shares(in.Content)
	for _, t := range f.Traffic {
		if t.Name == "ADVERTISING" {
			f.AdShare = t.Share
		}
	}

	// The audience at each moment, over the latest long videos.
	f.Slots = sponsorSlots(in.Curves, in.CurveSecs, f.AvgViews)
	return f
}

func trimShares(list []model.NamedShare, n int) []model.NamedShare {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func viewStats(list []model.SponsorVideo) (avg, median, low, high int64) {
	if len(list) == 0 {
		return 0, 0, 0, 0
	}
	views := make([]int64, 0, len(list))
	var sum int64
	for _, v := range list {
		views = append(views, v.Views)
		sum += v.Views
	}
	sort.Slice(views, func(i, j int) bool { return views[i] < views[j] })
	n := len(views)
	median = views[n/2]
	if n%2 == 0 {
		median = (views[n/2-1] + views[n/2]) / 2
	}
	return sum / int64(n), median, views[0], views[n-1]
}

// sponsorSlots averages the retention curves at the moments of a sponsorship.
func sponsorSlots(curves [][]youtube.RetentionPoint, secs []int, avgViews int64) []model.SponsorSlot {
	if len(curves) == 0 {
		return nil
	}
	meanSec := 0.0
	for _, s := range secs {
		meanSec += float64(s)
	}
	if len(secs) > 0 {
		meanSec /= float64(len(secs))
	}
	var out []model.SponsorSlot
	// The first minutes: a share of a long video is far from the start.
	for i, sec := range sponsorSlotSeconds {
		sum, shareSum, n := 0.0, 0.0, 0
		for k, curve := range curves {
			if k >= len(secs) || secs[k] < sec*sponsorSlotMinLength {
				continue
			}
			share := float64(sec) / float64(secs[k])
			if w, ok := audienceAt(curve, share); ok {
				sum += w
				shareSum += share
				n++
			}
		}
		if n == 0 {
			continue
		}
		audience := math.Min(sum/float64(n), 1)
		out = append(out, model.SponsorSlot{ID: fmt.Sprintf("M%d", i+1), Share: shareSum / float64(n), AtSec: sec, Audience: audience, Viewers: int64(float64(avgViews) * audience)})
	}
	for i, share := range sponsorSlotShares {
		sum, n := 0.0, 0
		for _, curve := range curves {
			if w, ok := audienceAt(curve, share); ok {
				sum += w
				n++
			}
		}
		if n == 0 {
			continue
		}
		audience := math.Min(sum/float64(n), 1)
		out = append(out, model.SponsorSlot{ID: fmt.Sprintf("S%d", i+1), Share: share, AtSec: int(meanSec*share + 0.5), Audience: audience, Viewers: int64(float64(avgViews) * audience)})
	}
	return out
}

func audienceAt(curve []youtube.RetentionPoint, share float64) (float64, bool) {
	best, gap, found := 0.0, math.MaxFloat64, false
	for _, p := range curve {
		if d := math.Abs(p.At - share); d < gap {
			best, gap, found = p.Watching, d, true
		}
	}
	return best, found && gap <= 0.05
}

// SponsorBrief is what the agency knows about the sponsor.
type SponsorBrief struct {
	Brand, Product, Website, Goal string
	Lang                          string // el | en
	CPM                           float64
	Agency, AgencyEmail           string
}

// SponsorPrompt builds the AI prompt (system, user) of a sponsor pitch.
func SponsorPrompt(f model.SponsorFacts, b SponsorBrief) (string, string) {
	language := "Greek (Ελληνικά), natural, professional and with correct accents"
	if b.Lang == "en" {
		language = "English"
	}
	price := `Do not write a price. Write the placeholder [PRICE] where a price belongs.`
	if b.CPM > 0 {
		price = fmt.Sprintf("The price for one integrated sponsorship in one long video is %s EUR (%.2f EUR for 1,000 views, on the average views of the latest videos). Use exactly this number and say how it is calculated. Write no other price.",
			formatMoney(float64(f.AvgViews)*b.CPM/1000), b.CPM)
	}
	sys := "You write sponsorship pitches for an agency that represents YouTube creators. " +
		"You get the real numbers of ONE channel and a brief about ONE brand. Write a pitch that a marketing manager can decide on.\n" +
		"Rules:\n" +
		"- Use only the numbers below, exactly as given. Never invent a number, a past sponsor, a result or a guarantee. Say what the brand can expect from the average views, not from the best video.\n" +
		"- Lead with the latest views, because sponsors pay for the views of the next video.\n" +
		"- Say only what the numbers support about the fit with the brand. If the fit is weak, say so in \"caveats\".\n" +
		"- Choose the placements from the slots below, by their id. A slot in the first seconds loses the viewers who decide to leave, and a late slot reaches few viewers: explain the choice with the audience numbers. Recommend one main placement and at most one other.\n" +
		"- Write the \"script\" of a placement as a short read in the creator's own voice, 30 to 60 seconds, with [LINK] and [CODE] as placeholders.\n" +
		"- Paid promotions must be declared: mention in \"caveats\" that the video uses YouTube's paid promotion label.\n" +
		"- " + price + "\n" +
		"Write every text in " + language + ".\n" +
		`Return only JSON: {"subject":"the e-mail subject","email":"the whole e-mail, with line breaks, signed with the agency's name","whyFit":["2 to 4 short reasons from the numbers"],` +
		`"placements":[{"slot":"S2","name":"short name of the placement","why":"why this moment, with the numbers","script":"the read"}],` +
		`"talkingPoints":["3 to 5 points that the creator should say"],"caveats":["what the brand or the agency must know"]}`

	var w strings.Builder
	fmt.Fprintf(&w, "BRAND\nName: %s\nWhat they sell: %s\n", b.Brand, b.Product)
	if b.Website != "" {
		fmt.Fprintf(&w, "Website: %s\n", b.Website)
	}
	if b.Goal != "" {
		fmt.Fprintf(&w, "Goal of the agency for this brand: %s\n", b.Goal)
	}
	fmt.Fprintf(&w, "\nAGENCY\n%s", b.Agency)
	if b.AgencyEmail != "" {
		fmt.Fprintf(&w, " · %s", b.AgencyEmail)
	}
	fmt.Fprintf(&w, "\n\nCHANNEL\nName: %s (%s)\nCategory: %s\nCountry: %s\nSubscribers: %d\nTotal views: %d\nVideos: %d\nUploads per month: %.1f\nData until: %s\n",
		f.Channel, f.Handle, f.Category, f.Country, f.Subscribers, f.TotalViews, f.VideoCount, f.UploadsPerMonth, f.LastDay)
	fmt.Fprintf(&w, "\nLATEST LONG VIDEOS (public views, newest first)\n")
	for _, v := range f.LatestVideos {
		fmt.Fprintf(&w, "- %d views, %d days old: %s\n", v.Views, v.AgeDays, v.Title)
	}
	fmt.Fprintf(&w, "Average: %d. Median: %d. Lowest: %d. Highest: %d.", f.AvgViews, f.MedianViews, f.MinViews, f.MaxViews)
	if f.ViewsTrend != 0 {
		fmt.Fprintf(&w, " The newer half against the older half: %+.0f%%.", f.ViewsTrend*100)
	}
	w.WriteString("\n")
	if len(f.LatestShorts) > 0 {
		fmt.Fprintf(&w, "Latest Shorts: average %d views.\n", f.AvgShortViews)
	}
	fmt.Fprintf(&w, "\nLAST 90 DAYS (the whole channel)\nViews in 28 days: %d. Views in 90 days: %d. Watch hours: %.0f. Average view: %.0f seconds (%.0f%% of a video). Likes, comments and shares per view: %.1f%%. Net subscribers: %d.\n",
		f.Views28, f.Views90, f.WatchHours90, f.AvgViewSec, f.AvgViewPct, f.Engagement*100, f.SubsGained90)
	if f.Impressions90 > 0 {
		fmt.Fprintf(&w, "Thumbnail CTR: %.1f%% on %d impressions.\n", f.CTR*100, f.Impressions90)
	}
	if f.AdShare >= SponsorAdShareWarn {
		fmt.Fprintf(&w, "IMPORTANT: %.0f%% of the views of the last 90 days came from paid ads. These are not organic views. Do not present the 90-day numbers as organic reach: say this clearly in \"caveats\", and base the promise on the views of the latest videos.\n", f.AdShare*100)
	}
	writeShares(&w, "Age", f.Ages)
	writeShares(&w, "Gender", f.Genders)
	writeShares(&w, "Countries", f.Countries)
	writeShares(&w, "How viewers find the channel", readable(f.Traffic))
	writeShares(&w, "Devices", readable(f.Devices))
	writeShares(&w, "Views by type of content", readable(f.Content))

	w.WriteString("\nSLOTS (the audience at each moment, average of the latest long videos)\n")
	if len(f.Slots) == 0 {
		w.WriteString("No retention data. Say in \"caveats\" that the placement is a general advice, and leave \"placements\" with one entry with an empty slot.\n")
	}
	for _, s := range f.Slots {
		fmt.Fprintf(&w, "%s: at %.0f%% of the video (about %s), %.0f%% of the viewers are still watching, about %d viewers.\n", s.ID, s.Share*100, youtube.ClockTime(s.AtSec), s.Audience*100, s.Viewers)
	}
	return sys, w.String()
}

// youtubeNames says in words what YouTube's names mean, because they can
// mislead: SUBSCRIBER is the home page and the subscriptions feed, not subscribers.
var youtubeNames = map[string]string{
	"YT_SEARCH": "YouTube search", "RELATED_VIDEO": "suggested videos", "SUBSCRIBER": "home page and subscriptions feed", "SHORTS": "Shorts feed",
	"EXT_URL": "external pages", "NO_LINK_OTHER": "direct or unknown", "PLAYLIST": "playlists", "YT_CHANNEL": "channel page", "YT_OTHER_PAGE": "other YouTube pages",
	"NOTIFICATION": "notifications", "END_SCREEN": "end screens", "ADVERTISING": "paid ads", "LIVE_REDIRECT": "live redirect", "SOUND_PAGE": "sound pages", "HASHTAGS": "hashtags",
	"MOBILE": "phone", "DESKTOP": "computer", "TV": "TV", "TABLET": "tablet", "GAME_CONSOLE": "game console",
	"videoOnDemand": "long videos", "shorts": "Shorts", "liveStream": "live streams", "posts": "posts",
}

func readable(list []model.NamedShare) []model.NamedShare {
	out := make([]model.NamedShare, 0, len(list))
	for _, s := range list {
		if n, ok := youtubeNames[s.Name]; ok {
			s.Name = n
		}
		out = append(out, s)
	}
	return out
}

func writeShares(w *strings.Builder, label string, list []model.NamedShare) {
	if len(list) == 0 {
		return
	}
	parts := make([]string, 0, len(list))
	for _, s := range list {
		parts = append(parts, fmt.Sprintf("%s %.0f%%", s.Name, s.Share*100))
	}
	fmt.Fprintf(w, "%s: %s.\n", label, strings.Join(parts, ", "))
}

func formatMoney(x float64) string {
	return fmt.Sprintf("%.0f", math.Round(x))
}

// ParseSponsorPitch reads the model's JSON answer. The numbers of a placement
// come from the facts: an unknown slot is dropped.
func ParseSponsorPitch(text string, f model.SponsorFacts) (*model.SponsorPitch, error) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "{"); i > 0 {
		t = t[i:]
	}
	if j := strings.LastIndex(t, "}"); j >= 0 && j < len(t)-1 {
		t = t[:j+1]
	}
	var in struct {
		Subject    string   `json:"subject"`
		Email      string   `json:"email"`
		WhyFit     []string `json:"whyFit"`
		Placements []struct {
			Slot   string `json:"slot"`
			Name   string `json:"name"`
			Why    string `json:"why"`
			Script string `json:"script"`
		} `json:"placements"`
		TalkingPoints []string `json:"talkingPoints"`
		Caveats       []string `json:"caveats"`
	}
	if err := json.Unmarshal([]byte(t), &in); err != nil {
		return nil, fmt.Errorf("sponsor pitch: %w", err)
	}
	if strings.TrimSpace(in.Email) == "" {
		return nil, errors.New("sponsor pitch: the AI answer has no e-mail")
	}
	p := &model.SponsorPitch{Subject: in.Subject, Email: in.Email, WhyFit: nonEmpty(in.WhyFit), TalkingPoints: nonEmpty(in.TalkingPoints), Caveats: nonEmpty(in.Caveats), Facts: f, Placements: []model.SponsorPlacement{}}
	slots := map[string]model.SponsorSlot{}
	for _, s := range f.Slots {
		slots[s.ID] = s
	}
	for _, a := range in.Placements {
		slot, known := slots[strings.ToUpper(strings.TrimSpace(a.Slot))]
		if !known && len(f.Slots) > 0 {
			continue
		}
		p.Placements = append(p.Placements, model.SponsorPlacement{SponsorSlot: slot, Name: a.Name, Why: a.Why, Script: a.Script})
	}
	return p, nil
}

func nonEmpty(list []string) []string {
	out := []string{}
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
