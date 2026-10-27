package ai

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantKey string // key that must decode
		wantVal any
		wantErr bool
	}{
		{name: "plain", in: `{"a":1}`, wantKey: "a", wantVal: 1.0},
		{name: "fenced", in: "Here you go:\n```json\n{\"a\": \"x\"}\n```\nEnjoy", wantKey: "a", wantVal: "x"},
		{name: "fence without language", in: "```\n{\"a\": 2}\n```", wantKey: "a", wantVal: 2.0},
		{name: "prose around", in: `Sure! {"a": "b"} Hope it helps.`, wantKey: "a", wantVal: "b"},
		{name: "trailing commas", in: `{"a": [1, 2, 3,], "b": {"c": 1,},}`, wantKey: "a"},
		{name: "raw newline in string", in: "{\"d\": \"line1\nline2\tx\"}", wantKey: "d", wantVal: "line1\nline2\tx"},
		{name: "windows newline in string", in: "{\"d\": \"a\r\nb\"}", wantKey: "d", wantVal: "a\nb"},
		{name: "braces inside strings", in: `{"t": "use {curly} and ] brackets", "n": 1}`, wantKey: "t", wantVal: "use {curly} and ] brackets"},
		{name: "escaped quotes", in: `{"t": "she said \"hi\""}`, wantKey: "t", wantVal: `she said "hi"`},
		{name: "greek with typographic quotes inside", in: `{"title": "Το “μυστικό” της γιαγιάς"}`, wantKey: "title", wantVal: "Το “μυστικό” της γιαγιάς"},
		{name: "smart quotes as delimiters", in: `{“a”: “b”}`, wantKey: "a", wantVal: "b"},
		{name: "bom", in: bom + `{"a":1}`, wantKey: "a", wantVal: 1.0},
		{name: "truncated object", in: `{"tags": ["a", "b"`, wantKey: "tags"},
		{name: "truncated string", in: `{"description": "Μια ωραία συνταγή`, wantKey: "description", wantVal: "Μια ωραία συνταγή"},
		{name: "skips broken first candidate", in: `{oops} then {"a": 3}`, wantKey: "a", wantVal: 3.0},
		{name: "no json", in: "I cannot help with that.", wantErr: true},
		{name: "empty", in: "   ", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ExtractJSON(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got %q", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("ExtractJSON: %v", err)
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(out), &m); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, out)
			}
			v, ok := m[tc.wantKey]
			if !ok {
				t.Fatalf("key %q missing in %s", tc.wantKey, out)
			}
			if tc.wantVal != nil && v != tc.wantVal {
				t.Fatalf("key %q = %#v, want %#v", tc.wantKey, v, tc.wantVal)
			}
		})
	}
}

func TestExtractJSONNoJSONError(t *testing.T) {
	_, err := ExtractJSON("no braces here")
	if !errors.Is(err, ErrNoJSON) {
		t.Fatalf("want ErrNoJSON, got %v", err)
	}
}

func TestLenientGetters(t *testing.T) {
	m, err := decodeObject(`{"Titles": ["a", {"text": "b"}], "tags": "x, y ,z", "AI_Score": "7.5/10", "n": 3, "obj": {"k": "v"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := getStrings(m, "titles"); len(got) != 2 || got[1] != "b" {
		t.Fatalf("titles = %v", got)
	}
	if got := getStrings(m, "tags"); len(got) != 3 || got[2] != "z" {
		t.Fatalf("tags = %v", got)
	}
	if f, ok := getFloat(m, "aiScore"); !ok || f != 7.5 {
		t.Fatalf("aiScore = %v %v", f, ok)
	}
	if n, ok := getInt(m, "n"); !ok || n != 3 {
		t.Fatalf("n = %v", n)
	}
	if o := getObject(m, "obj"); o == nil || getString(o, "k") != "v" {
		t.Fatalf("obj = %v", o)
	}
	if getString(m, "missing") != "" {
		t.Fatal("missing key should be empty")
	}
}
