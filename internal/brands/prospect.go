package brands

import (
	"fmt"
	"strings"

	"kleos/internal/model"
)

// A channel that is not connected yet: only its public numbers are known. The
// agency can still show it which brands fit, so that the creator sees a reason to
// connect. Nothing here promises a deal, and no brand gets a pitch in the name of
// a creator who did not agree.

// topicWords find the topic of a channel in its titles, on folded text.
var topicWords = map[string][]string{
	"gaming":    {"gameplay", "minecraft", "fortnite", "gta", "fifa", "valorant", "roblox", "league of legends", "let's play", "gaming"},
	"tech":      {"unboxing", "iphone", "samsung", "κινητο", "laptop", "τεχνολογια", "review"},
	"vlog":      {"vlog", "lifestyle", "καθημεριν", "η μερα μου", "24 ωρες", "μια μερα", "story time", "storytime"},
	"comedy":    {"φαρσα", "αστει", "sketch", "funny", "prank", "παρωδια", "κωμωδια", "stand up"},
	"beauty":    {"μακιγιαζ", "makeup", "skincare", "grwm", "ομορφια", "μαλλια", "haul", "περιποι", "μοδα"},
	"food":      {"συνταγ", "μαγειρ", "recipe", "κουζινα", "γλυκο", "food"},
	"fitness":   {"γυμναστικ", "προπονηση", "workout", "fitness", "διατροφ", "yoga", "αδυνατισμα"},
	"travel":    {"ταξιδ", "travel", "νησι", "εκδρομ", "camping"},
	"cars":      {"αυτοκινητ", "αμαξι", "μηχανη", "car review", "μοτο"},
	"finance":   {"επενδυσ", "χρηματ", "μετοχ", "crypto", "κρυπτο", "οικονομ"},
	"kids":      {"παιδικ", "παραμυθ", "για παιδια"},
	"music":     {"official music", "cover", "τραγουδι", "κιθαρα", "official video"},
	"football":  {"ποδοσφαιρ", "ολυμπιακ", "παναθηναικ", "παοκ", "μπασκετ", "αγωνας"},
	"podcast":   {"podcast", "συνεντευξη"},
	"education": {"μαθημα", "πανελληνι", "εξηγηση", "μαθηματικα"},
	"diy":       {"diy", "ανακαινισ", "κατασκευ", "μαστορε", "κηπουρικ", "διακοσμηση"},
	"pets":      {"σκυλ", "γατα", "γατες", "κατοικιδι"},
	"history":   {"ιστορια", "μυθολογια", "εγκλημα", "μυστηρι", "ντοκιμαντερ"},
}

// GuessTopic finds the topic of a channel from its titles. It returns "" if no
// topic is clear: a wrong topic is worse than no topic.
func GuessTopic(videos []model.Video) string {
	const minVideos, minShare = 3, 0.12
	count := map[string]int{}
	n := 0
	for _, v := range videos {
		if n >= 40 {
			break
		}
		n++
		title := Fold(v.Title)
		for topic, words := range topicWords {
			if containsAny(title, words) {
				count[topic]++
			}
		}
	}
	best, top := "", 0
	for _, topic := range sortedTopics() {
		if count[topic] > top {
			best, top = topic, count[topic]
		}
	}
	if top < minVideos || float64(top) < minShare*float64(n) {
		return ""
	}
	return best
}

// sortedTopics gives one order, so that a tie has one answer.
func sortedTopics() []string {
	return []string{"vlog", "beauty", "gaming", "tech", "comedy", "food", "fitness", "travel", "cars", "finance", "kids", "music", "football", "podcast", "education", "diy", "pets", "history"}
}

// ProofOf says how strong the proof of a brand is: videos, or the level of its page.
func ProofOf(b model.Brand) string {
	if b.Videos > 0 {
		return "videos"
	}
	return b.ProofLevel
}

// OwnDeal reports that the videos of this channel already declare this brand.
func OwnDeal(b model.Brand, channelID string) bool {
	for _, e := range b.Evidence {
		if channelID != "" && e.ChannelID == channelID {
			return true
		}
	}
	return false
}

// Pick chooses the brands to name to a creator, from a list with the best first.
// Only a brand with real proof goes in, with at most two of one category, so that
// the list shows what the channel can get. A regulated brand never goes in, because
// the age of the audience is not known.
func Pick(list []model.Brand, channelID string, max int) []model.Brand {
	var out []model.Brand
	perCategory := map[string]int{}
	for _, b := range list {
		if len(out) >= max {
			break
		}
		proof := ProofOf(b)
		if (proof != "videos" && proof != model.ProofCampaign) || IsRegulated(b.Category) || b.Status == model.BrandNo || OwnDeal(b, channelID) {
			continue
		}
		if perCategory[b.Category] >= 2 {
			continue
		}
		perCategory[b.Category]++
		out = append(out, b)
	}
	return out
}

var categoryEl = map[string]string{
	"tech": "τεχνολογία", "gaming": "gaming", "finance": "οικονομικά", "food": "τρόφιμα και ποτά", "beauty": "ομορφιά", "fashion": "μόδα", "fitness": "γυμναστική",
	"travel": "ταξίδια", "cars": "αυτοκίνητα", "education": "εκπαίδευση", "retail": "καταστήματα", "telecom": "τηλεφωνία", "software": "εφαρμογές", "home": "σπίτι",
	"kids": "παιδικά", "health": "υγεία", "entertainment": "ψυχαγωγία", "energy": "ενέργεια", "other": "άλλο",
}

// CategoryLabel is the name of a category for a reader: Greek or English.
func CategoryLabel(category, lang string) string {
	if lang == "en" {
		if category == "" {
			return "other"
		}
		return category
	}
	if l := categoryEl[category]; l != "" {
		return l
	}
	return categoryEl["other"]
}

// ProspectMessage writes the message for a creator who has not connected yet. It
// says what is known, what connecting adds, and it promises no deal.
func ProspectMessage(lang, channel string, f model.SponsorFacts, picks []model.Brand, agency string) string {
	var b strings.Builder
	if lang == "en" {
		fmt.Fprintf(&b, "Hi %s,\n\n", channel)
		fmt.Fprintf(&b, "We looked at your channel: %s subscribers and about %s views per video on your latest videos.\n\n", shortCount(f.Subscribers), shortCount(f.AvgViews))
		b.WriteString("We checked which brands already work with Greek creators and fit your channel. These came first:\n\n")
		for _, p := range picks {
			proof := "it ran a campaign with creators"
			if ProofOf(p) == "videos" {
				proof = "we found it in public videos of Greek creators"
			}
			fmt.Fprintf(&b, "• %s (%s): %s\n", CleanName(p.Name), p.Category, proof)
		}
		b.WriteString("\nWhen you connect your channel to ViewForge, we get your exact numbers: gender, age, country, CTR and where viewers leave. With these we ask for sponsorships with real data that others do not have. We do not promise a deal or an amount. We do the work of talking to them with the right numbers.\n\nCan we show you how it works?")
	} else {
		fmt.Fprintf(&b, "Γεια σου %s,\n\n", channel)
		fmt.Fprintf(&b, "Είδαμε το κανάλι σου: %s συνδρομητές και περίπου %s προβολές ανά βίντεο στα τελευταία σου βίντεο.\n\n", shortCount(f.Subscribers), shortCount(f.AvgViews))
		b.WriteString("Ψάξαμε ποια brands δουλεύουν ήδη με Έλληνες δημιουργούς και ταιριάζουν με το κανάλι σου. Αυτά βγήκαν πρώτα:\n\n")
		for _, p := range picks {
			proof := "έχει κάνει καμπάνια με δημιουργούς"
			if ProofOf(p) == "videos" {
				proof = "το βρήκαμε σε δημόσια βίντεο Ελλήνων δημιουργών"
			}
			category := categoryEl[p.Category]
			if category == "" {
				category = categoryEl["other"]
			}
			fmt.Fprintf(&b, "• %s (%s): %s\n", CleanName(p.Name), category, proof)
		}
		b.WriteString("\nΌταν συνδέσεις το κανάλι σου στο ViewForge, έχουμε τα ακριβή σου νούμερα: φύλο, ηλικία, χώρα, CTR και πού φεύγουν οι θεατές. Με αυτά ζητάμε χορηγίες με πραγματικά στοιχεία, που άλλοι δεν έχουν. Δεν υποσχόμαστε χορηγία ή ποσό. Αναλαμβάνουμε να τους μιλήσουμε με τα σωστά νούμερα.\n\nΘέλεις να σου δείξουμε πώς δουλεύει;")
	}
	if agency = strings.TrimSpace(agency); agency != "" {
		b.WriteString("\n\n" + agency)
	}
	return b.String()
}
