package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// FuzzMCPParityTools fuzzes JSON-RPC argument decoding and input validation
// across the 4 CLI-parity MCP tools (pipeline_triage_classify, pipeline_queue,
// pipeline_pr_comments with an offline stub runner, and pipeline_metrics_audit)
// to guarantee that malformed, oversized, or adversarial inputs never panic
// the MCP server and always emit valid JSON-RPC 2.0 responses.
func FuzzMCPParityTools(f *testing.F) {
	f.Add(uint8(0), "fix auth bug", "internal/auth.go,README.md", ".", `{"text":"add health endpoint"}`)
	f.Add(uint8(0), "bad\x00nul", "a,b,c", "../outside", `{"paths":[1,2,3],"labels":true}`)
	f.Add(uint8(1), "TASK-1", "Implement parity", ".", `{"action":"list"}`)
	f.Add(uint8(1), "BAD\nID\x7f", "Title\x00nul", "..", `{"action":"add","id":"T-1","title":"X","max_attempts":-1,"claim":"true"}`)
	f.Add(uint8(2), "42", "500", ".", `{"pr":-1,"max_body_chars":99999}`)
	f.Add(uint8(3), "", "", ".", `{"dir":"../../etc"}`)
	f.Add(uint8(4), "", "", "", `not-valid-json`)
	f.Add(uint8(4), "", "", "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pipeline_queue","arguments":{"action":"next","claim":"yes"}}}`)

	root := f.TempDir()

	f.Fuzz(func(t *testing.T, mode uint8, s1, s2, dir, rawJSON string) {
		s := NewServer(root)
		// Always stub prRunner so fuzzing stays 100% offline and never invokes external binaries.
		s.prRunner = func(ctx context.Context, runDir, name string, args ...string) ([]byte, error) {
			return []byte(`{"number":1,"title":"fuzz","url":"https://github.com/org/repo/pull/1","comments":[],"reviews":[],"statusCheckRollup":[]}`), nil
		}

		var line []byte
		switch mode % 5 {
		case 0:
			// pipeline_triage_classify with fuzzed text, paths CSV, labels, dir
			req := map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params": map[string]any{
					"name": "pipeline_triage_classify",
					"arguments": map[string]any{
						"text":   s1,
						"paths":  s2,
						"labels": s1,
						"dir":    dir,
					},
				},
			}
			line, _ = json.Marshal(req)
		case 1:
			// pipeline_queue with fuzzed action/id/title/reason/dir
			actions := []string{"add", "next", "done", "fail", "list", s1}
			act := actions[int(mode)%len(actions)]
			req := map[string]any{
				"jsonrpc": "2.0",
				"id":      2,
				"method":  "tools/call",
				"params": map[string]any{
					"name": "pipeline_queue",
					"arguments": map[string]any{
						"action": act,
						"id":     s1,
						"title":  s2,
						"reason": s2,
						"dir":    dir,
					},
				},
			}
			line, _ = json.Marshal(req)
		case 2:
			// pipeline_pr_comments with fuzzed dir and raw arguments
			req := map[string]any{
				"jsonrpc": "2.0",
				"id":      3,
				"method":  "tools/call",
				"params": map[string]any{
					"name": "pipeline_pr_comments",
					"arguments": map[string]any{
						"pr":             s1,
						"max_body_chars": s2,
						"dir":            dir,
					},
				},
			}
			line, _ = json.Marshal(req)
		case 3:
			// pipeline_metrics_audit with fuzzed dir
			req := map[string]any{
				"jsonrpc": "2.0",
				"id":      4,
				"method":  "tools/call",
				"params": map[string]any{
					"name": "pipeline_metrics_audit",
					"arguments": map[string]any{
						"dir": dir,
					},
				},
			}
			line, _ = json.Marshal(req)
		default:
			// Raw JSON-RPC line or raw arguments payload
			if len(rawJSON) > 64*1024 {
				rawJSON = rawJSON[:64*1024]
			}
			line = []byte(rawJSON)
		}

		out := &bytes.Buffer{}
		errOut := &bytes.Buffer{}
		_ = s.ServeStream(bytes.NewReader(append(line, '\n')), out, errOut)

		// Clean up .pipeline-state between iterations so fuzz runs stay bounded on disk.
		_ = os.RemoveAll(filepath.Join(root, ".pipeline-state"))

		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			respLine := bytes.TrimSpace(scanner.Bytes())
			if len(respLine) == 0 {
				continue
			}
			var resp map[string]any
			if err := json.Unmarshal(respLine, &resp); err != nil {
				t.Fatalf("emitted non-JSON response %q: %v", string(respLine), err)
			}
			if resp["jsonrpc"] != "2.0" {
				t.Fatalf("emitted response missing jsonrpc=2.0: %v", resp)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatalf("scanner error: %v", err)
		}
	})
}
