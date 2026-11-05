package brands

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Finding is what one snippet says about a brand.
type Finding struct {
	I        int    `json:"i"`
	Brand    string `json:"brand"`
	Website  string `json:"website"`
	Category string `json:"category"`
	Greek    bool   `json:"greek"`
	Kind     string `json:"kind"` // paid | affiliate | gifted | self | none
	Quote    string `json:"quote"`
}

// Categories of a brand.
var Categories = []string{"tech", "gaming", "finance", "food", "beauty", "fashion", "fitness", "travel", "cars", "education", "retail", "telecom", "software", "home", "kids", "health", "entertainment", "energy", "betting", "alcohol", "other"}

// BatchPrompt asks an AI to read many snippets at once. Only public text goes out.
func BatchPrompt(list []Snippet) (string, string) {
	sys := "You read descriptions of Greek YouTube videos and find the brands that work with the creator.\n" +
		"For each item, decide if the text declares a partnership with a brand, and return it.\n" +
		"Rules:\n" +
		`- "paid": a sponsor or a declared partnership ("σε συνεργασία με", "χορηγός", "#ad", "sponsored by"), or a discount code that a brand gave to this creator.` + "\n" +
		`- "affiliate": only a shopping link with a commission, and no partnership in words.` + "\n" +
		`- "gifted": the brand gave a product, and the text says so.` + "\n" +
		`- "self": the creator's own shop, merch, event, channel or company.` + "\n" +
		`- "none": no brand partnership. For example news about a company, a game that the video is about, a store that is only mentioned, music credits, or a thank-you to a person.` + "\n" +
		"- Use the real, usual name of the brand, in its usual spelling (\"Germanos\", not \"ΓΕΡΜΑΝΟΣ\"). Never invent a brand or a website.\n" +
		"- \"website\": only a domain from the item's list that belongs to this brand, otherwise empty.\n" +
		"- \"greek\": true if it is a Greek company or a Greek store, false for an international company.\n" +
		"- \"category\": one of " + strings.Join(Categories, ", ") + ".\n" +
		"- \"quote\": the exact short phrase of the text that proves it, in its original language.\n" +
		`Return only JSON: {"items":[{"i":1,"brand":"","website":"","category":"","greek":false,"kind":"none","quote":""}]} with one entry per item. If one item has two brands, return two entries with the same i.`
	var b strings.Builder
	for i, s := range list {
		fmt.Fprintf(&b, "ITEM %d\nChannel: %s\nTitle: %s\nText:\n%s\n", i+1, s.Channel, s.Video.Title, strings.Join(s.Lines, "\n"))
		if len(s.Domains) > 0 {
			fmt.Fprintf(&b, "Domains in the description: %s\n", strings.Join(s.Domains, ", "))
		}
		b.WriteString("\n")
	}
	return sys, b.String()
}

// ParseBatch reads the AI's answer. It keeps only real items of the batch.
func ParseBatch(text string, n int) ([]Finding, error) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "{"); i > 0 {
		t = t[i:]
	}
	if j := strings.LastIndex(t, "}"); j >= 0 && j < len(t)-1 {
		t = t[:j+1]
	}
	var in struct {
		Items []Finding `json:"items"`
	}
	if err := json.Unmarshal([]byte(t), &in); err != nil {
		return nil, fmt.Errorf("sponsor research: %w", err)
	}
	if in.Items == nil {
		return nil, errors.New("sponsor research: the AI answer has no items")
	}
	out := make([]Finding, 0, len(in.Items))
	for _, f := range in.Items {
		f.Brand = strings.TrimSpace(f.Brand)
		f.Kind = strings.ToLower(strings.TrimSpace(f.Kind))
		if f.I < 1 || f.I > n || f.Brand == "" {
			continue
		}
		if f.Kind != "paid" && f.Kind != "affiliate" && f.Kind != "gifted" {
			continue // self, none or an unknown kind
		}
		out = append(out, f)
	}
	return out, nil
}
