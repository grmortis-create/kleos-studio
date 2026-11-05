package brands

import (
	"fmt"
	"sort"
	"strings"

	"kleos/internal/model"
)

// The match between a brand and ONE channel: a clear score from the real
// numbers of that channel. It compares no channels with each other, and it has
// no secret part: every point has a reason that the agency can read.

// audienceOf says who a category of brand wants to reach.
type audienceOf struct {
	gender string // male | female | "" = both
	ages   []string
}

var (
	young  = []string{"13-17", "18-24", "25-34"}
	adults = []string{"18-24", "25-34", "35-44"}
	broad  = []string{"18-24", "25-34", "35-44", "45-54"}
	older  = []string{"25-34", "35-44", "45-54", "55-64"}
)

var categoryAudience = map[string]audienceOf{
	"gaming": {"male", young}, "tech": {"male", adults}, "software": {"", adults}, "finance": {"", adults}, "food": {"", broad},
	"beauty": {"female", adults}, "fashion": {"female", []string{"18-24", "25-34"}}, "fitness": {"", adults}, "travel": {"", older},
	"cars": {"male", older}, "education": {"", young}, "retail": {"", broad}, "telecom": {"", broad}, "home": {"female", older},
	"kids": {"female", []string{"25-34", "35-44"}}, "health": {"", older}, "entertainment": {"", young}, "energy": {"", older},
	"betting": {"male", broad}, "alcohol": {"", broad}, "other": {"", broad},
}

// topicFit says which brands fit each topic of a channel, the best first.
var topicFit = map[string][]string{
	"gaming": {"gaming", "tech", "software", "telecom", "entertainment", "food"}, "tech": {"tech", "software", "telecom", "retail", "gaming"},
	"food": {"food", "home", "retail", "health"}, "vlog": {"fashion", "beauty", "travel", "food", "telecom", "retail", "entertainment", "health"}, "comedy": {"telecom", "food", "retail", "finance", "fashion", "entertainment"},
	"music": {"telecom", "fashion", "tech", "entertainment"}, "beauty": {"beauty", "fashion", "retail", "health"}, "fitness": {"fitness", "food", "fashion", "health"},
	"education": {"education", "software", "tech"}, "travel": {"travel", "finance", "telecom"}, "cars": {"cars", "telecom", "finance", "tech", "energy"},
	"finance": {"finance", "software", "education", "energy"}, "kids": {"kids", "retail", "food", "education"}, "podcast": {"finance", "software", "education", "retail", "health"},
	"football": {"betting", "fitness", "telecom", "food", "entertainment"}, "diy": {"home", "retail", "tech", "energy"}, "pets": {"retail", "home"},
	"history": {"education", "entertainment", "software", "finance"},
}

// noData says why a number of the audience is missing.
func noData(f model.SponsorFacts, what string) string {
	if f.PublicOnly {
		return fmt.Sprintf("The %s of the audience is known only after the channel connects", what)
	}
	return fmt.Sprintf("YouTube gives no %s data for this channel", what)
}

// Regulated categories need care with young viewers.
var regulated = map[string]bool{"betting": true, "alcohol": true}

// IsRegulated reports a category with legal limits.
func IsRegulated(category string) bool { return regulated[category] }

// Points of the parts of a match.
const (
	pointsTopic = 35
	pointsGen   = 20
	pointsAge   = 20
	pointsReach = 15
	pointsGreek = 10
)

func shareOf(list []model.NamedShare, names ...string) (float64, bool) {
	if len(list) == 0 {
		return 0, false
	}
	sum := 0.0
	for _, s := range list {
		for _, n := range names {
			if s.Name == n {
				sum += s.Share
			}
		}
	}
	return sum, true
}

// typicalSubscribers is the median size of the channels the brand works with.
func typicalSubscribers(b model.Brand) int64 {
	var subs []int64
	seen := map[string]bool{}
	for _, e := range b.Evidence {
		if e.Subscribers > 0 && !seen[e.Channel] {
			seen[e.Channel] = true
			subs = append(subs, e.Subscribers)
		}
	}
	if len(subs) == 0 {
		return 0
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i] < subs[j] })
	return subs[len(subs)/2]
}

// MatchBrand scores one brand for one channel, from 0 to 100, with the reasons.
func MatchBrand(b model.Brand, f model.SponsorFacts) model.BrandMatch {
	category := strings.ToLower(strings.TrimSpace(b.Category))
	if category == "" {
		category = "other"
	}
	want, known := categoryAudience[category]
	if !known {
		want = categoryAudience["other"]
	}
	// A brand can differ from its category: AXE is beauty, and it is for men.
	switch b.Gender {
	case "male", "female":
		want.gender = b.Gender
	case "any":
		want.gender = ""
	}
	m := model.BrandMatch{}
	score := 0

	// Topic.
	topic := strings.ToLower(strings.TrimSpace(f.Category))
	if fits, ok := topicFit[topic]; ok {
		place := -1
		for i, c := range fits {
			if c == category {
				place = i
			}
		}
		switch {
		case place == 0:
			score += pointsTopic
			m.Reasons = append(m.Reasons, "The topic of the channel is exactly this category")
		case place > 0:
			score += pointsTopic * 7 / 10
			m.Reasons = append(m.Reasons, "The topic of the channel fits this category")
		default:
			score += pointsTopic / 5
			m.Reasons = append(m.Reasons, "The topic of the channel is far from this category")
		}
	} else {
		score += pointsTopic / 2
		m.Reasons = append(m.Reasons, "The channel has no topic yet: choose its topic")
	}

	// Gender.
	if want.gender == "" {
		score += pointsGen
		if s, ok := shareOf(f.Genders, "male"); ok {
			m.Reasons = append(m.Reasons, fmt.Sprintf("This category fits any gender (the audience: %.0f%% men)", s*100))
		}
	} else if s, ok := shareOf(f.Genders, want.gender); ok {
		label := "men"
		if want.gender == "female" {
			label = "women"
		}
		switch {
		case s >= 0.6:
			score += pointsGen
		case s >= 0.4:
			score += pointsGen * 6 / 10
		default:
			score += pointsGen / 5
		}
		m.Reasons = append(m.Reasons, fmt.Sprintf("%.0f%% of the audience are %s", s*100, label))
	} else {
		score += pointsGen / 2
		m.Reasons = append(m.Reasons, noData(f, "gender"))
	}

	// Age.
	if s, ok := shareOf(f.Ages, want.ages...); ok {
		switch {
		case s >= 0.6:
			score += pointsAge
		case s >= 0.4:
			score += pointsAge * 6 / 10
		default:
			score += pointsAge / 5
		}
		m.Reasons = append(m.Reasons, fmt.Sprintf("%.0f%% of the audience are in the ages of this category (%s)", s*100, strings.Join(want.ages, ", ")))
	} else {
		score += pointsAge / 2
		m.Reasons = append(m.Reasons, noData(f, "age"))
	}

	// Reach: the size of the channels that the brand already works with, or
	// else the average views.
	if typical := typicalSubscribers(b); typical > 0 && f.Subscribers > 0 {
		ratio := float64(f.Subscribers) / float64(typical)
		switch {
		case ratio >= 0.5:
			score += pointsReach
			m.Reasons = append(m.Reasons, fmt.Sprintf("Its size fits: this brand works with channels of about %s subscribers", shortCount(typical)))
		case ratio >= 0.1:
			score += pointsReach / 2
			m.Reasons = append(m.Reasons, fmt.Sprintf("Smaller than usual for this brand (its channels: about %s subscribers)", shortCount(typical)))
		default:
			score += pointsReach / 5
			m.Reasons = append(m.Reasons, fmt.Sprintf("Much smaller than usual for this brand (its channels: about %s subscribers)", shortCount(typical)))
		}
	} else {
		switch {
		case f.AvgViews >= 10000:
			score += pointsReach
		case f.AvgViews >= 2000:
			score += pointsReach * 7 / 10
		case f.AvgViews >= 500:
			score += pointsReach * 4 / 10
		default:
			score += pointsReach / 5
		}
		m.Reasons = append(m.Reasons, fmt.Sprintf("%s average views per video", shortCount(f.AvgViews)))
	}

	// Where the viewers live.
	if s, ok := shareOf(f.Countries, "GR", "CY"); ok {
		if b.Greek {
			switch {
			case s >= 0.7:
				score += pointsGreek
			case s >= 0.4:
				score += pointsGreek / 2
			}
			m.Reasons = append(m.Reasons, fmt.Sprintf("%.0f%% of the views come from Greece and Cyprus", s*100))
		} else {
			score += pointsGreek
		}
	} else {
		score += pointsGreek / 2
	}

	// What can reduce a match.
	if f.AdShare >= 0.3 {
		m.Warnings = append(m.Warnings, fmt.Sprintf("%.0f%% of the views came from paid ads: use the views of the latest videos", f.AdShare*100))
	}
	if regulated[category] {
		if s, ok := shareOf(f.Ages, "13-17"); ok && s >= 0.05 {
			score /= 3
			m.Warnings = append(m.Warnings, fmt.Sprintf("Not suitable: %.0f%% of the audience are under 18, and this category is for adults only", s*100))
		} else if !ok {
			score = score * 6 / 10
			m.Warnings = append(m.Warnings, "The age of the audience is not known, and this category is for adults only: check it first")
		} else {
			m.Warnings = append(m.Warnings, "Regulated category: check the law, and YouTube's rules, before you pitch")
		}
	}
	if score > 100 {
		score = 100
	}
	m.Score = score
	return m
}

func shortCount(n int64) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	case n >= 1000:
		return fmt.Sprintf("%.0fK", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}
