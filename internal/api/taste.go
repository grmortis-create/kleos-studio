package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"kleos/internal/model"
)

// The agency's taste, learned from its own choices: every title or
// description that was applied or published from an AI answer is a pick, and
// the other options of that answer are what it passed over. The picks go into
// the AI prompts (titles, description, full, 1-click check), and the 1-click
// check pre-selects the option with the angle the agency picks most.

const (
	tasteChanges  = 300 // changes read per creator
	tasteMinOwn   = 3   // fewer picks for a creator: add the agency's other picks
	tasteMaxLines = 6
)

// tasteStats is what the UI needs to pre-select and to explain.
type tasteStats struct {
	Picks       int            `json:"picks"`       // titles + descriptions picked from AI answers
	OwnPicks    int            `json:"ownPicks"`    // of them, for this creator
	TitleAngles map[string]int `json:"titleAngles"` // angle -> times picked
	DescAngles  map[string]int `json:"descAngles"`
}

type tastePick struct {
	field  string // title | description
	chosen string
	angle  string
	passed []string // the other options of the same answer
	own    bool
}

// taste collects the picks for a creator (and, when it has few, the agency's
// other picks) and writes the prompt section.
func (s *Server) taste(ctx context.Context, creatorID int64) (tasteStats, string) {
	st := tasteStats{TitleAngles: map[string]int{}, DescAngles: map[string]int{}}
	var changes []model.Change
	if creatorID > 0 {
		changes, _ = s.Store.ListChanges(ctx, "", creatorID, tasteChanges)
	}
	picks := s.tastePicks(ctx, changes, true)
	if len(picks) < tasteMinOwn {
		if all, err := s.Store.ListRecentChanges(ctx, tasteChanges); err == nil {
			var others []model.Change
			for _, c := range all {
				if c.CreatorID != creatorID {
					others = append(others, c)
				}
			}
			picks = append(picks, s.tastePicks(ctx, others, false)...)
		}
	}
	if len(picks) == 0 {
		return st, ""
	}
	var titles, descs []string
	for _, p := range picks {
		st.Picks++
		if p.own {
			st.OwnPicks++
		}
		if p.field == "title" {
			if p.angle != "" {
				st.TitleAngles[p.angle]++
			}
			if len(titles) < tasteMaxLines {
				line := fmt.Sprintf("- %q", trimRunes(p.chosen, 110))
				if p.angle != "" {
					line += " (" + p.angle + ")"
				}
				if len(p.passed) > 0 {
					q := make([]string, 0, 2)
					for _, x := range p.passed[:min(2, len(p.passed))] {
						q = append(q, fmt.Sprintf("%q", trimRunes(x, 80)))
					}
					line += " - over " + strings.Join(q, ", ")
				}
				if !p.own {
					line += " [another channel]"
				}
				titles = append(titles, line)
			}
		} else {
			if p.angle != "" {
				st.DescAngles[p.angle]++
			}
			if len(descs) < 3 {
				first := strings.SplitN(strings.TrimSpace(p.chosen), "\n", 2)[0]
				line := fmt.Sprintf("- opening: %q, %d characters", trimRunes(first, 140), len([]rune(p.chosen)))
				if p.angle != "" {
					line += ", angle " + p.angle
				}
				descs = append(descs, line)
			}
		}
	}
	var b strings.Builder
	if len(titles) > 0 {
		b.WriteString("Titles it picked (newest first):\n" + strings.Join(titles, "\n") + "\n")
	}
	if top := topAngles(st.TitleAngles); top != "" {
		b.WriteString("Title angles it picks most: " + top + "\n")
	}
	if len(descs) > 0 {
		b.WriteString("Descriptions it picked:\n" + strings.Join(descs, "\n") + "\n")
	}
	if top := topAngles(st.DescAngles); top != "" {
		b.WriteString("Description angles it picks most: " + top + "\n")
	}
	return st, b.String()
}

// tastePicks turns applied changes that came from AI answers into picks.
func (s *Server) tastePicks(ctx context.Context, changes []model.Change, own bool) []tastePick {
	cache := map[int64]*model.Suggestion{}
	var out []tastePick
	for _, c := range changes {
		if c.SuggestionID <= 0 || (c.Field != "title" && c.Field != "description") || strings.TrimSpace(c.NewValue) == "" {
			continue
		}
		sg, ok := cache[c.SuggestionID]
		if !ok {
			sg, _ = s.Store.GetSuggestion(ctx, c.SuggestionID)
			cache[c.SuggestionID] = sg
		}
		p := tastePick{field: c.Field, chosen: c.NewValue, own: own}
		if sg != nil {
			if c.Field == "title" {
				for _, t := range sg.Content.Titles {
					if strings.TrimSpace(t.Text) == strings.TrimSpace(c.NewValue) {
						p.angle = strings.ToLower(t.Angle)
					} else {
						p.passed = append(p.passed, t.Text)
					}
				}
			} else {
				for _, d := range sg.Content.Descriptions {
					if sameText(d.Text, c.NewValue) {
						p.angle = d.Angle
					}
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// sameText compares two descriptions loosely (edits after "Use" happen).
func sameText(a, b string) bool {
	a, b = strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " ")
	if a == b {
		return true
	}
	n := min(len(a), len(b), 120)
	return n > 40 && a[:n] == b[:n]
}

func topAngles(m map[string]int) string {
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range m {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v || (list[i].v == list[j].v && list[i].k < list[j].k) })
	var parts []string
	for _, x := range list[:min(3, len(list))] {
		parts = append(parts, fmt.Sprintf("%s (%d)", x.k, x.v))
	}
	return strings.Join(parts, ", ")
}

// GET /api/ai/taste?creatorId=
func (s *Server) aiTaste(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("creatorId"), 10, 64)
	st, _ := s.taste(r.Context(), id)
	ok(w, st)
}
