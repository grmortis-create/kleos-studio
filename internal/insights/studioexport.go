package insights

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kleos/internal/model"
)

// ErrNoStayed: the file is not a Studio content export with the needed column.
var ErrNoStayed = errors.New(`this file has no "Stayed to watch" column - open the table with the link in ViewForge, then export it as .csv`)

const studioExportMax = 20 << 20

var videoIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// ParseStudioExport reads "Stayed to watch" from a YouTube Studio export: the
// .zip that Studio downloads, or the "Table data.csv" in it. The channel total
// has the id "Total".
func ParseStudioExport(data []byte, at time.Time) ([]model.StudioStat, error) {
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return parseStudioTable(data, at)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNoStayed
	}
	for _, f := range z.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, studioExportMax))
		r.Close()
		if err != nil {
			return nil, err
		}
		if out, err := parseStudioTable(b, at); err == nil {
			return out, nil
		}
	}
	return nil, ErrNoStayed
}

func parseStudioTable(data []byte, at time.Time) ([]model.StudioStat, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	recs, err := r.ReadAll()
	if err != nil || len(recs) < 2 {
		return nil, ErrNoStayed
	}
	col := -1
	for i, h := range recs[0] {
		h = strings.ToLower(h)
		// Studio used the second name before.
		if strings.Contains(h, "stayed to watch") || strings.Contains(h, "viewed (vs. swiped away)") {
			col = i
		}
	}
	if col < 0 {
		return nil, ErrNoStayed
	}
	out := []model.StudioStat{}
	for _, rec := range recs[1:] {
		if len(rec) <= col {
			continue
		}
		// Studio writes a space before an id that starts with "-".
		id := strings.TrimSpace(rec[0])
		if id != "Total" && !videoIDRe.MatchString(id) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(rec[col]), "%"), 64)
		if err != nil || v < 0 || v > 100 {
			continue // empty: not a Short, or no data yet
		}
		out = append(out, model.StudioStat{ID: id, Stayed: v, At: at})
	}
	if len(out) == 0 {
		return nil, ErrNoStayed
	}
	return out, nil
}
