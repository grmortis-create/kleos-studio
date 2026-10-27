package store

import (
	"context"
	"testing"
	"time"

	"kleos/internal/model"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestCreatorsAndVideos(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	c := &model.Creator{ChannelID: "UC123", Title: "Μαγειρική με τη Μαρία", Tracked: true, Subscribers: 52000}
	c.Scores.Overall = 6.4
	if err := s.SaveCreator(ctx, c); err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 {
		t.Fatal("expected an id")
	}
	// Saving the same channel again updates the same row.
	dup := &model.Creator{ChannelID: "UC123", Title: "Renamed", Tracked: true} // a save replaces the whole row
	if err := s.SaveCreator(ctx, dup); err != nil {
		t.Fatal(err)
	}
	if dup.ID != c.ID {
		t.Fatalf("duplicate channel got a new id %d != %d", dup.ID, c.ID)
	}
	got, err := s.GetCreator(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Renamed" || got.Socials == nil || len(got.Scores.Distribution) != 10 {
		t.Fatalf("unexpected creator %+v", got)
	}
	lead := &model.Creator{ChannelID: "UC999", Title: "Lead", Opportunity: 80}
	_ = s.SaveCreator(ctx, lead)

	tracked := true
	list, err := s.ListCreators(ctx, CreatorFilter{Tracked: &tracked})
	if err != nil || len(list) != 1 {
		t.Fatalf("tracked list = %d, %v", len(list), err)
	}
	found, _ := s.ListCreators(ctx, CreatorFilter{Query: "Lead"})
	if len(found) != 1 || found[0].ChannelID != "UC999" {
		t.Fatalf("search = %+v", found)
	}

	sc := model.VideoScores{Overall: 5.5}
	vids := []model.Video{
		{ID: "vid00000001", CreatorID: c.ID, Title: "Μουσακάς", PublishedAt: time.Now().Add(-48 * time.Hour), Views: 100, Scores: &sc},
		{ID: "vid00000002", CreatorID: c.ID, Title: "Παστίτσιο", PublishedAt: time.Now(), Views: 900, IsShort: true},
	}
	if err := s.SaveVideos(ctx, vids); err != nil {
		t.Fatal(err)
	}
	vs, _ := s.ListVideos(ctx, VideoFilter{CreatorID: c.ID})
	if len(vs) != 2 || vs[0].ID != "vid00000002" {
		t.Fatalf("newest first expected, got %+v", vs)
	}
	short := true
	vs, _ = s.ListVideos(ctx, VideoFilter{CreatorID: c.ID, Shorts: &short})
	if len(vs) != 1 {
		t.Fatalf("shorts filter = %d", len(vs))
	}
	hits, err := s.SearchVideos(ctx, "Μουσ", 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("video search = %+v, %v", hits, err)
	}
	if err := s.DeleteCreator(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetVideo(ctx, "vid00000001"); err != ErrNotFound {
		t.Fatalf("videos must be deleted with the creator, got %v", err)
	}
}

func TestSecretsAndProviders(t *testing.T) {
	s := openTest(t)
	sealed := s.Seal("sk-test-123")
	if sealed == "sk-test-123" || s.Unseal(sealed) != "sk-test-123" {
		t.Fatal("seal/unseal round trip failed")
	}
	if err := s.SaveProviderConfig(model.AIProviderConfig{ID: "openai", Enabled: true, APIKey: "sk-abc"}); err != nil {
		t.Fatal(err)
	}
	var raw string
	_ = s.db.QueryRow("SELECT data FROM ai_providers WHERE id='openai'").Scan(&raw)
	if contains(raw, "sk-abc") {
		t.Fatal("API key stored in plain text")
	}
	if cfg := s.ProviderConfig("openai"); cfg.APIKey != "sk-abc" || !cfg.Enabled {
		t.Fatalf("config = %+v", cfg)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestUsersSessionsTokens(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if _, err := s.CreateUser(ctx, "Admin", "Admin@Example.com", "123", "admin"); err == nil {
		t.Fatal("short password must fail")
	}
	u, err := s.CreateUser(ctx, "Admin", "Admin@Example.com", "secret1", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "wrong", time.Hour); err == nil {
		t.Fatal("wrong password must fail")
	}
	tok, lu, err := s.Login(ctx, "ADMIN@example.com", "secret1", time.Hour)
	if err != nil || lu.ID != u.ID {
		t.Fatalf("login: %v", err)
	}
	if su, err := s.SessionUser(ctx, tok); err != nil || su.ID != u.ID {
		t.Fatalf("session: %v", err)
	}
	_ = s.Logout(ctx, tok)
	if _, err := s.SessionUser(ctx, tok); err == nil {
		t.Fatal("session must be gone after logout")
	}
	api, info, err := s.CreateAPIToken(ctx, "mcp", u.ID)
	if err != nil || info.Prefix == "" {
		t.Fatal(err)
	}
	if tu, ok := s.TokenUser(ctx, api); !ok || tu == nil || tu.ID != u.ID {
		t.Fatal("token must resolve to its user")
	}
	if _, ok := s.TokenUser(ctx, "kls_nope"); ok {
		t.Fatal("unknown token accepted")
	}
}

func TestSuggestionsArenaAndJobs(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	for i, p := range []string{"anthropic", "openai"} {
		sg := &model.Suggestion{Task: model.TaskTitles, VideoID: "v1", Provider: p, Model: "m", BatchID: "b1",
			ScoreBefore: 5, ScoreAfter: 7 + float64(i)}
		if err := s.SaveSuggestion(ctx, sg); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Arena(ctx, "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("arena = %+v, %v", rows, err)
	}
	if rows[0].Provider != "openai" || rows[0].Wins != 1 || rows[1].Wins != 0 {
		t.Fatalf("winner must be openai: %+v", rows)
	}
	j := &model.Job{ID: "j1", Type: "audit", Status: model.JobRunning, CreatedAt: time.Now()}
	_ = s.SaveJob(ctx, j)
	if err := s.FailStaleJobs(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetJob(ctx, "j1")
	if got.Status != model.JobError {
		t.Fatalf("stale job status = %s", got.Status)
	}
}
