package youtube

import (
	"strconv"
	"strings"
)

// Helpers to navigate decoded JSON trees (map[string]any / []any) without
// panicking on unexpected shapes. YouTube's InnerTube payloads change often,
// so every lookup is defensive.

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// dig follows a path of map keys (string) and slice indexes (int).
func dig(v any, path ...any) any {
	cur := v
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m := asMap(cur)
			if m == nil {
				return nil
			}
			cur = m[k]
		case int:
			s := asSlice(cur)
			if k < 0 {
				k = len(s) + k
			}
			if k < 0 || k >= len(s) {
				return nil
			}
			cur = s[k]
		default:
			return nil
		}
	}
	return cur
}

// text extracts display text from the formats YouTube uses: a plain string,
// {"simpleText": ...}, {"runs": [{"text": ...}]} or {"content": ...}.
func text(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		if s, ok := t["simpleText"].(string); ok {
			return s
		}
		if runs := asSlice(t["runs"]); runs != nil {
			var b strings.Builder
			for _, r := range runs {
				if s, ok := asMap(r)["text"].(string); ok {
					b.WriteString(s)
				}
			}
			return b.String()
		}
		if s, ok := t["content"].(string); ok {
			return s
		}
	}
	return ""
}

// str is text(dig(v, path...)).
func str(v any, path ...any) string { return text(dig(v, path...)) }

// num reads a JSON number or numeric string.
func num(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return ParseCount(t)
		}
		return n
	}
	return 0
}

func boolean(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true"
	}
	return false
}

// walk visits every map entry depth-first. fn returns false to skip the
// subtree of that value.
func walk(v any, fn func(key string, val any) bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if fn(k, child) {
				walk(child, fn)
			}
		}
	case []any:
		for _, child := range t {
			walk(child, fn)
		}
	}
}

// findFirst returns the first value stored under key (depth-first; map order
// is random, so only use it for keys that occur once).
func findFirst(v any, key string) any {
	var found any
	var rec func(x any) bool
	rec = func(x any) bool {
		switch t := x.(type) {
		case map[string]any:
			if val, ok := t[key]; ok {
				found = val
				return true
			}
			for _, child := range t {
				if rec(child) {
					return true
				}
			}
		case []any:
			for _, child := range t {
				if rec(child) {
					return true
				}
			}
		}
		return false
	}
	rec(v)
	return found
}

// findAll returns every value stored under key, in array order where it matters.
// Matched values are not searched further.
func findAll(v any, key string) []any {
	var out []any
	var rec func(x any)
	rec = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if val, ok := t[key]; ok {
				out = append(out, val)
				return
			}
			for _, child := range t {
				rec(child)
			}
		case []any:
			for _, child := range t {
				rec(child)
			}
		}
	}
	rec(v)
	return out
}

// bestImage returns the URL of the widest image among YouTube image source
// lists: {"thumbnails": [...]}, {"sources": [...]} or a bare slice.
func bestImage(v any) string {
	var list []any
	switch t := v.(type) {
	case []any:
		list = t
	case map[string]any:
		if s := asSlice(t["thumbnails"]); s != nil {
			list = s
		} else if s := asSlice(t["sources"]); s != nil {
			list = s
		} else if img := asMap(t["image"]); img != nil {
			return bestImage(img)
		}
	}
	best, bestW := "", int64(-1)
	for _, it := range list {
		m := asMap(it)
		u, _ := m["url"].(string)
		if u == "" {
			continue
		}
		w := num(m["width"])
		if w > bestW {
			best, bestW = u, w
		}
	}
	return absURL(best)
}

// continuationToken finds the browse/search continuation token inside a
// continuationItemRenderer / continuationItemViewModel.
func continuationToken(v any) string {
	for _, cc := range findAll(v, "continuationCommand") {
		if tok, ok := asMap(cc)["token"].(string); ok && tok != "" {
			return tok
		}
		// continuationItemViewModel nests innertubeCommand.continuationCommand
		if tok := continuationToken(asMap(cc)["innertubeCommand"]); tok != "" {
			return tok
		}
	}
	return ""
}
