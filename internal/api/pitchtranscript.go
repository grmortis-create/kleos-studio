package api

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"kleos/internal/brands"
	"kleos/internal/youtube"
)

// The transcript of a video for the analysis page: blocks with their times for
// the AI, the facts that ViewForge measures in it, and the check of each time
// that the AI writes. A time that the transcript does not have is removed.

type textBlock struct {
	Start time.Duration
	Text  string
}

const (
	transcriptMaxChars = 24000
	chapterTolerance   = 20 * time.Second // a chapter may start near a block start
	minChapterGap      = 10 * time.Second // YouTube's rule for chapters
)

// clock writes a time as m:ss, or h:mm:ss for a long video.
func clock(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

var clockRe = regexp.MustCompile(`^(?:(\d{1,2}):)?(\d{1,2}):(\d{2})$`)

// parseClock reads m:ss, mm:ss or h:mm:ss, also in [brackets].
func parseClock(s string) (time.Duration, bool) {
	m := clockRe.FindStringSubmatch(strings.Trim(strings.TrimSpace(s), "[]()"))
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	sec, _ := strconv.Atoi(m[3])
	if sec >= 60 {
		return 0, false
	}
	return time.Duration(h)*time.Hour + time.Duration(min)*time.Minute + time.Duration(sec)*time.Second, true
}

// transcriptBlocks joins the caption lines into blocks: a time mark every 20
// seconds, or less often in a long video. If the text is too long for the AI, each
// block keeps its start.
func transcriptBlocks(lines []youtube.TranscriptLine, dur time.Duration) []textBlock {
	size := 20 * time.Second
	switch {
	case dur > time.Hour:
		size = time.Minute
	case dur > 40*time.Minute:
		size = 45 * time.Second
	case dur > 20*time.Minute:
		size = 30 * time.Second
	}
	var out []textBlock
	var cur *textBlock
	for _, l := range lines {
		if cur == nil || l.Start-cur.Start >= size {
			if cur != nil {
				out = append(out, *cur)
			}
			cur = &textBlock{Start: l.Start}
		}
		if cur.Text != "" {
			cur.Text += " "
		}
		cur.Text += l.Text
	}
	if cur != nil {
		out = append(out, *cur)
	}
	chars := 0
	for _, b := range out {
		chars += len([]rune(b.Text)) + 10
	}
	if chars > transcriptMaxChars && len(out) > 0 {
		per := max(80, transcriptMaxChars/len(out))
		for i := range out {
			if r := []rune(out[i].Text); len(r) > per {
				out[i].Text = string(r[:per]) + "…"
			}
		}
	}
	return out
}

// isFiller is a caption that is no speech: [μουσική], [Music], [γέλια].
func isFiller(text string) bool {
	t := strings.TrimSpace(brands.Fold(text))
	return strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")
}

// transcriptSignals are the facts that ViewForge measures in a transcript: long
// parts without speech, a late start, a long end. They help the AI find the
// moments where viewers can leave.
func transcriptSignals(lines []youtube.TranscriptLine, dur time.Duration, lang string) []string {
	var out []string
	speech := lines[:0:0]
	for _, l := range lines {
		if !isFiller(l.Text) {
			speech = append(speech, l)
		}
	}
	if len(speech) == 0 {
		return nil
	}
	if first := speech[0].Start; first >= 8*time.Second {
		out = append(out, fmt.Sprintf("The first words come at %s.", clock(first)))
	}
	for i := 1; i < len(speech); i++ {
		if gap := speech[i].Start - speech[i-1].Start; gap >= 25*time.Second {
			out = append(out, fmt.Sprintf("No speech from %s to %s (%d seconds).", clock(speech[i-1].Start), clock(speech[i].Start), int(gap/time.Second)))
		}
		if len(out) >= 8 {
			break
		}
	}
	if last := speech[len(speech)-1].Start; dur-last >= 40*time.Second {
		out = append(out, fmt.Sprintf("The last words come at %s, and the video ends at %s.", clock(last), clock(dur)))
	}
	return out
}

var chapterLineRe = regexp.MustCompile(`^\s*\[?((?:\d{1,2}:)?\d{1,2}:\d{2})\]?\s*[-–—:|]?\s*(.*)$`)

// nearStart reports a time at the start of the video or near a transcript block.
func nearStart(t time.Duration, starts []time.Duration) bool {
	if t == 0 {
		return true
	}
	for _, s := range starts {
		if d := t - s; d > -chapterTolerance && d < chapterTolerance {
			return true
		}
	}
	return false
}

// fixChapters keeps only the chapters whose times the transcript has, in the
// form that YouTube reads: the first at 00:00, then rising times, at least 10
// seconds apart, at least 3 chapters. Without a transcript there are no chapters.
func fixChapters(desc string, starts []time.Duration, dur time.Duration) string {
	lines := strings.Split(strings.ReplaceAll(desc, "\r\n", "\n"), "\n")
	type chapter struct {
		at    time.Duration
		title string
	}
	var chapters []chapter
	first := -1 // where the chapters go in the text
	var rest []string
	for _, line := range lines {
		low := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(low, "[time]") || strings.HasPrefix(low, "[χρόνος]") {
			continue
		}
		m := chapterLineRe.FindStringSubmatch(line)
		if m == nil {
			rest = append(rest, line)
			continue
		}
		if first < 0 {
			first = len(rest)
		}
		at, ok := parseClock(m[1])
		title := strings.TrimSpace(m[2])
		if !ok || title == "" || len(starts) == 0 || (dur > 0 && at > dur) || !nearStart(at, starts) {
			continue
		}
		chapters = append(chapters, chapter{at, title})
	}
	sort.SliceStable(chapters, func(i, j int) bool { return chapters[i].at < chapters[j].at })
	var kept []chapter
	for _, c := range chapters {
		if len(kept) > 0 && c.at-kept[len(kept)-1].at < minChapterGap {
			continue
		}
		kept = append(kept, c)
	}
	if len(kept) > 0 && kept[0].at != 0 {
		kept[0].at = 0
		if len(kept) > 1 && kept[1].at < minChapterGap {
			kept = append(kept[:1], kept[2:]...)
		}
	}
	var out []string
	if len(kept) >= 3 && first >= 0 {
		var block []string
		for _, c := range kept {
			block = append(block, clock(c.at)+" "+c.title)
		}
		out = append(append(append(out, rest[:first]...), block...), rest[first:]...)
	} else {
		out = rest
	}
	// No two empty lines in a row after a removal.
	var clean []string
	for _, l := range out {
		if strings.TrimSpace(l) == "" && len(clean) > 0 && strings.TrimSpace(clean[len(clean)-1]) == "" {
			continue
		}
		clean = append(clean, l)
	}
	return strings.TrimSpace(strings.Join(clean, "\n"))
}
