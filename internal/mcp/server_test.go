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
		t.Fatalf("ServeStream falhou: %v", err)
	}

	scanner := bufio.NewScanner(out)
	if !scanner.Scan() {
		t.Fatalf("nenhuma resposta emitida no stdout")
	}

	var res map[string]any
	if err := json.Unmarshal(scanner.Bytes(), &res); err != nil {
		t.Fatalf("resposta não é JSON válido: %v, raw: %s", err, scanner.Text())
	}
	return res
}

func TestMCPInitializeAndPing(t *testing.T) {
	s := NewServer(".")

	// 1. Initialize
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0"}}}`
	res := runRPC(t, s, initReq)

	if res["jsonrpc"] != "2.0" {
		t.Errorf("esperava jsonrpc 2.0, obteve %v", res["jsonrpc"])
	}
	if res["id"] != float64(1) {
		t.Errorf("esperava id 1, obteve %v", res["id"])
	}

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("campo result ausente ou inválido: %v", res)
	}
	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("protocolVersion inesperado: %v", result["protocolVersion"])
	}

	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok || serverInfo["name"] != "pipeline-ai" {
		t.Errorf("serverInfo inválido: %v", serverInfo)
	}
	if serverInfo["version"] != "v0.15.0" {
		t.Errorf("serverInfo[\"version\"] = %v, esperado %q", serverInfo["version"], "v0.15.0")
	}

	// 2. Ping
	pingReq := `{"jsonrpc":"2.0","id":2,"method":"ping","params":{}}`
	res = runRPC(t, s, pingReq)
	if res["id"] != float64(2) {
		t.Errorf("esperava id 2 no ping, obteve %v", res["id"])
	}
}

func TestMCPToolsList(t *testing.T) {
	s := NewServer(".")

	req := `{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente no tools/list: %v", res)
	}

	tools, ok := result["tools"].([]any)
	if !ok || len(tools) < 2 {
		t.Fatalf("esperava ao menos 2 ferramentas em tools/list, obteve: %v", tools)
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
		t.Errorf("ferramenta 'pipeline_doctor' não encontrada em tools/list")
	}
	if !hasValidate {
		t.Errorf("ferramenta 'pipeline_validate' não encontrada em tools/list")
	}
}

func TestMCPToolsCallDoctor(t *testing.T) {
	s := NewServer("../..") // raiz do projeto

	req := `{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"pipeline_doctor","arguments":{"dir":"."}}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente no tools/call: %v", res)
	}

	content, ok := result["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("content vazio no tools/call: %v", result)
	}

	first, ok := content[0].(map[string]any)
	if !ok || first["type"] != "text" {
		t.Fatalf("formato de content inválido: %v", content)
	}

	text, ok := first["text"].(string)
	if !ok || !strings.Contains(text, "Go Runtime") {
		t.Errorf("texto do resultado do doctor não contém diagnóstico esperado: %s", text)
	}
}

func TestMCPToolsCallValidate(t *testing.T) {
	s := NewServer("../..")

	// 1. Chamada sem parâmetro report_path
	reqMissing := `{"jsonrpc":"2.0","id":30,"method":"tools/call","params":{"name":"pipeline_validate","arguments":{}}}`
	res := runRPC(t, s, reqMissing)
	result, _ := res["result"].(map[string]any)
	if result["isError"] != true {
		t.Errorf("esperava isError true quando report_path está ausente")
	}

	// 2. Chamada em relatório válido
	reqValid := `{"jsonrpc":"2.0","id":31,"method":"tools/call","params":{"name":"pipeline_validate","arguments":{"report_path":"docs-ai/deliveries/DEL-001/report.md","no_git":true}}}`
	res = runRPC(t, s, reqValid)
	result, _ = res["result"].(map[string]any)
	if result["isError"] == true {
		t.Errorf("esperava isError false para DEL-001 report.md")
	}
}

func TestMCPResources(t *testing.T) {
	s := NewServer("../..")

	// 1. resources/list
	reqList := `{"jsonrpc":"2.0","id":40,"method":"resources/list","params":{}}`
	res := runRPC(t, s, reqList)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em resources/list: %v", res)
	}

	resources, ok := result["resources"].([]any)
	if !ok || len(resources) < 3 {
		t.Fatalf("esperava ao menos 3 resources, obteve: %v", resources)
	}

	// 2. resources/read pipeline://invariants
	reqRead := `{"jsonrpc":"2.0","id":41,"method":"resources/read","params":{"uri":"pipeline://invariants"}}`
	res = runRPC(t, s, reqRead)
	result, ok = res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em resources/read: %v", res)
	}
	contents, ok := result["contents"].([]any)
	if !ok || len(contents) == 0 {
		t.Fatalf("contents vazio em resources/read: %v", result)
	}
	first, _ := contents[0].(map[string]any)
	if text, ok := first["text"].(string); !ok || len(text) == 0 {
		t.Errorf("texto de pipeline://invariants vazio ou inválido")
	}

	// 3. resources/read pipeline://active-delivery
	reqActive := `{"jsonrpc":"2.0","id":42,"method":"resources/read","params":{"uri":"pipeline://active-delivery"}}`
	res = runRPC(t, s, reqActive)
	result, _ = res["result"].(map[string]any)
	contents, _ = result["contents"].([]any)
	if len(contents) == 0 {
		t.Fatalf("contents vazio em pipeline://active-delivery")
	}
}

func TestMCPScaffoldDelivery(t *testing.T) {
	tmpDir := t.TempDir()

	// Configura estrutura básica de docs-ai/deliveries/INDEX.md
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatal(err)
	}
	initialIndex := "# Índice de Deliveries\n\n| ID | Task | Título | Tipo | Data | Status |\n|---|---|---|---|---|---|\n| — | — | nenhuma delivery registrada | — | — | — |\n\n<!--\n| DEL-001 | TASK-42 | Exemplo | feat | 2026-09-17 | merged |\n-->"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(initialIndex), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	// Executa pipeline_scaffold_delivery
	req := `{"jsonrpc":"2.0","id":50,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"Nova Feature Teste","type":"feat"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em pipeline_scaffold_delivery: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery retornou erro: %v", result)
	}

	// Verifica se DEL-001 foi criado ignorando o comentário HTML
	expectedReport := filepath.Join(delivDir, "DEL-001", "report.md")
	content, err := os.ReadFile(expectedReport)
	if err != nil {
		t.Fatalf("report.md não foi criado em %s: %v", expectedReport, err)
	}
	reportStr := string(content)
	if !strings.Contains(reportStr, "delivery_id: DEL-001") {
		t.Errorf("report.md não contém delivery_id: DEL-001, obtido: %s", reportStr)
	}
	if !strings.Contains(reportStr, "Nova Feature Teste") {
		t.Errorf("report.md não contém o título fornecido")
	}

	// Verifica se INDEX.md foi atualizado com DEL-001 no topo e removeu a linha placeholder
	indexBytes, err := os.ReadFile(filepath.Join(delivDir, "INDEX.md"))
	if err != nil {
		t.Fatal(err)
	}
	indexStr := string(indexBytes)
	if !strings.Contains(indexStr, "DEL-001") {
		t.Errorf("INDEX.md não contém a nova delivery DEL-001")
	}
	if strings.Contains(indexStr, "nenhuma delivery registrada") {
		t.Errorf("INDEX.md ainda contém a linha placeholder 'nenhuma delivery registrada'")
	}
}

func TestMCPSyncSkills(t *testing.T) {
	tmpDir := t.TempDir()
	// Cria pasta .agents prévia para simular projeto existente
	if err := os.MkdirAll(filepath.Join(tmpDir, ".agents"), 0755); err != nil {
		t.Fatal(err)
	}
	s := NewServer(tmpDir)

	req := `{"jsonrpc":"2.0","id":60,"method":"tools/call","params":{"name":"pipeline_sync_skills","arguments":{"dir":"."}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em pipeline_sync_skills: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_sync_skills retornou erro inesperado: %v", result)
	}

	// Verifica se .agents/skills foi criado
	skillsDir := filepath.Join(tmpDir, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil || len(entries) < 10 {
		t.Errorf("esperava skills sincronizadas em %s, obteve %d entradas", skillsDir, len(entries))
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

	initialIndex := "# Índice de Deliveries\n\n| ID | Task | Título | Tipo | Data | Status |\n|---|---|---|---|---|---|\n| — | — | nenhuma delivery registrada | — | — | — |\n"
	if err := os.WriteFile(filepath.Join(tmpDir, filepath.FromSlash(customIndexFile)), []byte(initialIndex), 0o644); err != nil {
		t.Fatalf("write custom index: %v", err)
	}

	deliveryID, reportPath, err := ScaffoldDelivery(tmpDir, "Custom Delivery Title", "feat", "TASK-001")
	if err != nil {
		t.Fatalf("ScaffoldDelivery falhou: %v", err)
	}

	if deliveryID != "DEL-001" {
		t.Errorf("deliveryID = %q, quer DEL-001", deliveryID)
	}

	expectedReport := filepath.Join(customDir, "DEL-001", "report.md")
	if reportPath != expectedReport {
		t.Errorf("reportPath = %q, quer %q", reportPath, expectedReport)
	}

	if _, err := os.Stat(expectedReport); err != nil {
		t.Errorf("relatório não foi criado no caminho customizado %s: %v", expectedReport, err)
	}

	// Garante que não criou em docs-ai/deliveries
	unwantedDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if _, err := os.Stat(unwantedDir); !os.IsNotExist(err) {
		t.Errorf("docs-ai/deliveries não deveria ter sido criado")
	}

	// Valida que custom-docs/deliveries/INDEX.md foi atualizado
	indexContent, err := os.ReadFile(filepath.Join(tmpDir, filepath.FromSlash(customIndexFile)))
	if err != nil {
		t.Fatalf("falha ao ler index customizado: %v", err)
	}
	if !strings.Contains(string(indexContent), "DEL-001") {
		t.Errorf("INDEX customizado não contém DEL-001: %s", string(indexContent))
	}
	if strings.Contains(string(indexContent), "nenhuma delivery registrada") {
		t.Errorf("INDEX customizado ainda contém placeholder")
	}
}

func TestMCPScaffoldOpensActiveDelivery(t *testing.T) {
	tmpDir := t.TempDir()
	delivDir := filepath.Join(tmpDir, "docs-ai", "deliveries")
	if err := os.MkdirAll(delivDir, 0755); err != nil {
		t.Fatal(err)
	}
	initialIndex := "# Índice de Deliveries\n\n| ID | Task | Título | Tipo | Data | Status |\n|---|---|---|---|---|---|\n| — | — | nenhuma delivery registrada | — | — | — |\n"
	if err := os.WriteFile(filepath.Join(delivDir, "INDEX.md"), []byte(initialIndex), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	req := `{"jsonrpc":"2.0","id":70,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"Scaffold Ativo Teste","type":"feat","task_code":"TASK-100"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok || result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery falhou: %v", res)
	}

	// Verifica se .pipeline-state/active-delivery.json foi criado com DEL-001
	stateFile := filepath.Join(tmpDir, ".pipeline-state", "active-delivery.json")
	data, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("arquivo %s não foi criado pelo scaffold: %v", stateFile, err)
	}
	stateStr := string(data)
	if !strings.Contains(stateStr, "DEL-001") {
		t.Errorf("active-delivery.json não contém DEL-001: %s", stateStr)
	}
	if !strings.Contains(stateStr, "TASK-100") {
		t.Errorf("active-delivery.json não contém TASK-100: %s", stateStr)
	}
}

func TestMCPCloseDelivery(t *testing.T) {
	tmpDir := t.TempDir()
	stateDir := filepath.Join(tmpDir, ".pipeline-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Cria uma delivery ativa prévia
	activeContent := `{"delivery_id":"DEL-050","task_code":"TASK-050","opened_at":"2026-10-26T12:00:00Z","expires_at":"2026-10-26T14:00:00Z"}`
	stateFile := filepath.Join(stateDir, "active-delivery.json")
	if err := os.WriteFile(stateFile, []byte(activeContent), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	// 1. Verifica se pipeline_close_delivery está listado em tools/list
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
		t.Errorf("ferramenta 'pipeline_close_delivery' não encontrada em tools/list")
	}

	// 2. Chama pipeline_close_delivery
	reqCall := `{"jsonrpc":"2.0","id":81,"method":"tools/call","params":{"name":"pipeline_close_delivery","arguments":{}}}`
	resCall := runRPC(t, s, reqCall)
	resultCall, ok := resCall["result"].(map[string]any)
	if !ok || resultCall["isError"] == true {
		t.Fatalf("pipeline_close_delivery retornou erro: %v", resCall)
	}

	// 3. Verifica se active-delivery.json foi removido ou limpo
	if data, err := os.ReadFile(stateFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err == nil && parsed["delivery_id"] != nil && parsed["delivery_id"] != "" {
			t.Errorf("active-delivery.json ainda contém delivery ativa após close: %s", string(data))
		}
	}
}

func TestMCPResourceDeliveryActive(t *testing.T) {
	tmpDir := t.TempDir()
	s := NewServer(tmpDir)

	// 1. Leitura sem delivery ativa
	reqEmpty := `{"jsonrpc":"2.0","id":90,"method":"resources/read","params":{"uri":"pipeline://delivery/active"}}`
	resEmpty := runRPC(t, s, reqEmpty)
	resultEmpty, ok := resEmpty["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em resources/read pipeline://delivery/active: %v", resEmpty)
	}
	contentsEmpty, _ := resultEmpty["contents"].([]any)
	if len(contentsEmpty) == 0 {
		t.Fatalf("contents vazio para pipeline://delivery/active")
	}
	firstEmpty, _ := contentsEmpty[0].(map[string]any)
	textEmpty, _ := firstEmpty["text"].(string)
	if !strings.Contains(strings.ToLower(textEmpty), "nenhuma") && !strings.Contains(strings.ToLower(textEmpty), "inativa") && !strings.Contains(strings.ToLower(textEmpty), "fechada") {
		t.Errorf("texto de delivery inativa inesperado: %s", textEmpty)
	}

	// 2. Leitura com delivery ativa
	stateDir := filepath.Join(tmpDir, ".pipeline-state")
	_ = os.MkdirAll(stateDir, 0755)
	activeContent := `{"delivery_id":"DEL-099","task_code":"TASK-099","opened_at":"2026-10-26T12:00:00Z","expires_at":"2026-10-26T14:00:00Z"}`
	_ = os.WriteFile(filepath.Join(stateDir, "active-delivery.json"), []byte(activeContent), 0644)

	reqActive := `{"jsonrpc":"2.0","id":91,"method":"resources/read","params":{"uri":"pipeline://delivery/active"}}`
	resActive := runRPC(t, s, reqActive)
	resultActive, ok := resActive["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em resources/read com delivery ativa: %v", resActive)
	}
	contentsActive, _ := resultActive["contents"].([]any)
	if len(contentsActive) == 0 {
		t.Fatalf("contents vazio")
	}
	firstActive, _ := contentsActive[0].(map[string]any)
	textActive, _ := firstActive["text"].(string)
	if !strings.Contains(textActive, "DEL-099") {
		t.Errorf("texto não contém DEL-099: %s", textActive)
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

	// 1. Invocação direta da função ScaffoldDelivery em projeto com require_index: false e sem INDEX.md
	delivID, reportPath, err := ScaffoldDelivery(tmpDir, "Delivery Flexível", "feat", "TASK-001")
	if err != nil {
		t.Fatalf("ScaffoldDelivery falhou em projeto com require_index: false: %v", err)
	}
	if delivID == "" {
		t.Errorf("deliveryID retornado está vazio")
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("report.md não foi criado em %s: %v", reportPath, err)
	}

	content, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("leitura de report.md falhou: %v", err)
	}
	if !strings.Contains(string(content), "Delivery Flexível") {
		t.Errorf("report.md não contém o título esperado: %s", string(content))
	}

	// 2. Invocação via servidor MCP (tool pipeline_scaffold_delivery)
	s := NewServer(tmpDir)
	req := `{"jsonrpc":"2.0","id":100,"method":"tools/call","params":{"name":"pipeline_scaffold_delivery","arguments":{"title":"Segunda Delivery Flexível","type":"feat","task_code":"TASK-002"}}}`
	res := runRPC(t, s, req)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em pipeline_scaffold_delivery: %v", res)
	}
	if result["isError"] == true {
		t.Fatalf("pipeline_scaffold_delivery retornou isError=true: %v", result)
	}
}

func TestMCPToolsRunSensors(t *testing.T) {
	tmpDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module testmcp\n\ngo 1.24\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmpDir, "calc.go"), []byte("package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n"), 0644)
	_ = os.WriteFile(filepath.Join(tmpDir, "calc_test.go"), []byte("package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"err\")\n\t}\n}\n"), 0644)

	s := NewServer(tmpDir)

	// 1. Verifica se a ferramenta pipeline_run_sensors está listada em tools/list
	reqList := `{"jsonrpc":"2.0","id":110,"method":"tools/list","params":{}}`
	resList := runRPC(t, s, reqList)
	resultList, ok := resList["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em tools/list: %v", resList)
	}

	tools, ok := resultList["tools"].([]any)
	if !ok {
		t.Fatalf("campo tools não é lista: %v", resultList)
	}

	hasSensors := false
	for _, raw := range tools {
		tool, ok := raw.(map[string]any)
		if ok && tool["name"] == "pipeline_run_sensors" {
			hasSensors = true
			schema, ok := tool["inputSchema"].(map[string]any)
			if !ok {
				t.Fatalf("inputSchema inválido para pipeline_run_sensors")
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok || props["max_output_bytes"] == nil {
				t.Errorf("inputSchema de pipeline_run_sensors deve expor 'max_output_bytes'")
			}
			break
		}
	}
	if !hasSensors {
		t.Errorf("ferramenta 'pipeline_run_sensors' não encontrada em tools/list")
	}

	// 2. Invoca pipeline_run_sensors via tools/call (com max_output_bytes)
	reqCall := `{"jsonrpc":"2.0","id":111,"method":"tools/call","params":{"name":"pipeline_run_sensors","arguments":{"dir":".","max_output_bytes":64}}}`
	resCall := runRPC(t, s, reqCall)
	resultCall, ok := resCall["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em tools/call pipeline_run_sensors: %v", resCall)
	}

	content, ok := resultCall["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("content vazio no tools/call pipeline_run_sensors: %v", resultCall)
	}

	first, ok := content[0].(map[string]any)
	if !ok || first["type"] != "text" {
		t.Fatalf("formato de content inválido: %v", content)
	}

	text, ok := first["text"].(string)
	if !ok {
		t.Fatalf("campo text não é string")
	}

	var sensorOutput map[string]any
	if err := json.Unmarshal([]byte(text), &sensorOutput); err != nil {
		t.Errorf("saída de pipeline_run_sensors não é JSON válido: %v (raw: %s)", err, text)
	}

	if _, ok := sensorOutput["overall"]; !ok {
		t.Errorf("JSON de retorno dos sensores não contém campo 'overall': %s", text)
	}
	if _, ok := sensorOutput["ok"]; !ok {
		t.Errorf("JSON de retorno dos sensores não contém campo 'ok': %s", text)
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

	// 1. Presença de pipeline_manage_modules em tools/list
	t.Run("presenca em tools/list", func(t *testing.T) {
		reqList := `{"jsonrpc":"2.0","id":120,"method":"tools/list","params":{}}`
		resList := runRPC(t, s, reqList)
		resultList, ok := resList["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/list: %v", resList)
		}

		tools, ok := resultList["tools"].([]any)
		if !ok {
			t.Fatalf("campo tools não é lista: %v", resultList)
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
			t.Fatalf("ferramenta 'pipeline_manage_modules' não encontrada em tools/list")
		}

		schema, ok := toolDef["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("inputSchema inválido para pipeline_manage_modules")
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok || props["action"] == nil {
			t.Errorf("inputSchema deve conter propriedade 'action'")
		}
	})

	// 2. tools/call com action: "list"
	t.Run("action list", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":121,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"list","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/call list: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action list retornou isError=true: %v", resultCall)
		}

		content, ok := resultCall["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("content vazio")
		}
		first := content[0].(map[string]any)
		text := first["text"].(string)

		if !strings.Contains(text, "release-ops") || !strings.Contains(text, "data-model") {
			t.Errorf("listagem de módulos não contém módulos conhecidos: %s", text)
		}
	})

	// 3. tools/call com action: "enable"
	t.Run("action enable", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":122,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"enable","module":"data-model","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/call enable: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action enable retornou isError=true: %v", resultCall)
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "data-model") {
			t.Errorf("data-model não persistido após enable: %s", string(data))
		}
	})

	// 4. tools/call com action: "disable"
	t.Run("action disable", func(t *testing.T) {
		reqCall := fmt.Sprintf(`{"jsonrpc":"2.0","id":123,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"disable","module":"release-ops","dir":%q}}}`, tmpDir)
		resCall := runRPC(t, s, reqCall)
		resultCall, ok := resCall["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/call disable: %v", resCall)
		}
		if resultCall["isError"] == true {
			t.Fatalf("action disable retornou isError=true: %v", resultCall)
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, ".pipeline-ai.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"release-ops"`) {
			t.Errorf("release-ops ainda presente após disable: %s", string(data))
		}
	})

	// 5. Chamadas de erro
	t.Run("erros modulo invalido e acao invalida", func(t *testing.T) {
		reqCallInvMod := fmt.Sprintf(`{"jsonrpc":"2.0","id":124,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"enable","module":"invalido","dir":%q}}}`, tmpDir)
		resCallInvMod := runRPC(t, s, reqCallInvMod)
		res1, _ := resCallInvMod["result"].(map[string]any)
		if res1 == nil || res1["isError"] != true {
			t.Errorf("esperava isError=true ao ativar módulo inválido")
		}

		reqCallInvAction := fmt.Sprintf(`{"jsonrpc":"2.0","id":125,"method":"tools/call","params":{"name":"pipeline_manage_modules","arguments":{"action":"invalida","dir":%q}}}`, tmpDir)
		resCallInvAction := runRPC(t, s, reqCallInvAction)
		res2, _ := resCallInvAction["result"].(map[string]any)
		if res2 == nil || res2["isError"] != true {
			t.Errorf("esperava isError=true com action desconhecida")
		}
	})
}

func TestMCPToolsRunPipeline(t *testing.T) {
	tmpDir := t.TempDir()

	writeMCPFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir falhou: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write falhou: %v", err)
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

	// 1. tools/list contém pipeline_run_pipeline
	t.Run("tools/list contem pipeline_run_pipeline", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":100,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("tools ausente: %v", result)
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
					t.Errorf("ferramenta pipeline_run_pipeline sem descrição")
				}
				schema, ok := tool["inputSchema"].(map[string]any)
				if !ok {
					t.Fatalf("inputSchema inválido para pipeline_run_pipeline")
				}
				props, ok := schema["properties"].(map[string]any)
				if !ok || props["max_output_bytes"] == nil {
					t.Errorf("inputSchema de pipeline_run_pipeline deve expor 'max_output_bytes'")
				}
				break
			}
		}
		if !found {
			t.Fatalf("ferramenta pipeline_run_pipeline não encontrada em tools/list")
		}
	})

	// 2. tools/call executa pipeline_run_pipeline retornando JSON estruturado
	t.Run("tools/call pipeline_run_pipeline", func(t *testing.T) {
		callReq := fmt.Sprintf(`{"jsonrpc":"2.0","id":101,"method":"tools/call","params":{"name":"pipeline_run_pipeline","arguments":{"dir":%q,"no_git":true,"max_output_bytes":128}}}`, tmpDir)
		res := runRPC(t, s, callReq)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente no tools/call: %v", res)
		}
		content, ok := result["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("content ausente ou vazio: %v", result)
		}
		first, ok := content[0].(map[string]any)
		if !ok {
			t.Fatalf("primeiro item de content inválido: %v", content)
		}
		text, _ := first["text"].(string)
		if text == "" {
			t.Fatalf("text vazio em content[0]: %v", first)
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
			t.Fatalf("text retornado não é JSON válido: %v, raw:\n%s", err, text)
		}
		if parsed.Overall != "PASS" || !parsed.OK {
			t.Errorf("overall = %q, ok = %v, esperado PASS/true", parsed.Overall, parsed.OK)
		}
	})
}

func TestMCPToolsValidateHandoff(t *testing.T) {
	s := NewServer(".")

	// 1. tools/list contém pipeline_validate_handoff
	t.Run("tools/list contem pipeline_validate_handoff", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":110,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("tools ausente: %v", result)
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
					t.Errorf("ferramenta pipeline_validate_handoff sem descricao")
				}
				break
			}
		}
		if !found {
			t.Fatalf("ferramenta pipeline_validate_handoff nao encontrada em tools/list")
		}
	})

	validHandoff := "DE: architecture-guardrails\n" +
		"PARA: test-writer\n" +
		"DELIVERY_ID: DEL-018\n" +
		"STATUS: ok\n" +
		"ESCOPO: internal/handoff\n" +
		"ARQUIVOS: internal/handoff/handoff_test.go\n" +
		"CONFIRMADO: go test ./... PASS\n" +
		"ASSUNCOES: nenhuma\n" +
		"RISCOS: nenhum\n" +
		"SINAIS:\n" +
		"  SECURITY: nao\n" +
		"  SUPPLY_CHAIN: nao\n" +
		"  MIGRATION: nao\n" +
		"  PERFORMANCE: nao\n" +
		"PROXIMO: dev-implementation\n" +
		"MOTIVO: implementacao TDD"

	invalidHandoff := "DE: architecture-guardrails\n" +
		"PARA: test-writer\n" +
		"DELIVERY_ID: DEL-018\n" +
		"STATUS: status-invalido\n" +
		"CONFIRMADO: tudo certo\n" +
		"PROXIMO: dev-implementation\n" +
		"MOTIVO: teste"

	// 2. tools/call com handoff valido
	t.Run("tools/call com handoff valido", func(t *testing.T) {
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
			t.Fatalf("result ausente no tools/call: %v", res)
		}
		if result["isError"] == true {
			t.Errorf("esperava isError=false para handoff valido, obteve true: %v", result)
		}
		content, ok := result["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("content ausente ou vazio: %v", result)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		var parsed struct {
			Valid  bool     `json:"valid"`
			Errors []string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("resposta nao e JSON de validacao valido: %v; raw:\n%s", err, text)
		}
		if !parsed.Valid {
			t.Errorf("parsed.Valid = false para handoff valido, erros: %v", parsed.Errors)
		}
	})

	// 3. tools/call com handoff invalido
	t.Run("tools/call com handoff invalido", func(t *testing.T) {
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
			t.Fatalf("result ausente no tools/call: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("esperava isError=true para handoff invalido: %v", result)
		}
	})
}

func TestMCPToolsGetMetrics(t *testing.T) {
	dir := t.TempDir()
	s := NewServer(dir)

	// 1. tools/list contém pipeline_get_metrics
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
		t.Fatal("pipeline_get_metrics não encontrado em tools/list")
	}

	// 2. tools/call pipeline_get_metrics em diretório vazio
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
		t.Fatalf("esperava isError=false para pipeline_get_metrics: %v", callResult)
	}
}

func TestMCPToolsGetDashboardHTML(t *testing.T) {
	dir := t.TempDir()
	s := NewServer(dir)

	// 1. tools/list contém pipeline_get_dashboard_html
	listPayload := `{"jsonrpc":"2.0","id":130,"method":"tools/list"}`
	res := runRPC(t, s, listPayload)
	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result inválido no tools/list: %v", res)
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("tools inválido no tools/list: %v", result)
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
		t.Fatal("pipeline_get_dashboard_html não encontrado em tools/list")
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
		t.Fatalf("esperava result em tools/call pipeline_get_dashboard_html, obteve: %v", callRes)
	}
	if callResult["isError"] == true {
		t.Fatalf("esperava isError=false para pipeline_get_dashboard_html: %v", callResult)
	}
	content, ok := callResult["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("esperava content no retorno do dashboard HTML: %v", callResult)
	}
	firstItem, _ := content[0].(map[string]any)
	htmlText, _ := firstItem["text"].(string)
	if !strings.Contains(htmlText, "<html") {
		t.Errorf("conteúdo retornado não contém tag <html: %q", htmlText)
	}
}

func TestMCPEvalSemanticTool(t *testing.T) {
	s := NewServer(".")

	t.Run("tools/list lista pipeline_eval_semantic com schemas validos", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":140,"method":"tools/list"}`
		res := runRPC(t, s, req)
		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/list: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("tools ausente em tools/list: %v", result)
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
			t.Fatalf("ferramenta pipeline_eval_semantic não encontrada em tools/list")
		}

		schema, ok := found["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("inputSchema ausente em pipeline_eval_semantic")
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("properties ausente em inputSchema")
		}
		if _, ok := props["state"]; !ok {
			t.Errorf("campo state ausente nas properties")
		}
		if _, ok := props["question"]; !ok {
			t.Errorf("campo question ausente nas properties")
		}
	})

	t.Run("tools/call com parametros invalidos", func(t *testing.T) {
		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "sem state", args: map[string]any{"question": "ok?"}},
			{name: "state vazio", args: map[string]any{"state": "", "question": "ok?"}},
			{name: "sem question", args: map[string]any{"state": "var a = 1"}},
			{name: "question vazia", args: map[string]any{"state": "var a = 1", "question": ""}},
			{name: "mode choice com menos de 2 choices", args: map[string]any{"state": "var a = 1", "question": "tipo?", "mode": "choice", "choices": []any{"unica"}}},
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
					t.Fatalf("esperava result em tools/call, obteve: %v", callRes)
				}
				if callResult["isError"] != true {
					t.Errorf("esperava isError=true para argumentos inválidos: %v", tt.args)
				}
			})
		}
	})

	t.Run("tools/call quando API nao configurada", func(t *testing.T) {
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
					"question": "o código é válido?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok {
			t.Fatalf("esperava result em tools/call, obteve: %v", callRes)
		}
		content, ok := callResult["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("esperava content no retorno informativo, obteve: %v", callResult)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(strings.ToLower(text), "configur") && !strings.Contains(strings.ToLower(text), "endpoint") {
			t.Errorf("esperava mensagem informativa sobre sensor não configurado, obteve: %q", text)
		}
	})

	t.Run("tools/call com mock server httptest e resposta 200", func(t *testing.T) {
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
				"reason": "critérios atendidos",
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
					"question":  "possui declaração de pacote?",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok {
			t.Fatalf("esperava result em tools/call, obteve: %v", callRes)
		}
		if callResult["isError"] == true {
			t.Fatalf("esperava isError=false para mock server válido: %v", callResult)
		}
		content, ok := callResult["content"].([]any)
		if !ok || len(content) == 0 {
			t.Fatalf("esperava content no retorno, obteve: %v", callResult)
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, "critérios atendidos") || !strings.Contains(text, "0.94") {
			t.Errorf("conteúdo retornado não reflete a decisão: %q", text)
		}
	})

	t.Run("tools/call seguranca SEC-01 token redaction", func(t *testing.T) {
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
				t.Fatalf("SEC-01 violação no MCP: token secreto exposto em text: %s", text)
			}
		}
	})

	t.Run("tools/call seguranca SEC-02 limite maximo de state 512KB", func(t *testing.T) {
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
					"question": "grande?",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, _ := callRes["result"].(map[string]any)
		if callResult["isError"] != true {
			t.Errorf("SEC-02: esperava isError=true para state excedendo 512KB")
		}
		content, _ := callResult["content"].([]any)
		if len(content) > 0 {
			first, _ := content[0].(map[string]any)
			text, _ := first["text"].(string)
			if !strings.Contains(strings.ToLower(text), "tamanho") && !strings.Contains(strings.ToLower(text), "limite") && !strings.Contains(strings.ToLower(text), "512") && !strings.Contains(strings.ToLower(text), "large") {
				t.Errorf("SEC-02: esperava menção ao limite de tamanho do state, obteve: %s", text)
			}
		}
	})

	t.Run("tools/call com mode choice e choices validos", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"selected": "feature",
				"confidence": 0.93,
				"options": {"feature": 0.93, "bugfix": 0.07},
				"reason": "Nova capacidade adicionada",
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
					"question":  "Classifique a mudança",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("esperava sucesso em pipeline_eval_semantic mode=choice, obteve: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, `"selected": "feature"`) {
			t.Errorf("resposta não contém selected=\"feature\": %s", text)
		}
	})

	t.Run("tools/call com mode score e max_score", func(t *testing.T) {
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"score": 8.8,
				"max_score": 10.0,
				"reason": "Boa legibilidade",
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
					"question":  "Avalie a legibilidade",
					"threshold": 0.8,
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		callRes := runRPC(t, s, string(reqBytes))
		callResult, ok := callRes["result"].(map[string]any)
		if !ok || callResult["isError"] == true {
			t.Fatalf("esperava sucesso em pipeline_eval_semantic mode=score, obteve: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, `"score": 8.8`) {
			t.Errorf("resposta não contém score=8.8: %s", text)
		}
	})

	t.Run("tools/call com preset yagni sem question explicita", func(t *testing.T) {
		var receivedBody bytes.Buffer
		mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(&receivedBody, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"decision": true,
				"confidence": 0.96,
				"reason": "Implementação direta e minimalista",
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
			t.Fatalf("esperava sucesso em pipeline_eval_semantic com preset=yagni, obteve: %v", callRes)
		}
		if !strings.Contains(strings.ToLower(receivedBody.String()), "yagni") {
			t.Errorf("payload enviado ao sensor não contém pergunta do preset yagni: %s", receivedBody.String())
		}
	})
}

func TestMCPToolsListDebt(t *testing.T) {
	tmpDir := t.TempDir()
	goCode := `package store

// shortcut: cache em memória sem LRU | upgrade: adicionar evicção acima de 50k itens
type Cache struct{}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "cache.go"), []byte(goCode), 0644); err != nil {
		t.Fatal(err)
	}

	s := NewServer(tmpDir)

	t.Run("tools/list contem pipeline_list_debt", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":160,"method":"tools/list"}`
		res := runRPC(t, s, req)
		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/list: %v", res)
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
			t.Fatalf("ferramenta pipeline_list_debt não encontrada em tools/list")
		}
	})

	t.Run("tools/call pipeline_list_debt retorna inventario JSON", func(t *testing.T) {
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
			t.Fatalf("pipeline_list_debt retornou erro: %v", callRes)
		}
		content, _ := callResult["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("content vazio em pipeline_list_debt")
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
			t.Fatalf("retorno de pipeline_list_debt não é JSON válido: %v; raw: %s", err, text)
		}
		if summary.Total != 1 || len(summary.Items) != 1 {
			t.Fatalf("summary.Total = %d, len(Items) = %d, esperado 1/1", summary.Total, len(summary.Items))
		}
		if summary.Items[0].File != "cache.go" || summary.Items[0].Limit != "cache em memória sem LRU" {
			t.Errorf("Items[0] inesperado: %+v", summary.Items[0])
		}
	})
}

func TestMCPGeminiProviderAndCatalogRouting(t *testing.T) {
	t.Run("pipeline_eval_semantic com provider gemini", func(t *testing.T) {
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
			t.Fatalf("pipeline_eval_semantic retornou erro: %v", res)
		}

		if capturedReq.Header.Get("x-goog-api-key") != apiKey {
			t.Errorf("Header x-goog-api-key = %q, esperado %q", capturedReq.Header.Get("x-goog-api-key"), apiKey)
		}

		var payload map[string]any
		if err := json.Unmarshal(capturedBody, &payload); err != nil {
			t.Fatalf("Body enviado ao mock não é JSON: %v", err)
		}
		genCfg, ok := payload["generationConfig"].(map[string]any)
		if !ok {
			t.Fatalf("generationConfig ausente: %v", payload)
		}
		thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]any)
		if !ok || thinkingCfg["thinkingLevel"] != "low" {
			t.Errorf("thinkingLevel esperado 'low', obteve: %v", thinkingCfg)
		}

		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("content vazio")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)
		if !strings.Contains(text, "true") && !strings.Contains(text, "0.93") {
			t.Errorf("resultado não contém decisão/confiança esperada: %s", text)
		}
	})

	t.Run("resources/read em pipeline://catalog inclui informacao de model routing", func(t *testing.T) {
		s := NewServer("../..")
		req := `{"jsonrpc":"2.0","id":101,"method":"resources/read","params":{"uri":"pipeline://catalog"}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente no resources/read: %v", res)
		}
		contents, ok := result["contents"].([]any)
		if !ok || len(contents) == 0 {
			t.Fatalf("contents vazio no resources/read: %v", result)
		}
		first, ok := contents[0].(map[string]any)
		if !ok {
			t.Fatalf("formato de content inválido: %v", contents)
		}
		text, _ := first["text"].(string)
		if !strings.Contains(text, "gemini-4-hydrogen-") {
			t.Errorf("catálogo de skills não inclui informação de model routing (esperado 'gemini-4-hydrogen-'):\n%s", text)
		}
	})
}

func TestMCPHelpfulErrors(t *testing.T) {
	t.Run("pipeline_eval_semantic sem state retorna erro estruturado", func(t *testing.T) {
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
			t.Fatalf("result ausente: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("isError = %v, esperado true", result["isError"])
		}
		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("content vazio")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		if !strings.HasPrefix(text, "ERRO:") {
			t.Errorf("texto do erro deve começar com 'ERRO:', obteve:\n%s", text)
		}
		for _, want := range []string{"Causa:", "Dica:", "Comando sugerido:"} {
			if !strings.Contains(text, want) {
				t.Errorf("texto do erro deve conter %q, obteve:\n%s", want, text)
			}
		}
	})

	t.Run("pipeline_manage_modules com module invalido orienta action list", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, ".pipeline-ai.json")
		if err := os.WriteFile(cfgPath, []byte(`{"project_name":"test","project_type":"cli","protected_paths":["cmd/"],"editor_agents":["dev-implementation"]}`), 0o644); err != nil {
			t.Fatalf("erro ao criar .pipeline-ai.json de teste: %v", err)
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
					"module": "invalido",
				},
			},
		}
		reqBytes, _ := json.Marshal(callPayload)
		res := runRPC(t, s, string(reqBytes))

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente: %v", res)
		}
		if result["isError"] != true {
			t.Errorf("isError = %v, esperado true", result["isError"])
		}
		content, _ := result["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("content vazio")
		}
		first, _ := content[0].(map[string]any)
		text, _ := first["text"].(string)

		if !strings.Contains(text, "Dica:") {
			t.Errorf("texto do erro deve conter 'Dica:', obteve:\n%s", text)
		}
		if !strings.Contains(text, "list") {
			t.Errorf("texto do erro deve orientar action 'list', obteve:\n%s", text)
		}
	})
}

func TestMCPRoutingResourceAndSemanticGate(t *testing.T) {
	s := NewServer("../..")

	t.Run("resources/read em pipeline://routing retorna JSON valido com default_model e skills", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":301,"method":"resources/read","params":{"uri":"pipeline://routing"}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em resources/read pipeline://routing: %v", res)
		}
		contents, ok := result["contents"].([]any)
		if !ok || len(contents) == 0 {
			t.Fatalf("contents vazio em pipeline://routing: %v", result)
		}
		first, ok := contents[0].(map[string]any)
		if !ok {
			t.Fatalf("formato de content inválido: %v", contents)
		}
		if first["mimeType"] != "application/json" {
			t.Errorf("mimeType = %v, esperado %q", first["mimeType"], "application/json")
		}
		text, _ := first["text"].(string)
		var routing struct {
			DefaultModel string            `json:"default_model"`
			Skills       map[string]string `json:"skills"`
		}
		if err := json.Unmarshal([]byte(text), &routing); err != nil {
			t.Fatalf("texto de pipeline://routing não é JSON válido: %v\nraw:\n%s", err, text)
		}
		if strings.TrimSpace(routing.DefaultModel) == "" {
			t.Errorf("default_model vazio em pipeline://routing")
		}
		if routing.Skills["docs-update"] != "gemini-4-hydrogen-low" {
			t.Errorf("skills[\"docs-update\"] = %q, esperado %q", routing.Skills["docs-update"], "gemini-4-hydrogen-low")
		}
		if routing.Skills["code-reviewer"] != "gemini-4-hydrogen-high" {
			t.Errorf("skills[\"code-reviewer\"] = %q, esperado %q", routing.Skills["code-reviewer"], "gemini-4-hydrogen-high")
		}
	})

	t.Run("tools/list expoe semantic_gate em pipeline_run_pipeline", func(t *testing.T) {
		req := `{"jsonrpc":"2.0","id":302,"method":"tools/list","params":{}}`
		res := runRPC(t, s, req)

		result, ok := res["result"].(map[string]any)
		if !ok {
			t.Fatalf("result ausente em tools/list: %v", res)
		}
		tools, ok := result["tools"].([]any)
		if !ok {
			t.Fatalf("tools ausente em tools/list: %v", result)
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
				t.Fatalf("inputSchema inválido em pipeline_run_pipeline")
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok || props["semantic_gate"] == nil {
				t.Errorf("inputSchema de pipeline_run_pipeline deve expor 'semantic_gate'")
			}
			break
		}
		if !found {
			t.Fatalf("ferramenta pipeline_run_pipeline não encontrada em tools/list")
		}
	})
}

func TestMCPIncludeVulnSchema(t *testing.T) {
	s := NewServer(t.TempDir())
	req := `{"jsonrpc":"2.0","id":310,"method":"tools/list","params":{}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em tools/list: %v", res)
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("tools ausente em tools/list: %v", result)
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
			t.Fatalf("inputSchema inválido em %s", name)
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok || props["include_vuln"] == nil {
			t.Errorf("inputSchema de %s deve expor a propriedade 'include_vuln'", name)
		}
	}

	for name, found := range requiredTools {
		if !found {
			t.Errorf("ferramenta %q não encontrada em tools/list", name)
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
		t.Fatalf("erro ao criar .pipeline-ai.json: %v", err)
	}

	s := NewServer(tmpDir)
	req := `{"jsonrpc":"2.0","id":320,"method":"resources/read","params":{"uri":"pipeline://routing"}}`
	res := runRPC(t, s, req)

	result, ok := res["result"].(map[string]any)
	if !ok {
		t.Fatalf("result ausente em resources/read pipeline://routing: %v", res)
	}
	contents, ok := result["contents"].([]any)
	if !ok || len(contents) == 0 {
		t.Fatalf("contents vazio em pipeline://routing: %v", result)
	}
	first, ok := contents[0].(map[string]any)
	if !ok {
		t.Fatalf("formato de content inválido: %v", contents)
	}
	text, _ := first["text"].(string)

	var routing struct {
		RoutingProfile string            `json:"routing_profile"`
		DefaultModel   string            `json:"default_model"`
		Skills         map[string]string `json:"skills"`
	}
	if err := json.Unmarshal([]byte(text), &routing); err != nil {
		t.Fatalf("texto de pipeline://routing não é JSON válido: %v\nraw:\n%s", err, text)
	}

	if routing.RoutingProfile != "neon" {
		t.Errorf("routing_profile = %q, esperado %q", routing.RoutingProfile, "neon")
	}
	if routing.Skills["dev-implementation"] != "gemini-4-neon" {
		t.Errorf("skills[\"dev-implementation\"] = %q, esperado %q", routing.Skills["dev-implementation"], "gemini-4-neon")
	}
	if routing.Skills["pr-resolver"] != "gemini-4-neon" {
		t.Errorf("skills[\"pr-resolver\"] = %q, esperado %q", routing.Skills["pr-resolver"], "gemini-4-neon")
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
			name:     "SEC-03 provider kronk com api_key sobrescrito redige KRONK_API_KEY",
			provider: "kronk",
		},
		{
			name:     "SEC-03 provider gemini com api_key sobrescrito tambem redige KRONK_API_KEY",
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
				t.Fatalf("falha ao serializar payload MCP: %v", err)
			}
			res := runRPC(t, s, string(reqBytes))

			result, ok := res["result"].(map[string]any)
			if !ok {
				t.Fatalf("result ausente na resposta MCP: %v", res)
			}
			if result["isError"] != true {
				t.Fatalf("esperava isError=true para erro upstream, obteve: %v", result)
			}
			content, _ := result["content"].([]any)
			if len(content) == 0 {
				t.Fatalf("content vazio na resposta de erro MCP: %v", result)
			}
			first, _ := content[0].(map[string]any)
			text, _ := first["text"].(string)

			if strings.Contains(text, envKronkSecret) {
				t.Errorf("SEC-03 violação: KRONK_API_KEY vazou no erro MCP:\n%s", text)
			}
			if strings.Contains(text, overrideKey) {
				t.Errorf("SEC-03 violação: api_key sobrescrita vazou no erro MCP:\n%s", text)
			}
			if !strings.Contains(text, "[REDACTED]") {
				t.Errorf("esperava marcador [REDACTED] no erro MCP sanitizado, obteve:\n%s", text)
			}
		})
	}
}
