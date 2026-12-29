// Package mcp is Beagle's MCP server (docs/mcp.md): Eagle drawings edited
// by an AI agent through editor commands, over JSON-RPC on stdin and
// stdout, without a window.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// The protocol versions answered as asked; others get defaultVersion.
var knownVersions = map[string]bool{"2025-11-25": true, "2025-06-18": true, "2025-03-26": true, "2024-11-05": true}

const defaultVersion = "2025-06-18"

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

var nullID = json.RawMessage("null")

// Serve answers requests from in on out, one at a time, until in ends.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	w := bufio.NewWriter(out)
	send := func(resp response) error {
		resp.JSONRPC = "2.0"
		b, err := json.Marshal(resp)
		if err != nil {
			b, _ = json.Marshal(response{JSONRPC: "2.0", ID: resp.ID, Error: &rpcError{-32603, "reply not encodable: " + err.Error()}})
		}
		w.Write(b)
		w.WriteByte('\n')
		return w.Flush()
	}
	defer s.shutdown()
	for {
		line, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if resp, reply := s.handleLine(bytes.TrimSpace(line)); reply {
				if werr := send(resp); werr != nil {
					return werr
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// handleLine answers one message; reply is false for notifications.
func (s *Server) handleLine(line []byte) (resp response, reply bool) {
	if line[0] == '[' {
		return response{ID: nullID, Error: &rpcError{codeInvalidRequest, "batches are not supported"}}, true
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		var probe any
		if json.Unmarshal(line, &probe) == nil {
			return response{ID: nullID, Error: &rpcError{codeInvalidRequest, "not a request: " + err.Error()}}, true
		}
		return response{ID: nullID, Error: &rpcError{codeParse, "parse error: " + err.Error()}}, true
	}
	notification := req.ID == nil
	if req.Method == "" {
		if notification {
			return response{}, false
		}
		return response{ID: req.ID, Error: &rpcError{codeInvalidRequest, "no method"}}, true
	}
	result, rerr := s.dispatch(req)
	if notification {
		return response{}, false
	}
	if rerr != nil {
		return response{ID: req.ID, Error: rerr}, true
	}
	return response{ID: req.ID, Result: result}, true
}

func (s *Server) dispatch(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		v := defaultVersion
		if knownVersions[p.ProtocolVersion] {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "beagle", "version": s.opt.Version},
			"instructions":    instructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		var list []map[string]any
		for _, t := range tools {
			list = append(list, t.declaration())
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{codeInvalidParams, "bad params: " + err.Error()}
		}
		t := toolByName[p.Name]
		if t == nil {
			return nil, &rpcError{codeInvalidParams, fmt.Sprintf("unknown tool: %s", p.Name)}
		}
		return s.call(t, p.Arguments)
	}
	if len(req.Method) > 14 && req.Method[:14] == "notifications/" {
		return map[string]any{}, nil // sent with an id: an empty result
	}
	return nil, &rpcError{codeNoMethod, "Method not found: " + req.Method}
}
