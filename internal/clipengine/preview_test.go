package clipengine

import (
	"strings"
	"testing"
)

func TestPreviewArgs(t *testing.T) {
	p := strings.Join(posterArgs("a.mp4", 1.5, "p.jpg"), " ")
	for _, want := range []string{"-ss 1.50", "-i a.mp4", "-frames:v 1", "scale=270:-2", "p.jpg"} {
		if !strings.Contains(p, want) {
			t.Errorf("poster args %q miss %q", p, want)
		}
	}
	v := strings.Join(previewArgs("a.mp4", 3, "v.webp"), " ")
	for _, want := range []string{"-t 3.00", "-an", "scale=200:-2,fps=8", "libwebp_anim", "-loop 0", "v.webp"} {
		if !strings.Contains(v, want) {
			t.Errorf("preview args %q miss %q", v, want)
		}
	}
}
