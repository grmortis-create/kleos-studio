// Package brands finds the brands that really work with Greek YouTube channels.
// The evidence is public: creators must declare a paid partnership, and they do
// it in the description of the video ("σε συνεργασία με ...", "#ad", a discount
// code). A rule finds the possible lines, and an AI can read them better.
package brands

import (
	"net/url"
	"regexp"
	"strings"

	"kleos/internal/model"
	"kleos/internal/scoring"
)

// Fold makes text comparable: lower case, without Greek accents.
func Fold(s string) string {
	r := strings.NewReplacer("ά", "α", "έ", "ε", "ή", "η", "ί", "ι", "ό", "ο", "ύ", "υ", "ώ", "ω", "ϊ", "ι", "ΐ", "ι", "ϋ", "υ", "ΰ", "υ", "ς", "σ")
	return r.Replace(strings.ToLower(s))
}

// signals are the words of a declared partnership, on folded text. A strong
// signal says that money or goods changed hands; a weak one needs an AI's eye.
var (
	strongSignals = []string{
		"χορηγ", "σε συνεργασια με", "σε συνεργασια μαζι", "με τη συνεργασια", "με την υποστηριξη", "με τη στηριξη", "διαφημιστικη συνεργασια", "περιεχει διαφημιση", "επι πληρωμη",
		"#διαφημιση", "#χορηγια", "#συνεργασια", "#ad ", "#ad\n", "#ad,", "#adv ", "#adv\n", "#advert", "#sponsored", "#sponsor", "sponsored", "paid partnership", "paid promotion", "in partnership with", "in collaboration with", "powered by",
	}
	weakSignals = []string{
		"κωδικο εκπτωσησ", "κωδικοσ εκπτωσησ", "τον κωδικο", "με κωδικο", "κωδικοσ:", "κωδικο:", "κουπονι", "εκπτωση", "promo code", "discount code", "use code", "coupon", "affiliate", "sponsor",
	}
)

var urlRe = regexp.MustCompile(`https?://[^\s<>"')\]]+`)

// platforms and short links are never the brand in a description. A name that
// ends with a dot is a part of the address. Any other name is a whole domain, so
// that x.com does not also match netflix.com.
var platforms = []string{
	"youtube.", "youtu.be", "instagram.", "tiktok.", "facebook.", "fb.me", "fb.com", "twitter.", "x.com", "twitch.", "discord.", "linktr.ee", "patreon.",
	"paypal.", "spotify.", "apple.com", "threads.", "linkedin.", "t.me", "telegram.", "whatsapp.", "beacons.ai", "kick.com", "reddit.", "snapchat.", "google.", "goo.gle", "wikipedia.",
	"bit.ly", "tinyurl.com", "ow.ly", "rebrand.ly", "cutt.ly", "shorturl.at", "lnk.to", "geni.us", "t.co", "tiny.cc", "is.gd", "buff.ly", "lnk.bio", "bio.link", "hoo.be",
}

// Snippet is the part of a video that may declare a partnership.
type Snippet struct {
	Video   model.Video
	Channel string
	Subs    int64
	Lines   []string // the lines with a signal and the lines after them
	Domains []string // the brand-like websites of the description
	Strong  bool
}

// Domain returns the website of a link without www, or "".
func Domain(raw string) string {
	u, err := url.Parse(strings.TrimRight(raw, ".,;:!"))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func isPlatform(d string) bool {
	for _, p := range platforms {
		if strings.HasSuffix(p, ".") {
			if strings.HasPrefix(d, p) || strings.Contains(d, "."+p) {
				return true
			}
		} else if d == p || strings.HasSuffix(d, "."+p) {
			return true
		}
	}
	return false
}

// secondLevel are the names under a country ending: public.com.gr is public.
var secondLevel = map[string]bool{"com": true, "co": true, "org": true, "net": true, "gov": true, "edu": true, "ac": true}

// RootDomain removes a subdomain: lp.freedom24.com is freedom24.com. It returns
// "" if the text is not a website.
func RootDomain(website string) string {
	host := Domain(website)
	if host == "" {
		host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(website)), "www.")
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
	}
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return ""
	}
	n := len(parts) - 2
	if n > 0 && secondLevel[parts[n]] && len(parts[n+1]) == 2 {
		n--
	}
	return strings.Join(parts[n:], ".")
}

// Find returns the part of a video that may declare a partnership.
func Find(v model.Video, channel string, subs int64) (Snippet, bool) {
	s := Snippet{Video: v, Channel: channel, Subs: subs}
	lines := strings.Split(v.Description, "\n")
	keep := map[int]bool{}
	for i, line := range lines {
		f := Fold(line) + "\n"
		strong := containsAny(f, strongSignals)
		if strong || containsAny(f, weakSignals) {
			s.Strong = s.Strong || strong
			// The brand and its link are often on the next lines.
			for k := i; k < len(lines) && k <= i+2; k++ {
				keep[k] = true
			}
		}
	}
	titleStrong := containsAny(Fold(v.Title)+"\n", strongSignals)
	if !s.Strong && !titleStrong && len(keep) == 0 {
		return s, false
	}
	if titleStrong {
		// Some creators declare the partnership only in the title.
		s.Strong = true
		s.Lines = append(s.Lines, strings.TrimSpace(v.Title))
	}
	const maxLines, maxLine = 8, 240
	for i, line := range lines {
		if !keep[i] {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > maxLine {
			line = string(r[:maxLine])
		}
		s.Lines = append(s.Lines, line)
		if len(s.Lines) >= maxLines {
			break
		}
	}
	seen := map[string]bool{}
	for _, raw := range urlRe.FindAllString(v.Description, -1) {
		d := Domain(raw)
		if d == "" || seen[d] || isPlatform(d) {
			continue
		}
		seen[d] = true
		s.Domains = append(s.Domains, d)
		if len(s.Domains) >= 6 {
			break
		}
	}
	return s, len(s.Lines) > 0
}

func containsAny(s string, list []string) bool {
	for _, w := range list {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// partnerRe finds the name after "σε συνεργασία με ..." on the original text.
var partnerRe = regexp.MustCompile(`(?i)(?:σε συνεργασία (?:μαζί )?με|με τη συνεργασία|με την υποστήριξη|χορηγός[:\s]+|χορηγοί[:\s]+|sponsored by|in partnership with|powered by)\s*(?:τον |την |το |τη |της |του |τους |των |@)?([\p{L}0-9@][\p{L}0-9@&.'\-]*(?: [\p{Lu}0-9][\p{L}0-9&.'\-]*){0,2})`)

// RuleBrand is the brand name from the rule alone, used without an AI.
func RuleBrand(s Snippet) string {
	for _, line := range s.Lines {
		if m := partnerRe.FindStringSubmatch(strings.ReplaceAll(line, "‪", "")); m != nil {
			return strings.TrimRight(strings.TrimLeft(m[1], "@"), ".,;:!")
		}
	}
	return ""
}

// Key makes one key for the spellings of a brand: "ΓΕΡΜΑΝΟΣ", "germanosgr" and
// germanos.gr are one brand.
func Key(name, website string) string {
	if root := RootDomain(website); root != "" {
		return cleanKey(root[:strings.IndexByte(root, '.')])
	}
	return NameKey(name)
}

// NameKey is the key from the name alone. Words in brackets only explain the
// name: "Elais (Unilever Hellas)" is Elais.
func NameKey(name string) string {
	return cleanKey(scoring.Greeklish(latinFold.Replace(Fold(CleanName(name)))))
}

// latinFold removes the accents of Latin letters: L'Oréal and L'Oreal are one brand.
var latinFold = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o", "í", "i", "ì", "i", "î", "i", "ï", "i", "ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y", "œ", "oe", "æ", "ae", "ß", "ss")

// CleanName removes the words in brackets from a name.
func CleanName(name string) string {
	if i := strings.IndexByte(name, '('); i > 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}

func cleanKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	k := b.String()
	for _, end := range []string{"gr", "greece", "hellas"} {
		if len(k) > len(end)+2 {
			k = strings.TrimSuffix(k, end)
		}
	}
	return k
}

// Index finds the brand that a name or a website belongs to. Two spellings of
// a brand can have two websites, and a scan must not make two brands from them.
type Index map[string]string

// NewIndex makes an index of the brands.
func NewIndex(list []model.Brand) Index {
	x := Index{}
	for _, b := range list {
		x.Add(b.Key, b.Name, b.Website)
	}
	return x
}

// Add notes a brand.
func (x Index) Add(key, name, website string) {
	x[key] = key
	for _, alias := range []string{NameKey(name), Key("", website)} {
		if _, taken := x[alias]; alias != "" && !taken {
			x[alias] = key
		}
	}
}

// Resolve returns the key of a known brand with this name or website, or the
// new key and false.
func (x Index) Resolve(name, website string) (string, bool) {
	n := NameKey(name)
	if k, ok := x[n]; ok && n != "" {
		return k, true
	}
	s := Key("", website)
	if k, ok := x[s]; ok && s != "" {
		return k, true
	}
	if n != "" {
		return n, false
	}
	return s, false
}

// mentions reports that a snippet names the brand. A short name must be a whole
// word, because "LG" is also in many other words.
func mentions(name, key string, s Snippet) bool {
	text := Fold(s.Video.Title + "\n" + strings.Join(s.Lines, "\n") + "\n" + strings.Join(s.Domains, " "))
	clean := Fold(CleanName(name))
	if clean == "" {
		return false
	}
	if len([]rune(clean)) < 4 {
		return regexp.MustCompile(`(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(clean) + `($|[^\p{L}\p{N}])`).MatchString(text)
	}
	return strings.Contains(text, clean) || (len(key) >= 4 && strings.Contains(cleanKey(scoring.Greeklish(text)), key))
}

// IsGreekSite reports a Greek website.
func IsGreekSite(website string) bool {
	d := Domain(website)
	if d == "" {
		d = strings.ToLower(website)
	}
	return strings.HasSuffix(d, ".gr") || strings.HasSuffix(d, ".cy")
}

// GreekShare is the share of titles with Greek letters.
func GreekShare(videos []model.Video) float64 {
	if len(videos) == 0 {
		return 0
	}
	n := 0
	for _, v := range videos {
		for _, r := range v.Title {
			if r >= 0x0370 && r <= 0x03FF {
				n++
				break
			}
		}
	}
	return float64(n) / float64(len(videos))
}
