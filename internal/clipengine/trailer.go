package clipengine

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A trailer joins the strongest opening of each finished Short into one short
// video. The Shorts already have their captions in the picture, so the trailer
// is only cut and joined: no word is cut in half, and each joint has a very
// short sound fade.

// TrailerWord is a word of a clip with its time, in seconds from the clip start.
type TrailerWord struct {
	Word       string
	Start, End float64
}

const (
	trailerMinPiece = 3.6 // a piece is at least this long
	trailerMaxPiece = 6.5 // and at most this long, if a word ends before
	trailerFallback = 4.6 // without words
	trailerPad      = 0.15
)

var sentenceEnd = regexp.MustCompile(`[.?!…]$`)

// TrailerCut says how many seconds to keep from the start of a clip: up to the end of
// the first sentence that ends between 3.6 and 6.5 seconds, or else up to the first word
// that ends after 3.6 seconds. A clip is never cut longer than itself.
func TrailerCut(words []TrailerWord, clipSeconds float64) float64 {
	end := 0.0
	for _, w := range words {
		if w.End < trailerMinPiece {
			continue
		}
		if w.End > trailerMaxPiece {
			break
		}
		if end == 0 {
			end = w.End
		}
		if sentenceEnd.MatchString(strings.TrimSpace(w.Word)) {
			end = w.End
			break
		}
	}
	if end == 0 {
		end = math.Min(trailerFallback, clipSeconds)
	}
	return math.Round(math.Min(end+trailerPad, clipSeconds)*100) / 100
}

// TrailerPiece is a part of a clip file, from its start.
type TrailerPiece struct {
	File    string
	Seconds float64
}

// trailerArgs builds the ffmpeg arguments: cut the start of each file, make all pieces
// one size and rate, fade the sound at the joints, and join them.
func trailerArgs(pieces []TrailerPiece, w, h int, out string) []string {
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}
	for _, p := range pieces {
		args = append(args, "-t", strconv.FormatFloat(p.Seconds, 'f', 2, 64), "-i", p.File)
	}
	var filt []string
	for i, p := range pieces {
		fadeOut := math.Max(0, p.Seconds-0.18)
		filt = append(filt,
			fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=30,format=yuv420p[v%d]", i, w, h, w, h, i),
			fmt.Sprintf("[%d:a]aresample=48000,aformat=channel_layouts=stereo,afade=t=in:st=0:d=0.05,afade=t=out:st=%.2f:d=0.18[a%d]", i, fadeOut, i))
	}
	var join strings.Builder
	for i := range pieces {
		fmt.Fprintf(&join, "[v%d][a%d]", i, i)
	}
	filt = append(filt, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[v][a]", join.String(), len(pieces)))
	return append(args, "-filter_complex", strings.Join(filt, ";"), "-map", "[v]", "-map", "[a]",
		"-c:v", "libx264", "-crf", "18", "-preset", "medium", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", out)
}

// tool returns the path of an ffmpeg tool: the one that the engine downloaded, or the
// one on the PATH.
func (m *Manager) tool(name string) string {
	m.mu.Lock()
	dir := m.st.FFmpegDir
	m.mu.Unlock()
	if dir != "" {
		if p := filepath.Join(dir, exe(name)); fileExists(p) {
			return p
		}
	}
	return name
}

// MakeTrailer joins the pieces into the file out. It returns the length of the trailer
// in seconds.
func (m *Manager) MakeTrailer(ctx context.Context, pieces []TrailerPiece, out string) (float64, error) {
	if len(pieces) < 2 {
		return 0, fmt.Errorf("a trailer needs at least 2 clips")
	}
	size, err := exec.CommandContext(ctx, m.tool("ffprobe"), "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", pieces[0].File).Output()
	if err != nil {
		return 0, fmt.Errorf("trailer: read the size of the clips: %w", err)
	}
	var w, h int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(size)), "%dx%d", &w, &h); err != nil || w < 2 || h < 2 {
		return 0, fmt.Errorf("trailer: the size of the clips is not clear (%q)", strings.TrimSpace(string(size)))
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 0, err
	}
	tmp := out + ".part.mp4"
	defer os.Remove(tmp)
	cmd := exec.CommandContext(ctx, m.tool("ffmpeg"), trailerArgs(pieces, w, h, tmp)...)
	prepareCmd(cmd)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("trailer: ffmpeg: %w: %s", err, lastChars(string(msg), 300))
	}
	if err := os.Rename(tmp, out); err != nil {
		return 0, err
	}
	d, err := exec.CommandContext(ctx, m.tool("ffprobe"), "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", out).Output()
	if err != nil {
		return 0, nil
	}
	secs, _ := strconv.ParseFloat(strings.TrimSpace(string(d)), 64)
	return secs, nil
}

// lastChars is the end of a text, for an error message.
func lastChars(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[len(r)-n:])
	}
	return s
}
