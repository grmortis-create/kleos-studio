package clipengine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// A small picture of a Short, and a copy of the Short for the web. The picture goes inside the
// online page of a creator (about 2 MB at most). The web copy is uploaded next to the page,
// encrypted, so that the creator can play it with sound, pause it and watch it full screen.

const (
	PosterWidth = 270
	WebWidth    = 720 // the web copy is 720 x 1280: sharp on a phone, a few MB per Short
)

// posterArgs takes one picture of a video at the given second.
func posterArgs(in string, at float64, out string) []string {
	return []string{"-y", "-hide_banner", "-loglevel", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", in,
		"-frames:v", "1", "-vf", "scale=" + strconv.Itoa(PosterWidth) + ":-2", "-q:v", "7", out}
}

// webVideoArgs makes the web copy: H.264 and AAC in an MP4 that starts to play before it is
// fully loaded. The bit rate has a ceiling, so a 60 second Short stays under 16 MB.
func webVideoArgs(in, out string) []string {
	return []string{"-y", "-hide_banner", "-loglevel", "error", "-i", in,
		"-vf", "scale=" + strconv.Itoa(WebWidth) + ":-2", "-c:v", "libx264", "-preset", "veryfast", "-crf", "27",
		"-maxrate", "2000k", "-bufsize", "4000k", "-pix_fmt", "yuv420p", "-profile:v", "high",
		"-c:a", "aac", "-b:a", "96k", "-ac", "2", "-movflags", "+faststart", out}
}

// MakePoster saves one picture of the video (JPEG).
func (m *Manager) MakePoster(ctx context.Context, in string, at float64, out string) error {
	return m.ffmpegTo(ctx, "poster", posterArgs(in, at, out), out)
}

// MakeWebVideo saves the web copy of a Short.
func (m *Manager) MakeWebVideo(ctx context.Context, in, out string) error {
	return m.ffmpegTo(ctx, "web video", webVideoArgs(in, out), out)
}

func (m *Manager) ffmpegTo(ctx context.Context, what string, args []string, out string) error {
	cmd := exec.CommandContext(ctx, m.tool("ffmpeg"), args...)
	prepareCmd(cmd)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", what, err, lastChars(string(msg), 300))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return fmt.Errorf("%s: no file was made", what)
	}
	return nil
}
