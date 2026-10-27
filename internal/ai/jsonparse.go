package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ErrNoJSON is returned when a model answer contains no JSON object.
var ErrNoJSON = errors.New("ai: no JSON object in model output")

// Typographic quotes that models sometimes use as JSON delimiters.
const (
	bom   = string(rune(0xFEFF))
	ldquo = rune(0x201C)
	rdquo = rune(0x201D)
)

// ExtractJSON finds the outermost JSON object in a model answer and repairs
// the most common LLM mistakes: markdown code fences, prose around the
// object, trailing commas, raw newlines / tabs inside strings, a UTF-8 BOM and
// "smart" quotes used as JSON delimiters. It returns a string that is valid
// JSON or an error.
func ExtractJSON(text string) (string, error) {
	s := strings.TrimSpace(strings.TrimPrefix(text, bom))
	if s == "" {
		return "", ErrNoJSON
	}
	// Prefer the content of a ```json fence when present.
	if f := fencedBlock(s); f != "" {
		if out, err := extractObject(f); err == nil {
			return out, nil
		}
	}
	return extractObject(s)
}

var fenceRe = regexp.MustCompile("(?s)```[a-zA-Z0-9_-]*[ \t]*\r?\n(.*?)```")

func fencedBlock(s string) string {
	m := fenceRe.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// extractObject scans for the first '{' that starts a balanced object and
// returns the repaired object. When the first candidate does not parse it
// tries the next '{'.
func extractObject(s string) (string, error) {
	start := 0
	var lastErr error = ErrNoJSON
	for tries := 0; tries < 8; tries++ {
		i := strings.IndexByte(s[start:], '{')
		if i < 0 {
			break
		}
		i += start
		// First pass: standard quotes only (typographic quotes inside strings
		// are legal JSON). Second pass: treat “ ” as delimiters.
		for _, smart := range []bool{false, true} {
			obj, ok := balancedObject(s[i:], smart)
			if !ok {
				// Unbalanced (truncated) - try to close it.
				obj = closeTruncated(s[i:])
			}
			fixed := repairJSON(obj, smart)
			if json.Valid([]byte(fixed)) {
				return fixed, nil
			}
			if !smart {
				lastErr = fmt.Errorf("ai: invalid JSON object: %w", jsonSyntaxErr(fixed))
			}
		}
		start = i + 1
	}
	return "", lastErr
}

func jsonSyntaxErr(s string) error {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return err
	}
	return errors.New("unknown")
}

// balancedObject returns the prefix of s (which starts with '{') up to the
// matching '}', respecting strings and escapes.
func balancedObject(s string, smart bool) (string, bool) {
	depth := 0
	inStr := false
	esc := false
	for i, r := range s {
		if inStr {
			switch {
			case esc:
				esc = false
			case r == '\\':
				esc = true
			case r == '"' || (smart && r == rdquo):
				inStr = false
			}
			continue
		}
		switch {
		case r == '"' || (smart && r == ldquo):
			inStr = true
		case r == '{' || r == '[':
			depth++
		case r == '}' || r == ']':
			depth--
			if depth == 0 {
				return s[:i+1], true
			}
		}
	}
	return s, false
}

// closeTruncated closes an object that was cut off (e.g. max tokens): it
// closes an open string, drops a dangling key / comma and appends the
// missing brackets.
func closeTruncated(s string) string {
	var stack []byte
	inStr, esc := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	out := s
	if inStr {
		out += `"`
	}
	out = strings.TrimRight(out, " \t\r\n")
	out = strings.TrimSuffix(out, ",")
	if strings.HasSuffix(out, ":") { // dangling key
		out += " null"
	}
	for i := len(stack) - 1; i >= 0; i-- {
		out += string(stack[i])
	}
	return out
}

// repairJSON fixes trailing commas and raw control characters inside strings;
// with smart=true it also accepts typographic quotes as delimiters. It never
// touches escaped content.
func repairJSON(s string, smart bool) string {
	var b strings.Builder
	b.Grow(len(s) + 16)
	inStr, esc := false, false
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if inStr {
			switch {
			case esc:
				esc = false
				b.WriteRune(r)
			case r == '\\':
				esc = true
				b.WriteRune(r)
			case r == '"' || (smart && r == rdquo):
				inStr = false
				b.WriteByte('"')
			case r == '\n':
				b.WriteString(`\n`)
			case r == '\r':
				// drop; \n follows on Windows line endings
			case r == '\t':
				b.WriteString(`\t`)
			case r < 0x20:
				fmt.Fprintf(&b, `\u%04x`, r)
			default:
				b.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '"' || (smart && r == ldquo):
			inStr = true
			b.WriteByte('"')
		case r == ',':
			// Drop a comma followed (after whitespace) by } or ].
			j := i + 1
			for j < len(runes) && (runes[j] == ' ' || runes[j] == '\n' || runes[j] == '\r' || runes[j] == '\t') {
				j++
			}
			if j < len(runes) && (runes[j] == '}' || runes[j] == ']') {
				continue
			}
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// decodeObject extracts and decodes the JSON object of a model answer.
func decodeObject(text string) (map[string]any, error) {
	js, err := ExtractJSON(text)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		return nil, fmt.Errorf("ai: decode JSON: %w", err)
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Lenient getters over a decoded object (models vary in key names / types).
// ---------------------------------------------------------------------------

func normKey(k string) string {
	k = strings.ToLower(k)
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(k)
}

// field returns the first value whose key matches one of keys (case and
// separator insensitive).
func field(m map[string]any, keys ...string) (any, bool) {
	if m == nil {
		return nil, false
	}
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v, true
		}
	}
	for _, k := range keys {
		nk := normKey(k)
		for mk, v := range m {
			if normKey(mk) == nk && v != nil {
				return v, true
			}
		}
	}
	return nil, false
}

func getString(m map[string]any, keys ...string) string {
	v, ok := field(m, keys...)
	if !ok {
		return ""
	}
	return asString(v)
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			if s := asString(x); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		for _, k := range []string{"text", "value", "content", "body"} {
			if s, ok := t[k].(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// getStrings accepts an array of strings, an array of objects (text / tag /
// name / value) or a comma / newline separated string.
func getStrings(m map[string]any, keys ...string) []string {
	v, ok := field(m, keys...)
	if !ok {
		return nil
	}
	return asStrings(v)
}

func asStrings(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			var s string
			if o, ok := x.(map[string]any); ok {
				s = getString(o, "text", "tag", "name", "value", "title", "hashtag", "url")
			} else {
				s = asString(x)
			}
			if s != "" {
				out = append(out, s)
			}
		}
	case string:
		sep := ","
		if strings.Contains(t, "\n") {
			sep = "\n"
		}
		for _, p := range strings.Split(t, sep) {
			if p = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p), "-*•")); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func getObject(m map[string]any, keys ...string) map[string]any {
	v, ok := field(m, keys...)
	if !ok {
		return nil
	}
	o, _ := v.(map[string]any)
	return o
}

func getObjects(m map[string]any, keys ...string) []map[string]any {
	v, ok := field(m, keys...)
	if !ok {
		return nil
	}
	arr, _ := v.([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, x := range arr {
		switch t := x.(type) {
		case map[string]any:
			out = append(out, t)
		case string:
			out = append(out, map[string]any{"text": t})
		}
	}
	return out
}

var numRe = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)

// getFloat accepts a number or a numeric string such as "7.5/10".
func getFloat(m map[string]any, keys ...string) (float64, bool) {
	v, ok := field(m, keys...)
	if !ok {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0, false
		}
		return t, true
	case string:
		n := numRe.FindString(t)
		if n == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.ReplaceAll(n, ",", "."), 64)
		return f, err == nil
	}
	return 0, false
}

func getInt(m map[string]any, keys ...string) (int, bool) {
	f, ok := getFloat(m, keys...)
	if !ok {
		return 0, false
	}
	return int(math.Round(f)), true
}
