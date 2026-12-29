package insights

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

const studioCSV = "Content,Video title,Video publish time,Duration,Views,Stayed to watch (%)\n" +
	"Total,,,,1000,60.5\n" +
	" -TestShort1,\"Cats, “Test” 🐾\",\"Dec 23, 2026\",22,700,75.25\n" +
	"LongVideo01,Long video,\"Dec 1, 2026\",900,10,\n"

func TestParseStudioExport(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range [][2]string{{"Chart data.csv", "Date,Content,Views\n2026-12-01, -TestShort1,5\n"}, {"Table data.csv", studioCSV}} {
		w, _ := z.Create(f[0])
		_, _ = w.Write([]byte(f[1]))
	}
	_ = z.Close()
	for name, data := range map[string][]byte{"zip": buf.Bytes(), "csv": []byte("\xef\xbb\xbf" + studioCSV)} {
		got, err := ParseStudioExport(data, time.Now())
		if err != nil || len(got) != 2 {
			t.Fatalf("%s: %v %+v", name, err, got)
		}
		if got[0].ID != "Total" || got[0].Stayed != 60.5 || got[1].ID != "-TestShort1" || got[1].Stayed != 75.25 {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	for _, bad := range []string{"", "a,b\n1,2\n", "PK\x03\x04broken"} {
		if _, err := ParseStudioExport([]byte(bad), time.Now()); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
