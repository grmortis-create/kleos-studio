package clipengine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// A small picture and a short moving picture (animated WebP) of a Short. They go inside the
// online page of a creator, which can be only about 2 MB, so both files are very small. The
// preview is a picture and not a video: the online pages allow pictures only, and phones in
// battery-saver mode do not start videos by themselves.

const (
	PosterWidth  = 270
	PreviewWidth = 200
)

// posterArgs takes one picture of a video at the given second.
func posterArgs(in string, at float64, out string) []string {
	return []string{"-y", "-hide_banner", "-loglevel", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", in,
		"-frames:v", "1", "-vf", "scale=" + strconv.Itoa(PosterWidth) + ":-2", "-q:v", "7", out}
}

// previewArgs makes an animated WebP of the first seconds of a Short, at a low size and rate.
func previewArgs(in string, seconds float64, out string) []string {
	return []string{"-y", "-hide_banner", "-loglevel", "error", "-i", in, "-t", strconv.FormatFloat(seconds, 'f', 2, 64), "-an",
		"-vf", "scale=" + strconv.Itoa(PreviewWidth) + ":-2,fps=8", "-c:v", "libwebp_anim", "-quality", "30",
		"-compression_level", "6", "-loop", "0", out}
}

// MakePoster saves one picture of the video (JPEG).
func (m *Manager) MakePoster(ctx context.Context, in string, at float64, out string) error {
	cmd := exec.CommandContext(ctx, m.tool("ffmpeg"), posterArgs(in, at, out)...)
	prepareCmd(cmd)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("poster: %w: %s", err, lastChars(string(msg), 300))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return fmt.Errorf("poster: no picture was made")
	}
	return nil
}

// MakePreview saves the first seconds of the video as a small animated WebP.
func (m *Manager) MakePreview(ctx context.Context, in string, seconds float64, out string) error {
	cmd := exec.CommandContext(ctx, m.tool("ffmpeg"), previewArgs(in, seconds, out)...)
	prepareCmd(cmd)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("preview: %w: %s", err, lastChars(string(msg), 300))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return fmt.Errorf("preview: no video was made")
	}
	return nil
}
