package discovery

import "kleos/internal/model"

// Niches are discovery presets with Greek, Greeklish and English search terms.
var Niches = []model.Niche{
	{ID: "gaming", Label: "Gaming", LabelEl: "Gaming", Emoji: "🎮", Keywords: []string{
		"gameplay ελληνικά", "ελληνικό gaming", "minecraft ελληνικά", "fortnite ελληνικα", "gta ελληνικά", "ελληνας youtuber gaming", "fifa ελληνικά", "let's play ελληνικά"}},
	{ID: "food", Label: "Food & cooking", LabelEl: "Μαγειρική", Emoji: "🍳", Keywords: []string{
		"συνταγές μαγειρικής", "εύκολες συνταγές", "ελληνική κουζίνα συνταγή", "γλυκά συνταγές", "συνταγες", "food vlog ελλάδα", "street food αθήνα"}},
	{ID: "tech", Label: "Tech & reviews", LabelEl: "Τεχνολογία", Emoji: "📱", Keywords: []string{
		"review ελληνικά", "unboxing ελληνικά", "κινητά review", "τεχνολογία ελληνικά", "laptop review ελληνικα", "tech ελληνικά"}},
	{ID: "vlog", Label: "Vlogs & lifestyle", LabelEl: "Vlogs", Emoji: "🎥", Keywords: []string{
		"vlog ελληνικά", "καθημερινό vlog", "η μέρα μου vlog", "lifestyle ελληνικά", "ελληνίδα youtuber", "ελληνας youtuber"}},
	{ID: "comedy", Label: "Comedy & sketches", LabelEl: "Κωμωδία", Emoji: "😂", Keywords: []string{
		"ελληνικά αστεία", "κωμωδία sketch", "φάρσες ελληνικές", "αστεία βίντεο ελληνικά", "stand up comedy ελληνικά", "parody ελληνικά"}},
	{ID: "music", Label: "Music", LabelEl: "Μουσική", Emoji: "🎵", Keywords: []string{
		"ελληνική μουσική cover", "ελληνικό τραπ", "ελληνικό rap", "κιθάρα μαθήματα ελληνικά", "τραγούδι cover ελληνικό", "ελληνικά τραγούδια live"}},
	{ID: "beauty", Label: "Beauty & fashion", LabelEl: "Ομορφιά", Emoji: "💄", Keywords: []string{
		"μακιγιάζ tutorial", "περιποίηση μαλλιών", "ομορφιά ελληνικά", "μόδα haul ελληνικά", "skincare ελληνικά", "grwm ελληνικά"}},
	{ID: "fitness", Label: "Fitness & health", LabelEl: "Γυμναστική", Emoji: "💪", Keywords: []string{
		"γυμναστική στο σπίτι", "προπόνηση ελληνικά", "διατροφή συμβουλές", "αδυνάτισμα", "fitness ελληνικά", "yoga ελληνικά"}},
	{ID: "education", Label: "Education", LabelEl: "Εκπαίδευση", Emoji: "📚", Keywords: []string{
		"μαθήματα ελληνικά", "πανελλήνιες", "μαθηματικά λύσεις", "φυσική μάθημα", "αγγλικά μαθήματα", "εκπαιδευτικό βίντεο"}},
	{ID: "travel", Label: "Travel", LabelEl: "Ταξίδια", Emoji: "✈️", Keywords: []string{
		"ταξίδι vlog", "ελληνικά νησιά", "ταξιδιωτικό ελληνικά", "travel vlog ελλάδα", "εκδρομή", "camping ελλάδα"}},
	{ID: "cars", Label: "Cars & moto", LabelEl: "Αυτοκίνητα", Emoji: "🚗", Keywords: []string{
		"δοκιμή αυτοκινήτου", "αυτοκίνητα review", "μηχανές μοτο ελληνικά", "αμάξι review", "car review ελληνικά"}},
	{ID: "finance", Label: "Money & business", LabelEl: "Χρήματα", Emoji: "💶", Keywords: []string{
		"επενδύσεις ελληνικά", "χρήματα συμβουλές", "κρυπτονομίσματα ελληνικά", "επιχειρηματικότητα", "μετοχές ελληνικά", "οικονομικά ελληνικά"}},
	{ID: "kids", Label: "Kids & family", LabelEl: "Παιδικά", Emoji: "🧸", Keywords: []string{
		"παιδικά τραγούδια", "παιχνίδια για παιδιά", "οικογένεια vlog", "παιδικό κανάλι", "παραμύθια ελληνικά"}},
	{ID: "podcast", Label: "Podcasts & talk", LabelEl: "Podcasts", Emoji: "🎙️", Keywords: []string{
		"podcast ελληνικό", "ελληνικό podcast συνέντευξη", "συζήτηση podcast", "talk show ελληνικά"}},
	{ID: "football", Label: "Football & sports", LabelEl: "Αθλητικά", Emoji: "⚽", Keywords: []string{
		"ποδόσφαιρο ελληνικά", "ολυμπιακός", "παναθηναϊκός", "αεκ", "παοκ", "μπάσκετ ελληνικά", "αθλητικά νέα"}},
	{ID: "diy", Label: "DIY & home", LabelEl: "DIY & σπίτι", Emoji: "🛠️", Keywords: []string{
		"κατασκευές diy", "ανακαίνιση σπιτιού", "μαστορέματα", "κηπουρική", "διακόσμηση σπιτιού"}},
	{ID: "pets", Label: "Pets & animals", LabelEl: "Κατοικίδια", Emoji: "🐾", Keywords: []string{
		"σκύλος εκπαίδευση", "γάτες αστεία", "κατοικίδια", "ζώα ελλάδα"}},
	{ID: "history", Label: "History & mysteries", LabelEl: "Ιστορία", Emoji: "🏛️", Keywords: []string{
		"ελληνική ιστορία", "ελληνική μυθολογία", "ντοκιμαντέρ ελληνικά", "μυστήρια ελλάδα", "αληθινά εγκλήματα ελλάδα"}},
}

// NicheByID returns a niche preset.
func NicheByID(id string) (model.Niche, bool) {
	for _, n := range Niches {
		if n.ID == id {
			return n, true
		}
	}
	return model.Niche{}, false
}
