package ai

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"

	"kleos/internal/model"
)

// Live smoke tests against the CLIs installed on this machine (they use the
// user's subscriptions, never API keys). Run with:
//
//	KLEOS_LIVE_CLI=1 go test ./internal/ai/ -run Live -v -timeout 15m
func liveOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("KLEOS_LIVE_CLI") != "1" {
		t.Skip("set KLEOS_LIVE_CLI=1 to run live CLI smoke tests")
	}
}

func TestLiveCLIReplyOK(t *testing.T) {
	liveOnly(t)
	store := newFakeStore()
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	m.waitDetected(ctx, 60*time.Second)

	for _, id := range []string{ProviderClaudeCLI, ProviderCodexCLI, ProviderGeminiCLI} {
		t.Run(id, func(t *testing.T) {
			p, _ := m.Provider(ctx, id)
			t.Logf("detected: installed=%v version=%s path=%s status=%s (%s)", p.Installed, p.Version, p.Path, p.Status, p.StatusText)
			if !p.Installed {
				t.Skip("not installed")
			}
			if p.Status != StatusReady {
				// Not signed in: still exercise the real spawn path (shim
				// resolution, stdin, output parsing) and show the error.
				start := time.Now()
				_, err := m.completeCLI(ctx, id, m.config(id), Request{Provider: id, Prompt: "Reply with OK", System: "Answer with the single word OK."}, "")
				t.Logf("direct call without sign-in: %v (%.1fs)", err, time.Since(start).Seconds())
				tr := m.Test(ctx, id)
				t.Logf("Test(): ok=%v latency=%dms message=%q", tr.OK, tr.LatencyMs, tr.Message)
				return
			}
			tr := m.Test(ctx, id)
			t.Logf("Test(): ok=%v latency=%dms model=%s message=%q", tr.OK, tr.LatencyMs, tr.Model, tr.Message)
			if !tr.OK {
				t.Errorf("%s is signed in but the test failed: %s", id, tr.Message)
			} else if !strings.Contains(strings.ToUpper(tr.Message), "OK") {
				t.Errorf("unexpected answer %q", tr.Message)
			}
		})
	}
	for _, ev := range store.usage() {
		t.Logf("usage: provider=%s model=%s mode=%s in=%d out=%d cost=$%.5f latency=%dms ok=%v err=%q",
			ev.Provider, ev.Model, ev.Mode, ev.InTokens, ev.OutTokens, ev.CostUSD, ev.LatencyMs, ev.OK, ev.Error)
	}
}

func TestLiveClaudeTitlesGreek(t *testing.T) {
	liveOnly(t)
	store := newFakeStore()
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	m.waitDetected(ctx, 60*time.Second)
	if p, _ := m.Provider(ctx, ProviderClaudeCLI); p.Status != StatusReady {
		t.Skipf("claude-cli not ready: %s", p.StatusText)
	}

	in := greekFixture()
	in.Task = model.TaskTitles
	in.Count = 6
	in.Videos = []model.Video{
		{Title: "Παστίτσιο όπως της γιαγιάς - η πιο εύκολη μπεσαμέλ", Views: 88000, Performance: 4.2, DurationSec: 900},
		{Title: "Γεμιστά στο φούρνο χωρίς κιμά | Λαδερό φαγητό", Views: 41000, Performance: 1.95, DurationSec: 780},
	}
	start := time.Now()
	out, err := m.RunTask(ctx, in, model.AITarget{Provider: ProviderClaudeCLI})
	if err != nil {
		t.Fatalf("RunTask: %v", err)
	}
	t.Logf("wall %.1fs | model=%s latency=%dms in=%d out=%d cost(reported)=$%.4f",
		time.Since(start).Seconds(), out.Response.Model, out.Response.LatencyMs, out.Response.InTokens, out.Response.OutTokens, out.Response.CostUSD)
	if out.Content.Raw != "" {
		t.Fatalf("answer was not parsed:\n%s", out.Content.Raw)
	}
	if len(out.Content.Titles) < 3 {
		t.Fatalf("titles = %d", len(out.Content.Titles))
	}
	for i, ti := range out.Content.Titles {
		t.Logf("%d. [%s] %s (%d chars)\n   why: %s", i+1, ti.Angle, ti.Text, runeLen(ti.Text), ti.Why)
		if runeLen(ti.Text) > 100 {
			t.Errorf("title %d over 100 characters", i+1)
		}
		greek := false
		for _, r := range ti.Text {
			if unicode.Is(unicode.Greek, r) {
				greek = true
				break
			}
		}
		if !greek {
			t.Errorf("title %d is not Greek: %q", i+1, ti.Text)
		}
	}
	if ev := store.usage(); len(ev) == 0 || !ev[len(ev)-1].OK || ev[len(ev)-1].Mode != "cli" {
		t.Errorf("usage not recorded: %+v", ev)
	}
}
