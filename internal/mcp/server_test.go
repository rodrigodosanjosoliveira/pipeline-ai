package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runRPC(t *testing.T, s *Server, req string) map[string]any {
	t.Helper()
	in := bytes.NewBufferString(req + "\n")
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	if err := s.ServeStream(in, out, errOut); err != nil && err != io.EOF {
		t.Fatalf("ServeStream failed: %v", err)
	}

	scanner := bufio.NewScanner(out)
	if !scanner.Scan() {
		t.Fatalf("no response emitted on stdout")
	}

	var res map[string]any
	if err := json.Unmarshal(scanner.Bytes(), &res); err != nil {
		t.Fatalf("response is not valid JSON: %v, raw: %s", err, scanner.Text())
	}
	return res
}

func TestMCPInitializeAndPing(t *testing.T) {
	s := NewServer(".")

	// 1. Initialize
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0"}}}`
	res := runRPC(t, s, initReq)

	if res["jsonrpc"] != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %v", res["jsonrpc"])
	}
	if res["id"] != float64(1) {
		t.Errorf("expected id 1, got %v", res["id"])
	}

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing or invalid result field: %v", res)
	}
	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("unexpected protocolVersion: %v", result["protocolVersion"])
	}

	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok || serverInfo["name"] != "pipeline-ai" {
		t.Errorf("invalid serverInfo: %v", serverInfo)
	}
	if serverInfo["version"] != "v0.16.0" {
		t.Errorf("serverInfo[\"version\"] = %v, want %q", serverInfo["version"], "v0.16.0")
	}

	// 2. Ping
	pingReq := `{"jsonrpc":"2.0","id":2,"method":"ping","params":{}}`
	res = runRPC(t, s, pingReq)
	if res["id"] != float64(2) {
		t.Errorf("expected id 2 for ping, got %v", res["id"])
	}
}

func TestMCPToolsList(t *testing.T) {
	s := NewServer(".")

	req := `{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/list: %v", res)
	}

	tools, ok := result["tools"].([]any)
	if !ok || len(tools) < 2 {
		t.Fatalf("expected at least 2 tools in tools/list, got: %v", tools)
	}

	hasDoctor := false
	hasValidate := false
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if tool["name"] == "pipeline_doctor" {
			hasDoctor = true
		}
		if tool["name"] == "pipeline_validate" {
			hasValidate = true
		}
	}

	if !hasDoctor {
		t.Errorf("tool 'pipeline_doctor' not found in tools/list")
	}
	if !hasValidate {
		t.Errorf("tool 'pipeline_validate' not found in tools/list")
	}
}

func TestMCPToolsCallDoctor(t *testing.T) {
	s := NewServer("../..") // project root

	req := `{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"pipeline_doctor","arguments":{"dir":"."}}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/call: %v", res)
	}

	content, ok := result["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("empty content in tools/call: %v", result)
	}

	first, ok := content[0].(map[string]any)
	if !ok || first["type"] != "text" {
		t.Fatalf("invalid content format: %v", content)
	}

	text, ok := first["text"].(string)
	if !ok || !strings.Contains(text, "Go Runtime") {
		t.Errorf("doctor output text missing expected diagnostic: %s", text)
	}
}

func TestMCPToolsCallValidate(t *testing.T) {
	s := NewServer("../..")

	// 1. Call without report_path parameter
	reqMissing := `{"jsonrpc":"2.0","id":30,"method":"tools/call","params":{"name":"pipeline_validate","arguments":{}}}`
	res := runRPC(t, s, reqMissing)
	result, _ := res["result"].(map[string]any)
	if result["isError"] != true {
		t.Errorf("expected isError true when report_path is missing")
	}

	// 2. Call on a valid report
	reqValid := `{"jsonrpc":"2.0","id":31,"method":"tools/call","params":{"name":"pipeline_validate","arguments":{"report_path":"docs-ai/deliveries/DEL-001/report.md","no_git":true}}}`
	res = runRPC(t, s, reqValid)
	result, _ = res["result"].(map[string]any)
	if result["isError"] == true {
		t.Errorf("expected isError false for DEL-001 report.md")
	}
}

func TestMCPResources(t *testing.T) {
	s := NewServer("../..")

	// 1. resources/list
	reqList := `{"jsonrpc":"2.0","id":40,"method":"resources/list","params":{}}`
	res := runRPC(t, s, reqList)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in resources/list: %v", res)
	}

	resources, ok := result["resources"].([]any)
	if !ok || len(resources) < 3 {
		t.Fatalf("expected at least 3 resources, got: %v", resources)
	}

	// 2. resources/read pipeline://invariants
	reqRead := `{"jsonrpc":"2.0","id":41,"method":"resources/read","params":{"uri":"pipeline://invariants"}}`
	res = runRPC(t, s, reqRead)
	result, ok = res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in resources/read: %v", res)
	}
	contents, ok := result["contents"].([]any)
	if !ok || len(contents) == 0 {
		t.Fatalf("empty contents in resources/read: %v", result)
	}
	first, _ := contents[0].(map[string]any)
	if text, ok := first["text"].(string); !ok || len(text) == 0 {
		t.Errorf("empty or invalid text for pipeline://invariants")
	}

	// 3. resources/read pipeline://active-delivery
	reqActive := `{"jsonrpc":"2.0","id":42,"method":"resources/read","params":{"uri":"pipeline://active-delivery"}}`
	res = runRPC(t, s, reqActive)
	result, _ = res["result"].(map[string]any)
	contents, _ = result["contents"].([]any)
	if len(contents) == 0 {
		t.Fatalf("empty contents for pipeline://active-delivery")
	}
	firstActive, _ := contents[0].(map[string]any)
	if activeText, _ := firstActive["text"].(string); !strings.Contains(activeText, "# Delivery Index") {
		t.Errorf("expected '# Delivery Index' header in pipeline://active-delivery, got: %s", activeText)
	}
}

func TestMCPResourceInvariantsFallback(t *testing.T) {
	t.Run("prefers 01-GLOBAL-INVARIANTS.md over legacy filename", func(t *testing.T) {
		tmpDir := t.TempDir()
		docsDir := filepath.Join(tmpDir, "docs-ai")
		if err := os.MkdirAll(docsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(docsDir, "01-GLOBAL-INVARIANTS.md"), []byte("# Global Invariants"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(docsDir, "01-INVARIANTES-GLOBAIS.md"), []byte("# Legacy Invariants"), 0o644); err != nil {
			t.Fatal(err)
		}

		s := NewServer(tmpDir)
		res := runRPC(t, s, `{"jsonrpc":"2.0","id":43,"method":"resources/read","params":{"uri":"pipeline://invariants"}}`)
		result := res["result"].(map[string]any)
		contents := result["contents"].([]any)
		text := contents[0].(map[string]any)["text"].(string)
		if text != "# Global Invariants" {
			t.Errorf("got %q, want %q", text, "# Global Invariants")
		}
	})

	t.Run("falls back to legacy 01-INVARIANTES-GLOBAIS.md", func(t *testing.T) {
		tmpDir := t.TempDir()
		docsDir := filepath.Join(tmpDir, "docs-ai")
		if err := os.MkdirAll(docsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(docsDir, "01-INVARIANTES-GLOBAIS.md"), []byte("# Legacy Invariants"), 0o644); err != nil {
			t.Fatal(err)
		}

		s := NewServer(tmpDir)
		res := runRPC(t, s, `{"jsonrpc":"2.0","id":44,"method":"resources/read","params":{"uri":"pipeline://invariants"}}`)
		result := res["result"].(map[string]any)
		contents := result["contents"].([]any)
		text := contents[0].(map[string]any)["text"].(string)
		if text != "# Legacy Invariants" {
			t.Errorf("got %q, want %q", text, "# Legacy Invariants")
		}
	})
}

func TestMCPScaffoldDelivery(t *testing.T) {
	tmpDir := t.TempDir()

	// Set up basic docs-ai/deliveries/INDEX.md structure
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatal(err)
	}
	initialIndex := "# Delivery Index\n\n| ID | Task | Title | Type | Date | Status |\n|---|---|---|---|---|---|\n| — | — | no delivery registered | — | — | — |\n\n<!--\n| DEL-001 | TASK-42 | Example | feat | 2026-09-17 | merged |\n-->"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(initialIndex), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	// Invoke pipeline_scaffold_delivery
	req := `{"jsonrpc":"2.0","id":50,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"New Test Feature","type":"feat"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in pipeline_scaffold_delivery: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery returned error: %v", result)
	}

	// Verify DEL-001 was created while ignoring the HTML comment
	expectedReport := filepath.Join(delivDir, "DEL-001", "report.md")
	content, err := os.ReadFile(expectedReport)
	if err != nil {
		t.Fatalf("report.md was not created at %s: %v", expectedReport, err)
	}
	reportStr := string(content)
	if !strings.Contains(reportStr, "delivery_id: DEL-001") {
		t.Errorf("report.md missing delivery_id: DEL-001, got: %s", reportStr)
	}
	if !strings.Contains(reportStr, "New Test Feature") {
		t.Errorf("report.md missing provided title")
	}
	for _, wantSection := range []string{"# Context", "# Scope", "**Out of scope:**", "# Implementation", "# Tests", "# Code Review", "# Final Checklist"} {
		if !strings.Contains(reportStr, wantSection) {
			t.Errorf("report.md missing canonical English section/marker %q", wantSection)
		}
	}

	// Verify INDEX.md was updated with DEL-001 at the top and removed the placeholder row
	indexBytes, err := os.ReadFile(filepath.Join(delivDir, "INDEX.md"))
	if err != nil {
		t.Fatal(err)
	}
	indexStr := string(indexBytes)
	if !strings.Contains(indexStr, "DEL-001") {
		t.Errorf("INDEX.md missing new delivery DEL-001")
	}
	if strings.Contains(indexStr, "no delivery registered") {
		t.Errorf("INDEX.md still contains placeholder row 'no delivery registered'")
	}
}

func TestMCPSyncSkills(t *testing.T) {
	tmpDir := t.TempDir()
	// Create .agents directory beforehand to simulate an existing project
	if err := os.MkdirAll(filepath.Join(tmpDir, ".agents"), 0755); err != nil {
		t.Fatal(err)
	}
	s := NewServer(tmpDir)

	req := `{"jsonrpc":"2.0","id":60,"method":"tools/call","params":{"name":"pipeline_sync_skills","arguments":{"dir":"."}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in pipeline_sync_skills: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_sync_skills returned unexpected error: %v", result)
	}

	// Verify .agents/skills was populated
	skillsDir := filepath.Join(tmpDir, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil || len(entries) < 10 {
		t.Errorf("expected synced skills in %s, got %d entries", skillsDir, len(entries))
	}
}

func TestScaffoldDeliveryCustomPaths(t *testing.T) {
	tmpDir := t.TempDir()

	customDeliveriesDir := "custom-docs/deliveries"
	customIndexFile := "custom-docs/deliveries/INDEX.md"

	cfgBody := fmt.Sprintf(`{
  "version": 1,
  "project_type": "desktop",
  "protected_paths": ["internal/"],
  "deliveries_dir": %q,
  "index_file": %q
}`, customDeliveriesDir, customIndexFile)

	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgBody), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	customDir := filepath.Join(tmpDir, filepath.FromSlash(customDeliveriesDir))
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatalf("mkdir customDir: %v", err)
	}

	// Also verify legacy Portuguese placeholder row is removed for backward compatibility
	initialIndex := "# Delivery Index\n\n| ID | Task | Title | Type | Date | Status |\n|---|---|---|---|---|---|\n| — | — | nenhuma delivery registrada | — | — | — |\n"
	if err := os.WriteFile(filepath.Join(tmpDir, filepath.FromSlash(customIndexFile)), []byte(initialIndex), 0o644); err != nil {
		t.Fatalf("write custom index: %v", err)
	}

	deliveryID, reportPath, err := ScaffoldDelivery(tmpDir, "Custom Delivery Title", "feat", "TASK-001")
	if err != nil {
		t.Fatalf("ScaffoldDelivery failed: %v", err)
	}

	if deliveryID != "DEL-001" {
		t.Errorf("deliveryID = %q, want DEL-001", deliveryID)
	}

	expectedReport := filepath.Join(customDir, "DEL-001", "report.md")
	if reportPath != expectedReport {
		t.Errorf("reportPath = %q, want %q", reportPath, expectedReport)
	}

	if _, err := os.Stat(expectedReport); err != nil {
		t.Errorf("report was not created at custom path %s: %v", expectedReport, err)
	}

	// Ensure default docs-ai/deliveries directory was not created
	unwantedDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if _, err := os.Stat(unwantedDir); !os.IsNotExist(err) {
		t.Errorf("docs-ai/deliveries should not have been created")
	}

	// Verify custom-docs/deliveries/INDEX.md was updated
	indexContent, err := os.ReadFile(filepath.Join(tmpDir, filepath.FromSlash(customIndexFile)))
	if err != nil {
		t.Fatalf("failed to read custom index: %v", err)
	}
	if !strings.Contains(string(indexContent), "DEL-001") {
		t.Errorf("custom INDEX missing DEL-001: %s", string(indexContent))
	}
	if strings.Contains(string(indexContent), "nenhuma delivery registrada") {
		t.Errorf("custom INDEX still contains legacy placeholder")
	}
}

func TestMCPScaffoldOpensActiveDelivery(t *testing.T) {
	tmpDir := t.TempDir()
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatal(err)
	}
	initialIndex := "# Delivery Index\n\n| ID | Task | Title | Type | Date | Status |\n|---|---|---|---|---|---|\n| — | — | no delivery registered | — | — | — |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(initialIndex), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	req := `{"jsonrpc":"2.0","id":70,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"Active Scaffold Test","type":"feat","task_code":"TASK-100"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok || result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery failed: %v", res)
	}

	// Verify .pipeline-state/active-delivery.json was created with DEL-001
	stateFile := filepath.Join(tmpDir, ".pipeline-state", "active-delivery.json")
	data, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("file %s was not created by scaffold: %v", stateFile, err)
	}
	stateStr := string(data)
	if !strings.Contains(stateStr, "DEL-001") {
		t.Errorf("active-delivery.json missing DEL-001: %s", stateStr)
	}
	if !strings.Contains(stateStr, "TASK-100") {
		t.Errorf("active-delivery.json missing TASK-100: %s", stateStr)
	}
}

func TestMCPCloseDelivery(t *testing.T) {
	tmpDir := t.TempDir()
	stateDir := filepath.Join(tmpDir, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Create a pre-existing active delivery
	activeContent := `{"delivery_id":"DEL-050","task_code":"TASK-050","opened_at":"2026-10-26T12:00:00Z","expires_at":"2026-10-26T14:00:00Z"}`
	stateFile := filepath.Join(stateDir, "active-delivery.json")
	if err := os.WriteFile(stateFile, []byte(activeContent), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	// 1. Verify pipeline_close_delivery is listed in tools/list
	reqList := `{"jsonrpc":"2.0","id":80,"method":"tools/list","params":{}}`
	resList := runRPC(t, s, reqList)
	resultList, _ := resList["result"].(map[string]any)
	tools, _ := resultList["tools"].([]any)
	hasClose := false
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if ok && tool["name"] == "pipeline_close_delivery" {
			hasClose = true
			break
		}
	}
	if !hasClose {
		t.Errorf("tool 'pipeline_close_delivery' not found in tools/list")
	}

	// 2. Call pipeline_close_delivery
	reqCall := `{"jsonrpc":"2.0","id":81,"method":"tools/call","params":{"name":"pipeline_close_delivery","arguments":{}}}`
	resCall := runRPC(t, s, reqCall)
	resultCall, ok := resCall["result"].(map[string]any)
	if !ok || resultCall["isError"] == true {
		t.Fatalf("pipeline_close_delivery returned error: %v", resCall)
	}

	// 3. Verify active-delivery.json was removed or cleared
	if data, err := os.ReadFile(stateFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err == nil && parsed["delivery_id"] != nil && parsed["delivery_id"] != "" {
			t.Errorf("active-delivery.json still contains an active delivery after close: %s", string(data))
		}
	}
}

func TestMCPResourceDeliveryActive(t *testing.T) {
	tmpDir := t.TempDir()
	s := NewServer(tmpDir)

	// 1. Read with no active delivery
	reqEmpty := `{"jsonrpc":"2.0","id":90,"method":"resources/read","params":{"uri":"pipeline://delivery/active"}}`
	resEmpty := runRPC(t, s, reqEmpty)
	resultEmpty, ok := resEmpty["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in resources/read pipeline://delivery/active: %v", resEmpty)
	}
	contentsEmpty, _ := resultEmpty["contents"].([]any)
	if len(contentsEmpty) == 0 {
		t.Fatalf("empty contents for pipeline://delivery/active")
	}
	firstEmpty, _ := contentsEmpty[0].(map[string]any)
	textEmpty, _ := firstEmpty["text"].(string)
	if !strings.Contains(strings.ToLower(textEmpty), "inactive") || !strings.Contains(strings.ToLower(textEmpty), "no active delivery") {
		t.Errorf("unexpected inactive delivery text: %s", textEmpty)
	}

	// 2. Read with an active delivery
	stateDir := filepath.Join(tmpDir, ".pipeline-state")
	_ = os.MkdirAll(stateDir, 0755)
	activeContent := `{"delivery_id":"DEL-099","task_code":"TASK-099","opened_at":"2026-10-26T12:00:00Z","expires_at":"2026-10-26T14:00:00Z"}`
	_ = os.WriteFile(filepath.Join(stateDir, "active-delivery.json"), []byte(activeContent), 0644)

	reqActive := `{"jsonrpc":"2.0","id":91,"method":"resources/read","params":{"uri":"pipeline://delivery/active"}}`
	resActive := runRPC(t, s, reqActive)
	resultActive, ok := resActive["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in resources/read with active delivery: %v", resActive)
	}
	contentsActive, _ := resultActive["contents"].([]any)
	if len(contentsActive) == 0 {
		t.Fatalf("empty contents")
	}
	firstActive, _ := contentsActive[0].(map[string]any)
	textActive, _ := firstActive["text"].(string)
	if !strings.Contains(textActive, "DEL-099") {
		t.Errorf("text missing DEL-099: %s", textActive)
	}
}

func TestScaffoldDeliveryWithoutIndex(t *testing.T) {
	tmpDir := t.TempDir()

	cfgBody := `{
		"version": 1,
		"project_type": "desktop",
		"protected_paths": ["internal/"],
		"require_index": false
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgBody), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	// 1. Direct call to ScaffoldDelivery in a project with require_index: false and no INDEX.md
	delivID, reportPath, err := ScaffoldDelivery(tmpDir, "Flexible Delivery", "feat", "TASK-001")
	if err != nil {
		t.Fatalf("ScaffoldDelivery failed in project with require_index: false: %v", err)
	}
	if delivID == "" {
		t.Errorf("returned deliveryID is empty")
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report.md was not created at %s: %v", reportPath, err)
	}

	content, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("failed to read report.md: %v", err)
	}
	if !strings.Contains(string(content), "Flexible Delivery") {
		t.Errorf("report.md missing expected title: %s", string(content))
	}

	// 2. Call via MCP server (pipeline_scaffold_delivery tool)
	s := NewServer(tmpDir)
	req := `{"jsonrpc":"2.0","id":100,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"Second Flexible Delivery","type":"feat","task_code":"TASK-002"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in pipeline_scaffold_delivery: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery returned isError=true: %v", result)
	}
}

func TestMCPToolsRunSensors(t *testing.T) {
	tmpDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module testmcp\n\ngo 1.24\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmpDir, "calc.go"), []byte("package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmpDir, "calc_test.go"), []byte("package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"err\")\n\t}\n}\n"), 0644)

	s := NewServer(tmpDir)

	// 1. Verify pipeline_run_sensors is listed in tools/list
	reqList := `{"jsonrpc":"2.0","id":110,"method":"tools/list","params":{}}`
	resList := runRPC(t, s, reqList)
	resultList, ok := resList["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/list: %v", resList)
	}

	tools, ok := resultList["tools"].([]any)
	if !ok {
		t.Fatalf("tools field is not a list: %v", resultList)
	}

	hasSensors := false
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if ok && tool["name"] == "pipeline_run_sensors" {
			hasSensors = true
			schema, ok := tool["inputSchema"].(map[string]any)
			if !ok {
				t.Fatalf("invalid inputSchema for pipeline_run_sensors")
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok || props["max_output_bytes"] == nil {
				t.Errorf("inputSchema for pipeline_run_sensors must expose 'max_output_bytes'")
			}
			break
		}
	}
	if !hasSensors {
		t.Errorf("tool 'pipeline_run_sensors' not found in tools/list")
	}

	// 2. Call pipeline_run_sensors via tools/call (with max_output_bytes)
	reqCall := `{"jsonrpc":"2.0","id":111,"method":"tools/call","params":{"name":"pipeline_run_sensors","arguments":{"dir":".","max_output_bytes":64}}}`
	resCall := runRPC(t, s, reqCall)
	resultCall, ok := resCall["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/call pipeline_run_sensors: %v", resCall)
	}

	content, ok := resultCall["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("empty content in tools/call pipeline_run_sensors: %v", resultCall)
	}

	first, ok := content[0].(map[string]any)
	if !ok || first["type"] != "text" {
		t.Fatalf("invalid content format: %v", content)
	}

	text, ok := first["text"].(string)
	if !ok {
		t.Fatalf("text field is not a string")
	}

	var sensorOutput map[string]any
	if err := json.Unmarshal([]byte(text), &sensorOutput); err != nil {
		t.Errorf("pipeline_run_sensors output is not valid JSON: %v (raw: %s)", err, text)
	}

	if _, ok := sensorOutput["overall"]; !ok {
		t.Errorf("sensors JSON output missing 'overall' field: %s", text)
	}
	if _, ok := sensorOutput["ok"]; !ok {
		t.Errorf("sensors JSON output missing 'ok' field: %s", text)
	}
}

func TestMCPToolsManageModules(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := `{
		"version": 1,
		"project_type": "desktop",
		"protected_paths": ["internal/"],
		"editor_agents": ["dev-implementation"],
		"enabled_modules": ["release-ops"]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	// 1. Presence of pipeline_manage_modules in tools/list
	t.Run("presence in tools/list", func(t *testing.T) {
		reqList := `{"jsonrpc":"2.0","id":120,"method":"tools/list","params":{}}`
		resList := runRPC(t, s, reqList)
		resultList, ok := resList["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/list: %v", resList)
		}

		tools, ok := resultList["tools"].([]any)
		if !ok {
			t.Fatalf("tools field is not a list: %v", resultList)
		}

		var toolDef map[string]any
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if ok && tool["name"] == "pipeline_manage_modules" {
				toolDef = tool
				break
			}
		}
		if toolDef == nil {
			t.Fatalf("tool 'pipeline_manage_modules' not found in tools/list")
		}

		schema, ok := toolDef["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("invalid inputSchema for pipeline_manage_modules")
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok || props["action"] == nil {
			t.Errorf("inputSchema must contain 'action' property")
		}
	})

	// 2. tools/call with action: "list"
	t.Run("action list", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":121,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"list","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call list: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action list returned isError=true: %v", resultCall)
		}

		content, ok := resultCall["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("empty content")
		}
		first := content[0].(map[string]any)
		text := first["text"].(string)

		if !strings.Contains(text, "release-ops") || !strings.Contains(text, "data-model") {
			t.Errorf("module listing missing known modules: %s", text)
		}
	})

	// 3. tools/call with action: "enable"
	t.Run("action enable", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":122,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"enable","module":"data-model","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call enable: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action enable returned isError=true: %v", resultCall)
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "data-model") {
			t.Errorf("data-model not persisted after enable: %s", string(data))
		}
	})

	// 4. tools/call with action: "disable"
	t.Run("action disable", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":123,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"disable","module":"release-ops","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call disable: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action disable returned isError=true: %v", resultCall)
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"release-ops"`) {
			t.Errorf("release-ops still present after disable: %s", string(data))
		}
	})

	// 5. Error calls
	t.Run("errors for invalid module and invalid action", func(t *testing.T) {
		reqCallInvMod := fmt.Sprintf(`{"jsonrpc":"2.0","id":124,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"enable","module":"invalid","dir":%q}}}`, tmpDir)
		resCallInvMod := runRPC(t, s, reqCallInvMod)
		res1, _ := resCallInvMod["result"].(map[string]any)
		if res1 == nil || res1["isError"] != true {
			t.Errorf("expected isError=true when enabling an invalid module")
		}

		reqCallInvAction := fmt.Sprintf(`{"jsonrpc":"2.0","id":125,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"unknown","dir":%q}}}`, tmpDir)
		resCallInvAction := runRPC(t, s, reqCallInvAction)
		res2, _ := resCallInvAction["result"].(map[string]any)
		if res2 == nil || res2["isError"] != true {
			t.Errorf("expected isError=true for unknown action")
		}
	})
}

func TestMCPToolsRunPipeline(t *testing.T) {
	tmpDir := t.TempDir()

	writeMCPFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}
	}

	cfgContent := `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "editor_agents": ["dev-implementation", "test-writer", "docs-update"]
}`
	writeMCPFile(filepath.Join(tmpDir, ".pipeline-ai.json"), cfgContent)
	writeMCPFile(filepath.Join(tmpDir, "go.mod"), "module mcp_run_test\n\ngo 1.24\n")
	writeMCPFile(filepath.Join(tmpDir, "app.go"), "package app\n\nfunc OK() bool {\n\treturn true\n}\n")
	writeMCPFile(filepath.Join(tmpDir, "app_test.go"), "package app\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {\n\tif !OK() {\n\t\tt.Fatal(\"err\")\n\t}\n}\n")
	writeMCPFile(filepath.Join(tmpDir, ".githooks", "pre-push"), "#!/bin/sh\nexit 0\n")
	writeMCPFile(filepath.Join(tmpDir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeMCPFile(filepath.Join(tmpDir, ".agents", "hooks.json"), "{}")
	writeMCPFile(filepath.Join(tmpDir, ".agents", "skills", "test-writer", "SKILL.md"), "# Test Writer")

	s := NewServer(tmpDir)

	// 1. tools/list contains pipeline_run_pipeline
	t.Run("tools/list contains pipeline_run_pipeline", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":100,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("missing tools: %v", result)
		}

		found := false
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if tool["name"] == "pipeline_run_pipeline" {
				found = true
				desc, _ := tool["description"].(string)
				if desc == "" {
					t.Errorf("tool pipeline_run_pipeline missing description")
				}
				schema, ok := tool["inputSchema"].(map[string]any)
				if !ok {
					t.Fatalf("invalid inputSchema for pipeline_run_pipeline")
				}
				props, ok := schema["properties"].(map[string]any)
				if !ok || props["max_output_bytes"] == nil {
					t.Errorf("inputSchema for pipeline_run_pipeline must expose 'max_output_bytes'")
				}
				break
			}
		}
		if !found {
			t.Fatalf("tool pipeline_run_pipeline not found in tools/list")
		}
	})

	// 2. tools/call runs pipeline_run_pipeline returning structured JSON
	t.Run("tools/call pipeline_run_pipeline", func(t *testing.T) {
		callReq := fmt.Sprintf(`{"jsonrpc":"2.0","id":101,"method":"tools/call","params":{"name":"pipeline_run_pipeline","arguments":{"dir":%q,"no_git":true,"max_output_bytes":128}}}`, tmpDir)
		res := runRPC(t, s, callReq)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call: %v", res)
		}
		content, ok := result["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("missing or empty content: %v", result)
		}
		first, ok := content[0].(map[string]any)
		if !ok {
			t.Fatalf("invalid first content item: %v", content)
		}
		text, _ := first["text"].(string)
		if text == "" {
			t.Fatalf("empty text in content[0]: %v", first)
		}

		var parsed struct {
			Overall string `json:"overall"`
			OK      bool   `json:"ok"`
			Steps   []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"steps"`
		}
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("returned text is not valid JSON: %v, raw:\n%s", err, text)
		}
		if parsed.Overall != "PASS" || !parsed.OK {
			t.Errorf("overall = %q, ok = %v, want PASS/true", parsed.Overall, parsed.OK)
		}
	})
}

func TestMCPToolsValidateHandoff(t *testing.T) {
	s := NewServer(".")

	// 1. tools/list contains pipeline_validate_handoff
	t.Run("tools/list contains pipeline_validate_handoff", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":110,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("missing tools: %v", result)
		}

		found := false
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if tool["name"] == "pipeline_validate_handoff" {
				found = true
				desc, _ := tool["description"].(string)
				if desc == "" {
					t.Errorf("tool pipeline_validate_handoff missing description")
				}
				break
			}
		}
		if !found {
			t.Fatalf("tool pipeline_validate_handoff not found in tools/list")
		}
	})

	validHandoff := "FROM: architecture-guardrails\n" +
		"TO: test-writer\n" +
		"DELIVERY_ID: DEL-018\n" +
		"STATUS: ok\n" +
		"SCOPE: internal/handoff\n" +
		"FILES: internal/handoff/handoff_test.go\n" +
		"CONFIRMED: go test ./... PASS\n" +
		"ASSUMPTIONS: none\n" +
		"RISKS: none\n" +
		"SIGNALS:\n" +
		"  SECURITY: no\n" +
		"  SUPPLY_CHAIN: no\n" +
		"  MIGRATION: no\n" +
		"  PERFORMANCE: no\n" +
		"NEXT: dev-implementation\n" +
		"REASON: TDD implementation"

	invalidHandoff := "FROM: architecture-guardrails\n" +
		"TO: test-writer\n" +
		"DELIVERY_ID: DEL-018\n" +
		"STATUS: invalid-status\n" +
		"CONFIRMED: all good\n" +
		"NEXT: dev-implementation\n" +
		"REASON: test"

	// 2. tools/call with valid handoff
	t.Run("tools/call with valid handoff", func(t *testing.T) {
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      111,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_validate_handoff",
				"arguments": map[string]any{
					"content": validHandoff,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call: %v", res)
		}
		if result["isError"] == true {
			t.Errorf("expected isError=false for valid handoff, got true: %v", result)
		}
		content, ok := result["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("missing or empty content: %v", result)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		var parsed struct {
			Valid  bool     `json:"valid"`
			Errors []string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("response is not valid validation JSON: %v; raw:\n%s", err, text)
		}
		if !parsed.Valid {
			t.Errorf("parsed.Valid = false for valid handoff, errors: %v", parsed.Errors)
		}
	})

	// 3. tools/call with invalid handoff
	t.Run("tools/call with invalid handoff", func(t *testing.T) {
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      112,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_validate_handoff",
				"arguments": map[string]any{
					"content": invalidHandoff,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/call: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("expected isError=true for invalid handoff: %v", result)
		}
	})
}

func TestMCPToolsGetMetrics(t *testing.T) {
	dir := t.TempDir()
	s := NewServer(dir)

	// 1. tools/list contains pipeline_get_metrics
	listPayload := `{"jsonrpc":"2.0","id":120,"method":"tools/list"}`
	res := runRPC(t, s, listPayload)
	result := res["result"].(map[string]any)
	tools := result["tools"].([]any)
	var found bool
	for _, raw := range tools {
		tool := raw.(map[string]any)
		if tool["name"] == "pipeline_get_metrics" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("pipeline_get_metrics not found in tools/list")
	}

	// 2. tools/call pipeline_get_metrics in empty directory
	callPayload := map[string]any{
		"jsonrpc": "2.0",
		"id":      121,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "pipeline_get_metrics",
			"arguments": map[string]any{
				"dir": dir,
			},
		},
	}
	reqBytes, _ := json.Marshal(callPayload)
	callRes := runRPC(t, s, string(reqBytes))
	callResult := callRes["result"].(map[string]any)
	if callResult["isError"] == true {
		t.Fatalf("expected isError=false for pipeline_get_metrics: %v", callResult)
	}
}

func TestMCPToolsGetDashboardHTML(t *testing.T) {
	dir := t.TempDir()
	s := NewServer(dir)

	// 1. tools/list contains pipeline_get_dashboard_html
	listPayload := `{"jsonrpc":"2.0","id":130,"method":"tools/list"}`
	res := runRPC(t, s, listPayload)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("invalid result in tools/list: %v", res)
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("invalid tools in tools/list: %v", result)
	}
	var found bool
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if ok && tool["name"] == "pipeline_get_dashboard_html" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("pipeline_get_dashboard_html not found in tools/list")
	}

	// 2. tools/call pipeline_get_dashboard_html
	callPayload := map[string]any{
		"jsonrpc": "2.0",
		"id":      131,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "pipeline_get_dashboard_html",
			"arguments": map[string]any{
				"dir": dir,
			},
		},
	}
	reqBytes, _ := json.Marshal(callPayload)
	callRes := runRPC(t, s, string(reqBytes))
	callResult, ok := callRes["result"].(map[string]any)
	if !ok {
		t.Fatalf("expected result in tools/call pipeline_get_dashboard_html, got: %v", callRes)
	}
	if callResult["isError"] == true {
		t.Fatalf("expected isError=false for pipeline_get_dashboard_html: %v", callResult)
	}
	content, ok := callResult["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("expected content in HTML dashboard response: %v", callResult)
	}
	firstItem, _ := content[0].(map[string]any)
	htmlText, _ := firstItem["text"].(string)
	if !strings.Contains(htmlText, "<html") {
		t.Errorf("returned content missing <html tag: %q", htmlText)
	}
}

func TestMCPEvalSemanticTool(t *testing.T) {
	s := NewServer(".")

	t.Run("tools/list includes pipeline_eval_semantic with valid schema", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":140,"method":"tools/list"}`
		res := runRPC(t, s, req)
		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/list: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("missing tools in tools/list: %v", result)
		}

		var found map[string]any
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if ok && tool["name"] == "pipeline_eval_semantic" {
				found = tool
				break
			}
		}

		if found == nil {
			t.Fatalf("tool pipeline_eval_semantic not found in tools/list")
		}

		schema, ok := found["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("missing inputSchema in pipeline_eval_semantic")
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("missing properties in inputSchema")
		}
		if _, ok := props["state"]; !ok {
			t.Errorf("missing state field in properties")
		}
		if _, ok := props["question"]; !ok {
			t.Errorf("missing question field in properties")
		}
	})

	t.Run("tools/call with invalid parameters", func(t *testing.T) {
		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "missing state", args: map[string]any{"question": "ok?"}},
			{name: "empty state", args: map[string]any{"state": "", "question": "ok?"}},
			{name: "missing question", args: map[string]any{"state": "var a = 1"}},
			{name: "empty question", args: map[string]any{"state": "var a = 1", "question": ""}},
			{name: "choice mode with fewer than 2 choices", args: map[string]any{"state": "var a = 1", "question": "type?", "mode": "choice", "choices": []any{"only-one"}}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				callPayload := map[string]any{
					"jsonrpc": "2.0",
					"id":      141,
					"method":  "tools/call",
					"params": map[string]any{
						"name":      "pipeline_eval_semantic",
						"arguments": tt.args,
					},
				}
				reqBytes, _ := json.Marshal(callPayload)
				callRes := runRPC(t, s, string(reqBytes))
				callResult, ok := callRes["result"].(map[string]any)
				if !ok {
					t.Fatalf("expected result in tools/call, got: %v", callRes)
				}
				if callResult["isError"] != true {
					t.Errorf("expected isError=true for invalid arguments: %v", tt.args)
				}
			})
		}
	})

	t.Run("tools/call when API is not configured", func(t *testing.T) {
		t.Setenv("PIPELINE_SEMANTIC_ENDPOINT", "")
		t.Setenv("PIPELINE_SEMANTIC_API_KEY", "")
		t.Setenv("JEV_ENDPOINT", "")
		t.Setenv("JEV_API_KEY", "")

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      142,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"state":    "const x = 10;",
					"question": "is the code valid?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok {
			t.Fatalf("expected result in tools/call, got: %v", callRes)
		}
		content, ok := callResult["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("expected content in informational response, got: %v", callResult)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(strings.ToLower(text), "configur") && !strings.Contains(strings.ToLower(text), "endpoint") {
			t.Errorf("expected informational message about unconfigured sensor, got: %q", text)
		}
	})

	t.Run("tools/call with httptest mock server and 200 response", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "bad method", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": true,
				"confidence": 0.94,
				"reason": "criteria met",
				"latency_ms": 15
			}`))
		}))
		defer mockServer.Close()

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      143,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint":  mockServer.URL,
					"api_key":   "dummy-token",
					"state":     "package main",
					"question":  "does it declare a package?",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok {
			t.Fatalf("expected result in tools/call, got: %v", callRes)
		}
		if callResult["isError"] == true {
			t.Fatalf("expected isError=false for valid mock server: %v", callResult)
		}
		content, ok := callResult["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("expected content in response, got: %v", callResult)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, "criteria met") || !strings.Contains(text, "0.94") {
			t.Errorf("returned content does not reflect decision: %q", text)
		}
	})

	t.Run("tools/call security SEC-01 token redaction", func(t *testing.T) {
		secretKey := "mcp-secret-token-xyz-123"
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "error with key "+secretKey, http.StatusInternalServerError)
		}))
		defer mockServer.Close()

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      144,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint": mockServer.URL,
					"api_key":  secretKey,
					"state":    "dummy",
					"question": "dummy?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, _ := callRes["result"].(map[string]any)
		content, _ := callResult["content"].([]any)
		if len(content) > 0 {
			first, _ := content[0].(map[string]any)
			text, _ := first["text"].(string)
			if strings.Contains(text, secretKey) {
				t.Fatalf("SEC-01 violation in MCP: secret token exposed in text: %s", text)
			}
		}
	})

	t.Run("tools/call security SEC-02 max state size 512KB", func(t *testing.T) {
		largeState := strings.Repeat("X", 513*1024)
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      145,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint": "http://127.0.0.1:9999",
					"api_key":  "token",
					"state":    largeState,
					"question": "too large?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, _ := callRes["result"].(map[string]any)
		if callResult["isError"] != true {
			t.Errorf("SEC-02: expected isError=true for state exceeding 512KB")
		}
		content, _ := callResult["content"].([]any)
		if len(content) > 0 {
			first, _ := content[0].(map[string]any)
			text, _ := first["text"].(string)
			if !strings.Contains(strings.ToLower(text), "size") && !strings.Contains(strings.ToLower(text), "limit") && !strings.Contains(strings.ToLower(text), "512") && !strings.Contains(strings.ToLower(text), "large") {
				t.Errorf("SEC-02: expected mention of state size limit, got: %s", text)
			}
		}
	})

	t.Run("tools/call with choice mode and valid choices", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"selected": "feature",
				"confidence": 0.93,
				"options": {"feature": 0.93, "bugfix": 0.07},
				"reason": "New capability added",
				"latency_ms": 12
			}`))
		}))
		defer mockServer.Close()

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      146,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint":  mockServer.URL,
					"api_key":   "dummy-token",
					"mode":      "choice",
					"choices":   []any{"feature", "bugfix"},
					"state":     "func NewFeature() {}",
					"question":  "Classify the change",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("expected success for pipeline_eval_semantic mode=choice, got: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, `"selected": "feature"`) {
			t.Errorf("response missing selected=\"feature\": %s", text)
		}
	})

	t.Run("tools/call with score mode and max_score", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"score": 8.8,
				"max_score": 10.0,
				"reason": "Good readability",
				"latency_ms": 14
			}`))
		}))
		defer mockServer.Close()

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      147,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint":  mockServer.URL,
					"api_key":   "dummy-token",
					"mode":      "score",
					"max_score": 10,
					"state":     "func CleanCode() {}",
					"question":  "Evaluate readability",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("expected success for pipeline_eval_semantic mode=score, got: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, `"score": 8.8`) {
			t.Errorf("response missing score=8.8: %s", text)
		}
	})

	t.Run("tools/call with yagni preset and no explicit question", func(t *testing.T) {
		var receivedBody bytes.Buffer
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(&receivedBody, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": true,
				"confidence": 0.96,
				"reason": "Direct and minimalist implementation",
				"latency_ms": 11
			}`))
		}))
		defer mockServer.Close()

		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      148,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"endpoint": mockServer.URL,
					"api_key":  "dummy-token",
					"preset":   "yagni",
					"state":    "package p\nfunc Sum(a, b int) int { return a + b }",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("expected success for pipeline_eval_semantic with preset=yagni, got: %v", callRes)
		}
		if !strings.Contains(strings.ToLower(receivedBody.String()), "yagni") {
			t.Errorf("payload sent to sensor missing yagni preset question: %s", receivedBody.String())
		}
	})
}

func TestMCPToolsListDebt(t *testing.T) {
	tmpDir := t.TempDir()
	goCode := `package store

// shortcut: in-memory cache without LRU | upgrade: add eviction above 50k items
type Cache struct{}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "cache.go"), []byte(goCode), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	t.Run("tools/list contains pipeline_list_debt", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":160,"method":"tools/list"}`
		res := runRPC(t, s, req)
		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/list: %v", res)
		}
		tools, _ := result["tools"].([]any)
		found := false
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if ok && tool["name"] == "pipeline_list_debt" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("tool pipeline_list_debt not found in tools/list")
		}
	})

	t.Run("tools/call pipeline_list_debt returns JSON inventory", func(t *testing.T) {
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      161,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_list_debt",
				"arguments": map[string]any{
					"dir": tmpDir,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("pipeline_list_debt returned error: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty content in pipeline_list_debt")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		var summary struct {
			Total int `json:"total"`
			Items []struct {
				File           string `json:"file"`
				Limit          string `json:"limit"`
				UpgradeTrigger string `json:"upgrade_trigger"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(text), &summary); err != nil {
			t.Fatalf("pipeline_list_debt response is not valid JSON: %v; raw: %s", err, text)
		}
		if summary.Total != 1 || len(summary.Items) != 1 {
			t.Fatalf("summary.Total = %d, len(Items) = %d, want 1/1", summary.Total, len(summary.Items))
		}
		if summary.Items[0].File != "cache.go" || summary.Items[0].Limit != "in-memory cache without LRU" {
			t.Errorf("unexpected Items[0]: %+v", summary.Items[0])
		}
	})
}

func TestMCPGeminiProviderAndCatalogRouting(t *testing.T) {
	t.Run("pipeline_eval_semantic with gemini provider", func(t *testing.T) {
		apiKey := "mcp-gem-secret"
		var capturedReq *http.Request
		var capturedBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			bodyBytes, _ := io.ReadAll(r.Body)
			capturedBody = bodyBytes
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"decision\":true,\"confidence\":0.93,\"reason\":\"mcp gemini ok\"}"}]}}]}`))
		}))
		defer srv.Close()

		s := NewServer("../..")
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      100,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"provider":       "gemini",
					"model":          "gemini-4-hydrogen-low",
					"thinking_level": "low",
					"endpoint":       srv.URL,
					"api_key":        apiKey,
					"state":          "const a = 1;",
					"question":       "is safe?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok || result["isError"] == true {
			t.Fatalf("pipeline_eval_semantic returned error: %v", res)
		}

		if capturedReq.Header.Get("x-goog-api-key") != apiKey {
			t.Errorf("Header x-goog-api-key = %q, want %q", capturedReq.Header.Get("x-goog-api-key"), apiKey)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("body sent to mock is not valid JSON: %v", err)
		}
		genCfg, ok := payload["generationConfig"].(map[string]any)
		if !ok {
			t.Fatalf("missing generationConfig: %v", payload)
		}
		thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]any)
		if !ok || thinkingCfg["thinkingLevel"] != "low" {
			t.Errorf("expected thinkingLevel 'low', got: %v", thinkingCfg)
		}

		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty content")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, "true") && !strings.Contains(text, "0.93") {
			t.Errorf("result missing expected decision/confidence: %s", text)
		}
	})

	t.Run("resources/read on pipeline://catalog includes model routing info", func(t *testing.T) {
		s := NewServer("../..")
		req := `{"jsonrpc":"2.0","id":101,"method":"resources/read","params":{"uri":"pipeline://catalog"}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in resources/read: %v", res)
		}
		contents, ok := result["contents"].([]any)
		if !ok || len(contents) == 0 {
			t.Fatalf("empty contents in resources/read: %v", result)
		}
		first, ok := contents[0].(map[string]any)
		if !ok {
			t.Fatalf("invalid content format: %v", contents)
		}
		text, _ := first["text"].(string)
		if !strings.Contains(text, "# Native Skills Catalog (.agents/skills)") {
			t.Errorf("skills catalog missing expected English header:\n%s", text)
		}
		if !strings.Contains(text, "gemini-4-hydrogen-") {
			t.Errorf("skills catalog missing model routing info (expected 'gemini-4-hydrogen-'):\n%s", text)
		}
	})
}

func TestMCPHelpfulErrors(t *testing.T) {
	t.Run("pipeline_eval_semantic without state returns structured error", func(t *testing.T) {
		s := NewServer("../..")
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      200,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_eval_semantic",
				"arguments": map[string]any{
					"question": "is safe?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("isError = %v, want true", result["isError"])
		}
		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty content")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		if !strings.HasPrefix(text, "ERROR:") {
			t.Errorf("error text should start with 'ERROR:', got:\n%s", text)
		}
		for _, want := range []string{"Cause:", "Hint:", "Suggested command:"} {
			if !strings.Contains(text, want) {
				t.Errorf("error text should contain %q, got:\n%s", want, text)
			}
		}
	})

	t.Run("pipeline_manage_modules with invalid module suggests action list", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		if err := os.WriteFile(cfgPath, []byte(`{"project_name":"test","project_type":"cli","protected_paths":["cmd/"],"editor_agents":["dev-implementation"]}`), 0o644); err != nil {
			t.Fatalf("failed to create test .pipeline-ai.json: %v", err)
		}
		s := NewServer(tmpDir)
		callPayload := map[string]any{
			"jsonrpc": "2.0",
			"id":      201,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "pipeline_manage_modules",
				"arguments": map[string]any{
					"action": "enable",
					"module": "invalid",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("isError = %v, want true", result["isError"])
		}
		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty content")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		if !strings.Contains(text, "Hint:") {
			t.Errorf("error text should contain 'Hint:', got:\n%s", text)
		}
		if !strings.Contains(text, "list") {
			t.Errorf("error text should suggest action 'list', got:\n%s", text)
		}
	})
}

func TestMCPRoutingResourceAndSemanticGate(t *testing.T) {
	s := NewServer("../..")

	t.Run("resources/read on pipeline://routing returns valid JSON with default_model and skills", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":301,"method":"resources/read","params":{"uri":"pipeline://routing"}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in resources/read pipeline://routing: %v", res)
		}
		contents, ok := result["contents"].([]any)
		if !ok || len(contents) == 0 {
			t.Fatalf("empty contents in pipeline://routing: %v", result)
		}
		first, ok := contents[0].(map[string]any)
		if !ok {
			t.Fatalf("invalid content format: %v", contents)
		}
		if first["mimeType"] != "application/json" {
			t.Errorf("mimeType = %v, want %q", first["mimeType"], "application/json")
		}
		text, _ := first["text"].(string)
		var routing struct {
			DefaultModel string            `json:"default_model"`
			Skills       map[string]string `json:"skills"`
		}
		if err := json.Unmarshal([]byte(text), &routing); err != nil {
			t.Fatalf("pipeline://routing text is not valid JSON: %v\nraw:\n%s", err, text)
		}
		if strings.TrimSpace(routing.DefaultModel) == "" {
			t.Errorf("empty default_model in pipeline://routing")
		}
		if routing.Skills["docs-update"] != "gemini-4-hydrogen-low" {
			t.Errorf("skills[\"docs-update\"] = %q, want %q", routing.Skills["docs-update"], "gemini-4-hydrogen-low")
		}
		if routing.Skills["code-reviewer"] != "gemini-4-hydrogen-high" {
			t.Errorf("skills[\"code-reviewer\"] = %q, want %q", routing.Skills["code-reviewer"], "gemini-4-hydrogen-high")
		}
	})

	t.Run("tools/list exposes semantic_gate in pipeline_run_pipeline", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":302,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("missing result in tools/list: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("missing tools in tools/list: %v", result)
		}

		var found bool
		for _, raw := range tools {
			tool, ok := raw.(map[string]any)
			if !ok || tool["name"] != "pipeline_run_pipeline" {
				continue
			}
			found = true
			schema, ok := tool["inputSchema"].(map[string]any)
			if !ok {
				t.Fatalf("invalid inputSchema in pipeline_run_pipeline")
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok || props["semantic_gate"] == nil {
				t.Errorf("inputSchema for pipeline_run_pipeline must expose 'semantic_gate'")
			}
			break
		}
		if !found {
			t.Fatalf("tool pipeline_run_pipeline not found in tools/list")
		}
	})
}

func TestMCPIncludeVulnSchema(t *testing.T) {
	s := NewServer(t.TempDir())
	req := `{"jsonrpc":"2.0","id":310,"method":"tools/list","params":{}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in tools/list: %v", res)
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("missing tools in tools/list: %v", result)
	}

	requiredTools := map[string]bool{
		"pipeline_run_sensors":  false,
		"pipeline_run_pipeline": false,
	}

	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := tool["name"].(string)
		if _, wanted := requiredTools[name]; !wanted {
			continue
		}
		requiredTools[name] = true

		schema, ok := tool["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("invalid inputSchema in %s", name)
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok || props["include_vuln"] == nil {
			t.Errorf("inputSchema for %s must expose property 'include_vuln'", name)
		}
	}

	for name, found := range requiredTools {
		if !found {
			t.Errorf("tool %q not found in tools/list", name)
		}
	}
}

func TestMCPRoutingResourceWithNeonProfile(t *testing.T) {
	tmpDir := t.TempDir()
	cfgBody := `{
  "version": 1,
  "project_type": "api",
  "protected_paths": ["internal/"],
  "routing_profile": "neon"
}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".pipeline-ai.json"), []byte(cfgBody), 0o644); err != nil {
		t.Fatalf("failed to create .pipeline-ai.json: %v", err)
	}

	s := NewServer(tmpDir)
	req := `{"jsonrpc":"2.0","id":320,"method":"resources/read","params":{"uri":"pipeline://routing"}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in resources/read pipeline://routing: %v", res)
	}
	contents, ok := result["contents"].([]any)
	if !ok || len(contents) == 0 {
		t.Fatalf("empty contents in pipeline://routing: %v", result)
	}
	first, ok := contents[0].(map[string]any)
	if !ok {
		t.Fatalf("invalid content format: %v", contents)
	}
	text, _ := first["text"].(string)

	var routing struct {
		RoutingProfile string            `json:"routing_profile"`
		DefaultModel   string            `json:"default_model"`
		Skills         map[string]string `json:"skills"`
	}
	if err := json.Unmarshal([]byte(text), &routing); err != nil {
		t.Fatalf("pipeline://routing text is not valid JSON: %v\nraw:\n%s", err, text)
	}

	if routing.RoutingProfile != "neon" {
		t.Errorf("routing_profile = %q, want %q", routing.RoutingProfile, "neon")
	}
	if routing.Skills["dev-implementation"] != "gemini-4-neon" {
		t.Errorf("skills[\"dev-implementation\"] = %q, want %q", routing.Skills["dev-implementation"], "gemini-4-neon")
	}
	if routing.Skills["pr-resolver"] != "gemini-4-neon" {
		t.Errorf("skills[\"pr-resolver\"] = %q, want %q", routing.Skills["pr-resolver"], "gemini-4-neon")
	}
}

func TestMCPKronkAPIKeyRedaction(t *testing.T) {
	const (
		envKronkSecret = "kronk-mcp-secret-env-token"
		overrideKey    = "other-override-key"
	)

	tests := []struct {
		name     string
		provider string
	}{
		{
			name:     "SEC-03 kronk provider with overridden api_key redacts KRONK_API_KEY",
			provider: "kronk",
		},
		{
			name:     "SEC-03 gemini provider with overridden api_key also redacts KRONK_API_KEY",
			provider: "gemini",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KRONK_API_KEY", envKronkSecret)

			closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			closedURL := closedSrv.URL
			closedSrv.Close()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, closedURL+"/mcp-upstream-error/"+envKronkSecret, http.StatusFound)
			}))
			defer srv.Close()

			s := NewServer(t.TempDir())
			callPayload := map[string]any{
				"jsonrpc": "2.0",
				"id":      401,
				"method":  "tools/call",
				"params": map[string]any{
					"name": "pipeline_eval_semantic",
					"arguments": map[string]any{
						"provider": tt.provider,
						"endpoint": srv.URL,
						"api_key":  overrideKey,
						"state":    "func ok() {}",
						"question": "is valid?",
					},
				},
			}
			reqBytes, err := json.Marshal(callPayload)
			if err != nil {
				t.Fatalf("failed to serialize MCP payload: %v", err)
			}
			res := runRPC(t, s, string(reqBytes))

			result, ok := res["result"].(map[string]any)
			if !ok {
				t.Fatalf("missing result in MCP response: %v", res)
			}
			if result["isError"] != true {
				t.Fatalf("expected isError=true for upstream error, got: %v", result)
			}
			content, _ := result["content"].([]any)
			if len(content) == 0 {
				t.Fatalf("empty content in MCP error response: %v", result)
			}
			first, _ := content[0].(map[string]any)
			text, _ := first["text"].(string)

			if strings.Contains(text, envKronkSecret) {
				t.Errorf("SEC-03 violation: KRONK_API_KEY leaked in MCP error:\n%s", text)
			}
			if strings.Contains(text, overrideKey) {
				t.Errorf("SEC-03 violation: overridden api_key leaked in MCP error:\n%s", text)
			}
			if !strings.Contains(text, "[REDACTED]") {
				t.Errorf("expected [REDACTED] marker in sanitized MCP error, got:\n%s", text)
			}
		})
	}
}
