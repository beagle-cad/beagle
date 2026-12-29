package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
)

// tool is one MCP tool: its declaration and its handler.
type tool struct {
	name, title, desc string
	readOnly          bool
	props             map[string]any // JSON Schema of each argument
	required          []string
	argType           reflect.Type // the argument struct
	run               func(s *Server, args any) (any, error)
}

// def declares a tool whose arguments decode into A.
func def[A any](name, title, desc string, readOnly bool, props map[string]any, required []string,
	run func(s *Server, a *A) (any, error)) *tool {
	return &tool{name: name, title: title, desc: desc, readOnly: readOnly, props: props, required: required,
		argType: reflect.TypeOf((*A)(nil)).Elem(),
		run:     func(s *Server, a any) (any, error) { return run(s, a.(*A)) }}
}

func (t *tool) declaration() map[string]any {
	req := t.required
	if req == nil {
		req = []string{}
	}
	d := map[string]any{
		"name": t.name, "title": t.title, "description": t.desc,
		"inputSchema": map[string]any{"type": "object", "properties": t.props, "required": req, "additionalProperties": false},
	}
	if t.readOnly {
		d["annotations"] = map[string]any{"readOnlyHint": true}
	} else {
		d["annotations"] = map[string]any{"readOnlyHint": false}
	}
	return d
}

// Schema helpers.
func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func number(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func array(desc string, items map[string]any) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items}
}
func object(props map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}
func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

// toolError is a tool failure: a result with isError, not a protocol
// error.
type toolError struct {
	msg    string
	hint   string
	output []string
	extra  map[string]any
}

func (e *toolError) Error() string { return e.msg }

// imageResult is a result with a PNG beside its text.
type imageResult struct {
	meta any
	png  []byte
}

// call decodes a tool's arguments and runs it.
func (s *Server) call(t *tool, raw json.RawMessage) (result any, rerr *rpcError) {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		raw = json.RawMessage("{}")
	}
	var present map[string]json.RawMessage
	if err := json.Unmarshal(raw, &present); err != nil {
		return nil, &rpcError{codeInvalidParams, "arguments must be an object: " + err.Error()}
	}
	for _, r := range t.required {
		if _, ok := present[r]; !ok {
			return nil, &rpcError{codeInvalidParams, fmt.Sprintf("%s: missing required argument: %s", t.name, r)}
		}
	}
	args := reflect.New(t.argType).Interface()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(args); err != nil {
		return nil, &rpcError{codeInvalidParams, fmt.Sprintf("%s: bad arguments: %s", t.name, strings.TrimPrefix(err.Error(), "json: "))}
	}
	defer func() {
		if p := recover(); p != nil {
			s.logf("%s panicked: %v\n%s", t.name, p, debug.Stack())
			result, rerr = errorResult(&toolError{msg: fmt.Sprintf("internal error: %v", p)}), nil
		}
	}()
	out, err := t.run(s, args)
	if err != nil {
		return errorResult(err), nil
	}
	if img, ok := out.(imageResult); ok {
		return map[string]any{"content": []any{
			map[string]any{"type": "text", "text": marshal(img.meta)},
			map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(img.png), "mimeType": "image/png"},
		}, "isError": false}, nil
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": marshal(out)}}, "isError": false}, nil
}

func errorResult(err error) map[string]any {
	body := map[string]any{"error": err.Error()}
	if te, ok := err.(*toolError); ok {
		if te.hint != "" {
			body["hint"] = te.hint
		}
		if len(te.output) > 0 {
			body["output"] = te.output
		}
		for k, v := range te.extra {
			body[k] = v
		}
	}
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": marshal(body)}}, "isError": true}
}

func marshal(v any) string {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return fmt.Sprintf(`{"error": %q}`, "result not encodable: "+err.Error())
	}
	return string(b)
}

// tools is every tool, in the order tools/list gives them.
var tools []*tool

var toolByName = map[string]*tool{}

func register(ts ...*tool) {
	for _, t := range ts {
		if toolByName[t.name] != nil {
			panic("tool declared twice: " + t.name)
		}
		tools = append(tools, t)
		toolByName[t.name] = t
	}
}

func init() {
	register(guideTool, openTool, saveTool, closeTool, describeTool, renderTool, searchTool, deviceTool, runTool, helpTool,
		addPartTool, connectTool, createBoardTool, placeTool, checkTool, autorouteTool, camTool,
		designRulesTool, netClassTool, setOutlineTool, disconnectTool, renameNetTool, drawingsTool, labelsTool, silkscreenTool)
}

// nearest lists up to five names that start like name (or contain it),
// for a hint.
func nearest(name string, names []string) string {
	l := strings.ToLower(name)
	var pre, sub []string
	for _, n := range names {
		ln := strings.ToLower(n)
		switch {
		case l != "" && strings.HasPrefix(ln, l[:1]) && (strings.HasPrefix(ln, l) || strings.HasPrefix(l, ln)):
			pre = append(pre, n)
		case l != "" && strings.Contains(ln, l):
			sub = append(sub, n)
		}
	}
	sort.Strings(pre)
	sort.Strings(sub)
	all := append(pre, sub...)
	if len(all) == 0 {
		return ""
	}
	if len(all) > 5 {
		all = all[:5]
	}
	return "did you mean: " + strings.Join(all, ", ")
}
