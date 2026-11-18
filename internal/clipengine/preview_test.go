package clipengine

import (
	"strings"
	"testing"
)

func TestPosterAndWebVideoArgs(t *testing.T) {
	p := strings.Join(posterArgs("a.mp4", 1.5, "p.jpg"), " ")
	for _, want := range []string{"-ss 1.50", "-i a.mp4", "-frames:v 1", "scale=270:-2", "p.jpg"} {
		if !strings.Contains(p, want) {
			t.Errorf("poster args %q miss %q", p, want)
		}
	}
	v := strings.Join(webVideoArgs("a.mp4", "w.mp4"), " ")
	for _, want := range []string{"-i a.mp4", "scale=720:-2", "libx264", "-maxrate 2000k", "-c:a aac", "+faststart", "w.mp4"} {
		if !strings.Contains(v, want) {
			t.Errorf("web video args %q miss %q", v, want)
		}
	}
}
