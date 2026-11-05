package brands

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"kleos/internal/model"
	"kleos/internal/store"
)

// The brands from web research: each one has a public page that names it with
// creators, and a level that says how strong that page is. They enter the list
// one time per version of the list, so a brand that the agency deleted does not
// come back at each start.

//go:embed research.json
var researchJSON []byte

// researchVersion changes when research.json gets new brands.
const researchVersion = 1

const researchSetting = "brands_research_version"

type researchEntry struct {
	Name      string   `json:"name"`
	Website   string   `json:"website"`
	Category  string   `json:"category"`
	Greek     bool     `json:"greek"`
	Platforms []string `json:"platforms"`
	Source    string   `json:"source"`
	Proof     string   `json:"proof"`
	Level     string   `json:"level"`
	Year      int      `json:"year"`
	Gender    string   `json:"gender"`
}

// ResearchBrands returns the list from the research.
func ResearchBrands() ([]model.Brand, error) {
	var list []researchEntry
	if err := json.Unmarshal(researchJSON, &list); err != nil {
		return nil, fmt.Errorf("research list: %w", err)
	}
	out := make([]model.Brand, 0, len(list))
	for _, e := range list {
		key := Key(e.Name, e.Website)
		if key == "" || e.Source == "" {
			continue
		}
		out = append(out, model.Brand{Key: key, Name: e.Name, Website: e.Website, Category: e.Category, Greek: e.Greek,
			Platforms: e.Platforms, SourceURL: e.Source, Proof: e.Proof, ProofLevel: e.Level, Year: e.Year, Gender: e.Gender})
	}
	return out, nil
}

// SeedResearch adds the research list, one time per version.
func SeedResearch(ctx context.Context, st *store.Store) error {
	var done int
	if ok, err := st.GetSetting(researchSetting, &done); err != nil {
		return err
	} else if ok && done >= researchVersion {
		return nil
	}
	list, err := ResearchBrands()
	if err != nil {
		return err
	}
	known, err := st.ListBrands(ctx)
	if err != nil {
		return err
	}
	index := NewIndex(known)
	for i := range list {
		// A brand that the agency or a scan already found gets the proof, not a twin.
		if key, ok := index.Resolve(list[i].Name, list[i].Website); ok {
			list[i].Key = key
		}
		if err := st.UpsertBrand(ctx, &list[i]); err != nil {
			return err
		}
		index.Add(list[i].Key, list[i].Name, list[i].Website)
	}
	return st.PutSetting(researchSetting, researchVersion)
}
