package creative

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"kleos/internal/model"
)

// Builtin workflow ids.
const (
	WorkflowTxt2Img   = "txt2img"
	WorkflowImg2Img   = "img2img"
	WorkflowImg2Video = "img2video-svd"
)

//go:embed builtin/*.json
var builtinFS embed.FS

// builtinOrder is the display order of builtin workflows.
var builtinOrder = []string{WorkflowTxt2Img, WorkflowImg2Img, WorkflowImg2Video}

var (
	placeholderRe      = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_.\-]*)\s*\}\}`)
	exactPlaceholderRe = regexp.MustCompile(`^\{\{\s*([A-Za-z_][A-Za-z0-9_.\-]*)\s*\}\}$`)
	workflowIDRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,79}$`)
)

// inputOrder ranks well-known placeholders first in ComfyWorkflow.Inputs.
var inputOrder = map[string]int{
	"prompt": 1, "negative": 2, "image": 3, "last_image": 4, "ckpt": 5,
	"width": 6, "height": 7, "length": 8, "fps": 9, "seed": 10,
	"steps": 11, "cfg": 12, "denoise": 13, "sampler": 14, "scheduler": 15,
}

// numericInputs are placeholders whose string values are coerced to numbers.
var numericInputs = map[string]bool{
	"seed": true, "width": true, "height": true, "steps": true, "cfg": true,
	"denoise": true, "length": true, "frames": true, "fps": true, "batch": true,
	"batch_size": true, "motion": true, "guidance": true, "strength": true, "shift": true,
}

// videoOutputNodes are node classes that write videos / animations.
var videoOutputNodes = map[string]bool{
	"SaveVideo": true, "SaveWEBM": true, "SaveAnimatedWEBP": true, "SaveAnimatedPNG": true,
	"VHS_VideoCombine": true, "CreateVideo": true, "SaveVideoWebm": true,
}

// workflowMeta is the sidecar <id>.meta.json of a template.
type workflowMeta struct {
	Name        string         `json:"name"`
	Kind        string         `json:"kind"`
	Description string         `json:"description,omitempty"`
	Defaults    map[string]any `json:"defaults,omitempty"`
	Source      string         `json:"source,omitempty"`
	CreatedAt   *time.Time     `json:"createdAt,omitempty"`
}

// workflowTemplate is a loaded template.
type workflowTemplate struct {
	Info     model.ComfyWorkflow
	Raw      []byte
	Defaults map[string]any
}

// WorkflowPlaceholders returns the {{placeholders}} of a template, well-known
// names first (prompt, negative, image, ckpt, width, height, seed ...), the
// rest in order of appearance.
func WorkflowPlaceholders(raw []byte) []string {
	seen := map[string]int{}
	var names []string
	for _, m := range placeholderRe.FindAllSubmatch(raw, -1) {
		n := string(m[1])
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = len(names)
		names = append(names, n)
	}
	sort.SliceStable(names, func(i, j int) bool {
		ri, rj := inputOrder[names[i]], inputOrder[names[j]]
		switch {
		case ri > 0 && rj > 0:
			return ri < rj
		case ri > 0:
			return true
		case rj > 0:
			return false
		}
		return seen[names[i]] < seen[names[j]]
	})
	if names == nil {
		names = []string{}
	}
	return names
}

// quoteBarePlaceholders wraps placeholders written outside JSON strings
// (e.g. "seed": {{seed}}) in quotes so the template parses.
func quoteBarePlaceholders(raw []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(raw) + 16)
	inStr, esc := false, false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			out.WriteByte(c)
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
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		// "{{" never occurs outside strings in valid JSON.
		if c == '{' && i+1 < len(raw) && raw[i+1] == '{' {
			if j := bytes.Index(raw[i:], []byte("}}")); j > 0 {
				out.WriteByte('"')
				out.Write(raw[i : i+j+2])
				out.WriteByte('"')
				i += j + 1
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.Bytes()
}

// decodeTemplate parses a template (bare placeholders allowed) into a tree
// with json.Number numbers.
func decodeTemplate(raw []byte) (any, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	if !json.Valid(raw) {
		raw = quoteBarePlaceholders(raw)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid workflow JSON: %w", err)
	}
	return v, nil
}

// FillWorkflow substitutes {{placeholders}} in a template. A string value
// that is exactly one placeholder is replaced by the typed value (numbers stay
// numbers, booleans stay booleans, link arrays stay arrays); placeholders
// inside longer strings are replaced textually. It fails when a placeholder
// has no value.
func FillWorkflow(raw []byte, values map[string]any) ([]byte, error) {
	tree, err := decodeTemplate(raw)
	if err != nil {
		return nil, err
	}
	typed := make(map[string]any, len(values))
	for k, v := range values {
		if _, ok := v.([]byte); ok {
			return nil, fmt.Errorf("input %q is raw bytes; upload it first", k)
		}
		typed[k] = typedValue(k, v)
	}
	missing := map[string]bool{}
	tree = fillValue(tree, typed, missing)
	if len(missing) > 0 {
		names := make([]string, 0, len(missing))
		for n := range missing {
			names = append(names, n)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("missing workflow input(s): %s", strings.Join(names, ", "))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(tree); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func fillValue(v any, values map[string]any, missing map[string]bool) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = fillValue(x, values, missing)
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = fillValue(x, values, missing)
		}
		return t
	case string:
		if !strings.Contains(t, "{{") {
			return t
		}
		if m := exactPlaceholderRe.FindStringSubmatch(t); m != nil {
			if val, ok := values[m[1]]; ok {
				return val
			}
			missing[m[1]] = true
			return t
		}
		return placeholderRe.ReplaceAllStringFunc(t, func(s string) string {
			name := placeholderRe.FindStringSubmatch(s)[1]
			if val, ok := values[name]; ok {
				return textValue(val)
			}
			missing[name] = true
			return s
		})
	}
	return v
}

// typedValue normalises an input value for JSON substitution.
func typedValue(name string, v any) any {
	switch t := v.(type) {
	case string:
		if numericInputs[name] {
			s := strings.TrimSpace(t)
			if _, err := strconv.ParseFloat(s, 64); err == nil && s != "" {
				return json.Number(s)
			}
		}
		return t
	case float32:
		return float64(t)
	}
	return v
}

// textValue renders a value inside a longer string.
func textValue(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(t), 'f', -1, 32)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// parseAPIWorkflow validates an API-format workflow and returns its nodes.
// UI-format exports are rejected with a hint; a /prompt body ({"prompt":{...}})
// is unwrapped.
func parseAPIWorkflow(raw []byte) (map[string]any, error) {
	tree, err := decodeTemplate(raw)
	if err != nil {
		return nil, err
	}
	m, ok := tree.(map[string]any)
	if !ok {
		return nil, errors.New("workflow must be a JSON object of nodes")
	}
	if _, hasNodes := m["nodes"].([]any); hasNodes {
		if _, hasLinks := m["links"]; hasLinks || m["last_node_id"] != nil {
			return nil, errors.New("this is a ComfyUI UI-format workflow; in ComfyUI use Workflow > Export (API) and import that file")
		}
	}
	if p, ok := m["prompt"].(map[string]any); ok && isNode(firstValue(p)) {
		m = p
	}
	if len(m) == 0 {
		return nil, errors.New("workflow has no nodes")
	}
	for id, v := range m {
		if !isNode(v) {
			return nil, fmt.Errorf("entry %q is not an API-format node (needs class_type and inputs)", id)
		}
	}
	return m, nil
}

func firstValue(m map[string]any) any {
	for _, v := range m {
		return v
	}
	return nil
}

func isNode(v any) bool {
	n, ok := v.(map[string]any)
	if !ok {
		return false
	}
	ct, ok := n["class_type"].(string)
	if !ok || ct == "" {
		return false
	}
	if in, exists := n["inputs"]; exists {
		if _, ok := in.(map[string]any); !ok {
			return false
		}
	}
	return true
}

// detectKind returns "video" when the graph has a video output node.
func detectKind(nodes map[string]any) string {
	for _, v := range nodes {
		n, _ := v.(map[string]any)
		ct, _ := n["class_type"].(string)
		if videoOutputNodes[ct] || (strings.Contains(ct, "Video") && (strings.HasPrefix(ct, "Save") || strings.Contains(ct, "Combine"))) {
			return "video"
		}
	}
	return "image"
}

// sortedNodeIDs orders node ids numerically when possible.
func sortedNodeIDs(nodes map[string]any) []string {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, ea := strconv.ParseFloat(ids[i], 64)
		b, eb := strconv.ParseFloat(ids[j], 64)
		if ea == nil && eb == nil && a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
	return ids
}

func isNumberValue(v any) bool {
	switch v.(type) {
	case json.Number, float64:
		return true
	}
	return false
}

// linkSource returns the node id of a [node, slot] link.
func linkSource(v any) (string, bool) {
	a, ok := v.([]any)
	if !ok || len(a) != 2 {
		return "", false
	}
	id, ok := a[0].(string)
	return id, ok
}

// AutoParameterize turns an exported API workflow without placeholders into a
// template: prompt / negative text, seed, checkpoint, size, length, steps,
// cfg, denoise and LoadImage inputs become {{placeholders}}. The original
// values are returned as defaults, so the template still runs unchanged.
func AutoParameterize(nodes map[string]any) map[string]any {
	defaults := map[string]any{}
	// Encoders wired to the negative input of a sampler/guider.
	neg := map[string]bool{}
	for _, v := range nodes {
		n, _ := v.(map[string]any)
		in, _ := n["inputs"].(map[string]any)
		if id, ok := linkSource(in["negative"]); ok {
			neg[id] = true
		}
	}
	assign := func(in map[string]any, key, name string) {
		if _, exists := defaults[name]; !exists {
			defaults[name] = in[key]
		}
		in[key] = "{{" + name + "}}"
	}
	once := map[string]bool{}
	imageN := 0
	for _, id := range sortedNodeIDs(nodes) {
		n, _ := nodes[id].(map[string]any)
		in, _ := n["inputs"].(map[string]any)
		if in == nil {
			continue
		}
		ct, _ := n["class_type"].(string)
		title := ""
		if meta, ok := n["_meta"].(map[string]any); ok {
			title, _ = meta["title"].(string)
		}
		// Reference images.
		if strings.HasPrefix(ct, "LoadImage") {
			if s, ok := in["image"].(string); ok && !strings.Contains(s, "{{") {
				var name string
				switch {
				case strings.Contains(strings.ToLower(title+" "+s), "last") && !once["last_image"]:
					name = "last_image"
				case !once["image"]:
					name = "image"
				default:
					imageN++
					name = "image" + strconv.Itoa(imageN+1)
				}
				once[name] = true
				assign(in, "image", name)
			}
			continue
		}
		for _, key := range []string{"text", "prompt", "text_g", "text_l", "positive_prompt"} {
			if s, ok := in[key].(string); ok && !strings.Contains(s, "{{") {
				if neg[id] {
					assign(in, key, "negative")
				} else {
					assign(in, key, "prompt")
				}
			}
		}
		for _, key := range []string{"seed", "noise_seed"} {
			if isNumberValue(in[key]) {
				assign(in, key, "seed")
			}
		}
		if strings.Contains(ct, "CheckpointLoader") && !once["ckpt"] {
			if s, ok := in["ckpt_name"].(string); ok && s != "" {
				assign(in, "ckpt_name", "ckpt")
				once["ckpt"] = true
			}
		}
		if !once["size"] && isNumberValue(in["width"]) && isNumberValue(in["height"]) {
			assign(in, "width", "width")
			assign(in, "height", "height")
			once["size"] = true
		}
		for _, p := range [][2]string{{"length", "length"}, {"video_frames", "length"}, {"steps", "steps"}, {"cfg", "cfg"}, {"denoise", "denoise"}} {
			if !once[p[1]] && isNumberValue(in[p[0]]) {
				assign(in, p[0], p[1])
				once[p[1]] = true
			}
		}
	}
	return defaults
}

// ---------------------------------------------------------------------------
// Storage
// ---------------------------------------------------------------------------

func loadBuiltin(id string) (workflowTemplate, error) {
	raw, err := builtinFS.ReadFile("builtin/" + id + ".json")
	if err != nil {
		return workflowTemplate{}, fmt.Errorf("%w: workflow %q", ErrNotFound, id)
	}
	var meta workflowMeta
	if mb, err := builtinFS.ReadFile("builtin/" + id + ".meta.json"); err == nil {
		if err := json.Unmarshal(mb, &meta); err != nil {
			return workflowTemplate{}, fmt.Errorf("creative: builtin %s meta: %w", id, err)
		}
	}
	return workflowTemplate{
		Info: model.ComfyWorkflow{
			ID:          id,
			Name:        firstNonEmpty(meta.Name, id),
			Kind:        firstNonEmpty(meta.Kind, "image"),
			Description: meta.Description,
			Inputs:      WorkflowPlaceholders(raw),
			File:        "builtin/" + id + ".json",
			Builtin:     true,
		},
		Raw:      raw,
		Defaults: meta.Defaults,
	}, nil
}

func isBuiltin(id string) bool {
	_, err := fs.Stat(builtinFS, "builtin/"+id+".json")
	return err == nil
}

// loadUserWorkflow reads <dir>/<id>.json and its optional sidecar meta.
func loadUserWorkflow(dir, id string) (workflowTemplate, error) {
	if dir == "" || !workflowIDRe.MatchString(id) {
		return workflowTemplate{}, fmt.Errorf("%w: workflow %q", ErrNotFound, id)
	}
	file := id + ".json"
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return workflowTemplate{}, fmt.Errorf("%w: workflow %q", ErrNotFound, id)
		}
		return workflowTemplate{}, fmt.Errorf("creative: read workflow: %w", err)
	}
	var meta workflowMeta
	if mb, err := os.ReadFile(filepath.Join(dir, id+".meta.json")); err == nil {
		_ = json.Unmarshal(mb, &meta) // a broken sidecar only loses name/defaults
	}
	kind := meta.Kind
	if kind != "image" && kind != "video" {
		kind = "image"
		if nodes, err := parseAPIWorkflow(raw); err == nil {
			kind = detectKind(nodes)
		}
	}
	return workflowTemplate{
		Info: model.ComfyWorkflow{
			ID:          id,
			Name:        firstNonEmpty(meta.Name, id),
			Kind:        kind,
			Description: meta.Description,
			Inputs:      WorkflowPlaceholders(raw),
			File:        file,
		},
		Raw:      raw,
		Defaults: meta.Defaults,
	}, nil
}

// workflow loads a builtin or user template.
func (s *Service) workflow(id string) (workflowTemplate, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = WorkflowTxt2Img
	}
	if isBuiltin(id) {
		return loadBuiltin(id)
	}
	return loadUserWorkflow(s.conf().WorkflowsDir, id)
}

// ComfyWorkflows lists stored workflow templates.
func (s *Service) ComfyWorkflows() []model.ComfyWorkflow {
	out := []model.ComfyWorkflow{}
	for _, id := range builtinOrder {
		if t, err := loadBuiltin(id); err == nil {
			out = append(out, t.Info)
		}
	}
	dir := s.conf().WorkflowsDir
	if dir == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	var user []model.ComfyWorkflow
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".meta.json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if isBuiltin(id) {
			continue
		}
		if t, err := loadUserWorkflow(dir, id); err == nil {
			user = append(user, t.Info)
		}
	}
	sort.Slice(user, func(i, j int) bool { return strings.ToLower(user[i].Name) < strings.ToLower(user[j].Name) })
	return append(out, user...)
}

// ComfyWorkflow returns one template (builtin or user).
func (s *Service) ComfyWorkflow(id string) (model.ComfyWorkflow, error) {
	t, err := s.workflow(id)
	return t.Info, err
}

// WorkflowDefaults returns the default input values of a template.
func (s *Service) WorkflowDefaults(id string) (map[string]any, error) {
	t, err := s.workflow(id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(t.Defaults))
	for k, v := range t.Defaults {
		out[k] = v
	}
	return out, nil
}

// SaveWorkflow stores an API-format workflow JSON with {{placeholders}}.
//
// raw may also be a plain ComfyUI "Export (API)" file without placeholders
// (for example a MiniMax / Wan image-to-video graph): it is then
// auto-parameterized (see AutoParameterize) and the original values are kept
// as defaults. Saving under an existing user workflow name replaces it.
// kind is "image", "video" or empty (detected from the output nodes).
func (s *Service) SaveWorkflow(name, kind, description string, raw []byte) (model.ComfyWorkflow, error) {
	dir := s.conf().WorkflowsDir
	if dir == "" {
		return model.ComfyWorkflow{}, errors.New("creative: workflows dir not configured")
	}
	nodes, err := parseAPIWorkflow(raw)
	if err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: %w", err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Workflow " + time.Now().Format("2006-01-02 15:04")
	}
	var defaults map[string]any
	if len(WorkflowPlaceholders(raw)) == 0 {
		defaults = AutoParameterize(nodes)
	}
	switch kind = strings.ToLower(strings.TrimSpace(kind)); kind {
	case "image", "video":
	case "":
		kind = detectKind(nodes)
	default:
		return model.ComfyWorkflow{}, fmt.Errorf("creative: kind must be image or video, got %q", kind)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(nodes); err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: encode workflow: %w", err)
	}
	id := slugify(name)
	if isBuiltin(id) {
		id += "-custom"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: create workflows dir: %w", err)
	}
	now := time.Now().UTC()
	meta := workflowMeta{Name: name, Kind: kind, Description: strings.TrimSpace(description), Defaults: defaults, CreatedAt: &now}
	// Keep defaults of a previous version when the new upload has placeholders.
	if defaults == nil {
		if old, err := loadUserWorkflow(dir, id); err == nil {
			meta.Defaults = filterDefaults(old.Defaults, WorkflowPlaceholders(buf.Bytes()))
		}
	}
	mb, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: encode workflow meta: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, id+".json"), buf.Bytes()); err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: save workflow: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, id+".meta.json"), mb); err != nil {
		return model.ComfyWorkflow{}, fmt.Errorf("creative: save workflow meta: %w", err)
	}
	t, err := loadUserWorkflow(dir, id)
	if err != nil {
		return model.ComfyWorkflow{}, err
	}
	return t.Info, nil
}

func filterDefaults(defaults map[string]any, inputs []string) map[string]any {
	if len(defaults) == 0 {
		return nil
	}
	keep := map[string]any{}
	for _, in := range inputs {
		if v, ok := defaults[in]; ok {
			keep[in] = v
		}
	}
	if len(keep) == 0 {
		return nil
	}
	return keep
}

// DeleteWorkflow removes a user workflow.
func (s *Service) DeleteWorkflow(id string) error {
	id = strings.TrimSpace(id)
	if isBuiltin(id) {
		return ErrBuiltin
	}
	dir := s.conf().WorkflowsDir
	if dir == "" || !workflowIDRe.MatchString(id) {
		return fmt.Errorf("%w: workflow %q", ErrNotFound, id)
	}
	err := os.Remove(filepath.Join(dir, id+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: workflow %q", ErrNotFound, id)
	}
	if err != nil {
		return fmt.Errorf("creative: delete workflow: %w", err)
	}
	if err := os.Remove(filepath.Join(dir, id+".meta.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("creative: delete workflow meta: %w", err)
	}
	return nil
}

// slugify makes a file-safe workflow id from a display name.
func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if b.Len() >= 60 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "workflow-" + randomID(3)
	}
	return id
}
