package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/config"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/dashboard"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/debt"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/doctor"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/handoff"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/metrics"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/runner"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/scaffold"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/sensor/semantic"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/state"
	"github.com/rodrigodosanjosoliveira/pipeline-ai/internal/validate"
)

// Server representa o servidor MCP do pipeline-ai sobre transporte stdio JSON-RPC 2.0.
type Server struct {
	RootDir string
}

// NewServer inicializa um novo servidor MCP.
func NewServer(rootDir string) *Server {
	if rootDir == "" {
		rootDir = "."
	}
	return &Server{RootDir: rootDir}
}

// ServeStream processa requisições JSON-RPC linha a linha até encontrar EOF.
func (s *Server) ServeStream(in io.Reader, out, errOut io.Writer) error {
	scanner := bufio.NewScanner(in)
	buf := make([]byte, 1024*1024)
	scanner.Buffer(buf, 10*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.sendError(out, nil, CodeParseError, "erro ao decodificar JSON")
			continue
		}

		s.handleRequest(&req, out, errOut)
	}

	return scanner.Err()
}

func (s *Server) handleRequest(req *Request, out, errOut io.Writer) {
	isNotification := req.ID == nil

	switch req.Method {
	case "initialize":
		res := map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "pipeline-ai",
				"version": "v0.15.0",
			},
		}
		s.sendResult(out, req.ID, res)

	case "notifications/initialized":
		return

	case "ping":
		s.sendResult(out, req.ID, map[string]any{})

	case "resources/list":
		s.handleResourcesList(req, out)

	case "resources/read":
		s.handleResourcesRead(req, out)

	case "tools/list":
		s.handleToolsList(req, out)

	case "tools/call":
		s.handleToolsCall(req, out, errOut)

	default:
		if !isNotification {
			s.sendError(out, req.ID, CodeMethodNotFound, fmt.Sprintf("método não encontrado: %s", req.Method))
		}
	}
}

func (s *Server) handleResourcesList(req *Request, out io.Writer) {
	resources := []Resource{
		{
			URI:         "pipeline://invariants",
			Name:        "Invariantes Globais do Projeto",
			Description: "Regras inegociáveis de arquitetura e governança do projeto",
			MimeType:    "text/markdown",
		},
		{
			URI:         "pipeline://active-delivery",
			Name:        "Delivery Ativa",
			Description: "Status da delivery mais recente registrada no INDEX.md",
			MimeType:    "text/markdown",
		},
		{
			URI:         "pipeline://catalog",
			Name:        "Catálogo de Skills",
			Description: "Lista de skills nativas em .agents/skills",
			MimeType:    "text/markdown",
		},
		{
			URI:         "pipeline://delivery/active",
			Name:        "Delivery Ativa (Estado)",
			Description: "Metadados e expiração da delivery atualmente ativa",
			MimeType:    "application/json",
		},
		{
			URI:         "pipeline://routing",
			Name:        "Roteamento de Modelos por Skill",
			Description: "Mapeamento de skills para modelos Gemini recomendados",
			MimeType:    "application/json",
		},
	}
	s.sendResult(out, req.ID, map[string]any{"resources": resources})
}

func (s *Server) handleResourcesRead(req *Request, out io.Writer) {
	var params struct {
		URI string `json:"uri"`
	}
	_ = json.Unmarshal(req.Params, &params)

	switch params.URI {
	case "pipeline://invariants":
		var text string
		candidates := []string{
			filepath.Join(s.RootDir, "docs-ai", "01-INVARIANTES-GLOBAIS.md"),
			filepath.Join(s.RootDir, ".agents", "rules", "invariants.md"),
			filepath.Join(s.RootDir, "AGENTS.md"),
		}
		for _, p := range candidates {
			if data, err := os.ReadFile(p); err == nil {
				text = string(data)
				break
			}
		}
		s.sendResult(out, req.ID, ReadResourceResult{
			Contents: []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "text/markdown",
					Text:     text,
				},
			},
		})

	case "pipeline://active-delivery":
		var text strings.Builder
		indexFile := filepath.Join(s.RootDir, "docs-ai", "deliveries", "INDEX.md")
		if data, err := os.ReadFile(indexFile); err == nil {
			text.WriteString("# Índice de Deliveries\n\n")
			text.WriteString(string(data))
		}
		s.sendResult(out, req.ID, ReadResourceResult{
			Contents: []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "text/markdown",
					Text:     text.String(),
				},
			},
		})

	case "pipeline://catalog":
		var text strings.Builder
		text.WriteString("# Catálogo de Skills Nativas (.agents/skills)\n\n")
		skillsDir := filepath.Join(s.RootDir, ".agents", "skills")
		cfg, _ := config.Load(s.RootDir)
		if entries, err := os.ReadDir(skillsDir); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					model := cfg.ResolveSkillModel(e.Name())
					text.WriteString(fmt.Sprintf("- **%s** (model: %s)\n", e.Name(), model))
				}
			}
		}
		s.sendResult(out, req.ID, ReadResourceResult{
			Contents: []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "text/markdown",
					Text:     text.String(),
				},
			},
		})

	case "pipeline://delivery/active":
		del, err := state.Get(s.RootDir)
		var text string
		if err != nil || del == nil {
			text = `{"active":false,"status":"inativa","message":"nenhuma delivery ativa no momento"}`
		} else {
			active, _ := state.IsActive(s.RootDir)
			status := "active"
			if !active {
				status = "expired"
			}
			outMap := map[string]any{
				"active":      active,
				"status":      status,
				"delivery_id": del.DeliveryID,
				"task_code":   del.TaskCode,
				"opened_at":   del.OpenedAt.Format(time.RFC3339),
				"expires_at":  del.ExpiresAt.Format(time.RFC3339),
			}
			data, _ := json.MarshalIndent(outMap, "", "  ")
			text = string(data)
		}
		s.sendResult(out, req.ID, ReadResourceResult{
			Contents: []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "application/json",
					Text:     text,
				},
			},
		})

	case "pipeline://routing":
		effectiveProfile := "hydrogen"
		var cfg *config.Config
		if loaded, err := config.Load(s.RootDir); err == nil && loaded != nil {
			cfg = loaded
			if p := strings.ToLower(strings.TrimSpace(cfg.RoutingProfile)); p != "" {
				effectiveProfile = p
			}
		}
		skills := config.ModelRoutingForProfile(effectiveProfile)
		if cfg != nil {
			for k, v := range cfg.ModelRouting {
				if trimmed := strings.TrimSpace(v); trimmed != "" {
					skills[k] = trimmed
				}
			}
		}
		defaultModel := "gemini-4-hydrogen-medium"
		if effectiveProfile == "neon" || effectiveProfile == "carbon" {
			defaultModel = "gemini-4-neon"
		}
		payload := struct {
			RoutingProfile string            `json:"routing_profile"`
			DefaultModel   string            `json:"default_model"`
			Skills         map[string]string `json:"skills"`
		}{
			RoutingProfile: effectiveProfile,
			DefaultModel:   defaultModel,
			Skills:         skills,
		}
		data, _ := json.MarshalIndent(payload, "", "  ")
		s.sendResult(out, req.ID, ReadResourceResult{
			Contents: []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "application/json",
					Text:     string(data),
				},
			},
		})

	default:
		s.sendError(out, req.ID, CodeInvalidParams, fmt.Sprintf("recurso não encontrado: %s", params.URI))
	}
}

func (s *Server) handleToolsList(req *Request, out io.Writer) {
	tools := []Tool{
		{
			Name:        "pipeline_doctor",
			Description: "Executa o diagnóstico completo do ambiente local e integridade do projeto (.pipeline-ai.json, Go 1.24+, git, gh, hooks, skills).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser verificado (padrão: raiz atual)",
					},
				},
			},
		},
		{
			Name:        "pipeline_validate",
			Description: "Valida o relatório de entrega (report.md) e as salvaguardas de git e segurança antes do commit ou PR.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"report_path": map[string]any{
						"type":        "string",
						"description": "Caminho do arquivo report.md da delivery a ser validado",
					},
					"no_git": map[string]any{
						"type":        "boolean",
						"description": "Se verdadeiro, desativa a validação do git diff contra a base_ref",
					},
					"base_ref": map[string]any{
						"type":        "string",
						"description": "Referência base do git para comparação (ex: origin/main)",
					},
				},
				"required": []string{"report_path"},
			},
		},
		{
			Name:        "pipeline_scaffold_delivery",
			Description: "Inicializa o esqueleto de uma nova entrega: cria docs-ai/deliveries/DEL-NNN/report.md com seções obrigatórias e registra no INDEX.md.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "Título descritivo da nova delivery",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "Tipo da entrega (feat, bugfix, refactor, chore, docs)",
						"enum":        []string{"feat", "bugfix", "refactor", "chore", "docs"},
					},
					"task_code": map[string]any{
						"type":        "string",
						"description": "Código da tarefa (opcional, padrão: TASK-NNN)",
					},
				},
				"required": []string{"title", "type"},
			},
		},
		{
			Name:        "pipeline_sync_skills",
			Description: "Sincroniza skills, regras e hooks em .agents/ a partir dos templates embutidos da CLI.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser sincronizado (padrão: raiz atual)",
					},
				},
			},
		},
		{
			Name:        "pipeline_close_delivery",
			Description: "Fecha a delivery ativa no repositório",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "pipeline_run_sensors",
			Description: "Executa os sensores de qualidade (fmt, vet, test) com saída estruturada e salvaguarda contra falsos positivos.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser analisado (padrão: raiz atual)",
					},
					"max_output_bytes": map[string]any{
						"type":        "integer",
						"description": "Limite máximo de bytes da saída por sensor (padrão: 8192)",
					},
					"include_vuln": map[string]any{
						"type":        "boolean",
						"description": "Executa auditoria de vulnerabilidades (govulncheck ./...) como 4º sensor",
					},
				},
			},
		},
		{
			Name:        "pipeline_manage_modules",
			Description: "Gerencia módulos opcionais do pipeline-ai (.pipeline-ai.json): listar, ativar ou desativar.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type":        "string",
						"description": "Ação a executar: 'list', 'enable' ou 'disable'",
						"enum":        []string{"list", "enable", "disable"},
					},
					"module": map[string]any{
						"type":        "string",
						"description": "Nome do módulo opcional a ativar ou desativar",
					},
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto (padrão: raiz atual)",
					},
				},
				"required": []string{"action"},
			},
		},
		{
			Name:        "pipeline_run_pipeline",
			Description: "Executa a suíte integrada de gates de governança e qualidade (doctor, sensor, validate).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser analisado (padrão: raiz atual)",
					},
					"delivery": map[string]any{
						"type":        "string",
						"description": "ID da delivery a validar (ex: DEL-001)",
					},
					"report": map[string]any{
						"type":        "string",
						"description": "Caminho do relatório de delivery a validar",
					},
					"no_git": map[string]any{
						"type":        "boolean",
						"description": "Pula verificações dependentes do git",
					},
					"base_ref": map[string]any{
						"type":        "string",
						"description": "Referência git base para validação de diff",
					},
					"max_output_bytes": map[string]any{
						"type":        "integer",
						"description": "Limite máximo de bytes da saída dos sensores (padrão: 8192)",
					},
					"include_vuln": map[string]any{
						"type":        "boolean",
						"description": "Inclui auditoria govulncheck no estágio de sensores",
					},
					"semantic_gate": map[string]any{
						"type":        "boolean",
						"description": "Executa gate semântico opcional (YAGNI) após validação",
					},
				},
			},
		},
		{
			Name:        "pipeline_validate_handoff",
			Description: "Valida a integridade, presença de evidências reais e regras de contrato de um bloco de handoff entre agentes/skills.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": map[string]any{
						"type":        "string",
						"description": "Conteúdo textual bruto do handoff a ser validado",
					},
					"file": map[string]any{
						"type":        "string",
						"description": "Caminho do arquivo contendo o bloco de handoff",
					},
				},
			},
		},
		{
			Name:        "pipeline_get_metrics",
			Description: "Obtém as métricas de engenharia e governança DORA e o resumo de entregas do projeto.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser analisado (padrão: raiz atual)",
					},
					"window_days": map[string]any{
						"type":        "number",
						"description": "Janela temporal de cálculo em dias (opcional)",
					},
				},
			},
		},
		{
			Name:        "pipeline_get_dashboard_html",
			Description: "Gera o dashboard HTML interativo, autocontido e responsivo com métricas DORA, histórico de entregas e governança do pipeline.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser analisado (padrão: raiz atual)",
					},
				},
			},
		},
		{
			Name:        "pipeline_eval_semantic",
			Description: "Submete uma avaliação semântica calibrada para o modelo System One (Jev), suportando modos noul (booleano), choice (múltipla escolha) e score (pontuação contínua).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state": map[string]any{
						"type":        "string",
						"description": "Conteúdo de código ou estado semântico a ser avaliado",
					},
					"question": map[string]any{
						"type":        "string",
						"description": "Pergunta ou critério de verificação semântica",
					},
					"preset": map[string]any{
						"type":        "string",
						"description": "Preset semântico calibrado opcional (ex: 'yagni', 'minimalism', 'ponytail')",
					},
					"threshold": map[string]any{
						"type":        "number",
						"description": "Score mínimo de confiança requerido (0.0 a 1.0, padrão 0.8)",
					},
					"mode": map[string]any{
						"type":        "string",
						"description": "Modo de avaliação: 'noul', 'choice' ou 'score' (padrão 'noul')",
						"enum":        []string{"noul", "choice", "score"},
					},
					"choices": map[string]any{
						"type":        "array",
						"description": "Lista de opções permitidas quando mode='choice' (mínimo 2 opções)",
						"items": map[string]any{
							"type": "string",
						},
					},
					"max_score": map[string]any{
						"type":        "number",
						"description": "Pontuação máxima quando mode='score' (padrão 10.0)",
					},
					"endpoint": map[string]any{
						"type":        "string",
						"description": "Endpoint HTTP do sensor semântico (opcional)",
					},
					"api_key": map[string]any{
						"type":        "string",
						"description": "Chave de autenticação da API semântica (opcional)",
					},
					"provider": map[string]any{
						"type":        "string",
						"description": "Provider semântico ('jev', 'gemini' ou 'kronk', padrão inferido ou 'jev')",
						"enum":        []string{"jev", "gemini", "kronk"},
					},
					"model": map[string]any{
						"type":        "string",
						"description": "Modelo para avaliação semântica quando provider='gemini' (padrão gemini-4-hydrogen-low)",
					},
					"thinking_level": map[string]any{
						"type":        "string",
						"description": "Nível de thinking para gemini ('low', 'medium', 'high', padrão 'low')",
						"enum":        []string{"low", "medium", "high"},
					},
				},
				"required": []string{"state"},
			},
		},
		{
			Name:        "pipeline_list_debt",
			Description: "Lista o inventário de atalhos deliberados (// shortcut:) com seus limites conhecidos e gatilhos de evolução.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Diretório raiz do projeto a ser analisado (padrão: raiz atual)",
					},
				},
			},
		},
	}

	s.sendResult(out, req.ID, map[string]any{
		"tools": tools,
	})
}

func (s *Server) handleToolsCall(req *Request, out, errOut io.Writer) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.sendError(out, req.ID, CodeInvalidParams, "parâmetros inválidos para tools/call")
		return
	}

	switch params.Name {
	case "pipeline_doctor":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		var buf bytes.Buffer
		code := doctor.Run(targetDir, &buf, errOut)
		isError := code != 0

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: buf.String(),
				},
			},
			IsError: isError,
		})

	case "pipeline_validate":
		reportPath, _ := params.Arguments["report_path"].(string)
		if strings.TrimSpace(reportPath) == "" {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: parâmetro 'report_path' é obrigatório",
					},
				},
				IsError: true,
			})
			return
		}

		if !filepath.IsAbs(reportPath) {
			reportPath = filepath.Join(s.RootDir, reportPath)
		}

		noGit, _ := params.Arguments["no_git"].(bool)
		baseRef, _ := params.Arguments["base_ref"].(string)

		var outBuf, errBuf bytes.Buffer
		code := validate.Run(reportPath, baseRef, noGit, &outBuf, &errBuf)

		output := outBuf.String()
		if errBuf.Len() > 0 {
			if output != "" {
				output += "\n"
			}
			output += errBuf.String()
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: output,
				},
			},
			IsError: code != 0,
		})

	case "pipeline_scaffold_delivery":
		title, _ := params.Arguments["title"].(string)
		delivType, _ := params.Arguments["type"].(string)
		taskCode, _ := params.Arguments["task_code"].(string)

		if strings.TrimSpace(title) == "" || strings.TrimSpace(delivType) == "" {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: parâmetros 'title' e 'type' são obrigatórios",
					},
				},
				IsError: true,
			})
			return
		}

		delivID, reportPath, err := ScaffoldDelivery(s.RootDir, title, delivType, taskCode)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao criar scaffold da delivery: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: fmt.Sprintf("Delivery %s criada com sucesso!\nRelatório: %s\nRegistrada no INDEX.md com status 'draft'.", delivID, reportPath),
				},
			},
			IsError: false,
		})

	case "pipeline_sync_skills":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}
		var outBuf, errBuf bytes.Buffer
		err := scaffold.Sync(targetDir, &outBuf, &errBuf)
		output := outBuf.String()
		if err != nil {
			if output != "" {
				output += "\n"
			}
			output += fmt.Sprintf("ERRO: %v", err)
		}
		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: output,
				},
			},
			IsError: err != nil,
		})

	case "pipeline_close_delivery":
		err := state.Close(s.RootDir)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao fechar delivery ativa: %v", err),
					},
				},
				IsError: true,
			})
			return
		}
		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: "Delivery ativa fechada com sucesso.",
				},
			},
			IsError: false,
		})

	case "pipeline_run_sensors":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		maxBytes := 0
		if v, ok := params.Arguments["max_output_bytes"].(float64); ok && v > 0 {
			maxBytes = int(v)
		}

		includeVuln := false
		if v, ok := params.Arguments["include_vuln"].(bool); ok {
			includeVuln = v
		}

		res, err := sensor.RunWithOptions(targetDir, sensor.Options{
			MaxOutputBytes: maxBytes,
			IncludeVuln:    includeVuln,
		})
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao executar sensores: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao serializar resultado dos sensores: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(data),
				},
			},
			IsError: !res.OK,
		})

	case "pipeline_manage_modules":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		action, _ := params.Arguments["action"].(string)
		action = strings.ToLower(strings.TrimSpace(action))

		cfg, err := config.Load(targetDir)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao carregar configuração: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		switch action {
		case "list":
			var mods []string
			for m := range config.AllowedModules {
				mods = append(mods, m)
			}
			sort.Strings(mods)
			var sb strings.Builder
			sb.WriteString("Módulos opcionais do pipeline-ai:\n")
			for _, m := range mods {
				status := "[desabilitado]"
				if cfg.IsModuleEnabled(m) {
					status = "[habilitado / ativo]"
				}
				sb.WriteString(fmt.Sprintf("- %s: %s\n", m, status))
			}
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: sb.String(),
					},
				},
				IsError: false,
			})

		case "enable":
			modName, _ := params.Arguments["module"].(string)
			if strings.TrimSpace(modName) == "" {
				s.sendToolError(
					out,
					req.ID,
					"módulo não informado",
					"O parâmetro 'module' é obrigatório para habilitar um módulo.",
					"Execute a ação 'list' para consultar os módulos opcionais disponíveis.",
					"pipeline_manage_modules(action=\"list\")",
				)
				return
			}
			if err := cfg.EnableModule(modName); err != nil {
				s.sendToolError(
					out,
					req.ID,
					fmt.Sprintf("ao habilitar módulo: %v", err),
					fmt.Sprintf("O módulo %q não é reconhecido ou não pôde ser habilitado.", modName),
					"Execute a ação 'list' para ver os módulos válidos disponíveis.",
					"pipeline_manage_modules(action=\"list\")",
				)
				return
			}
			if err := cfg.Save(); err != nil {
				s.sendResult(out, req.ID, ToolResult{
					Content: []ToolContent{
						{
							Type: "text",
							Text: fmt.Sprintf("ERRO ao salvar configuração: %v", err),
						},
					},
					IsError: true,
				})
				return
			}
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("Módulo %q habilitado com sucesso.", modName),
					},
				},
				IsError: false,
			})

		case "disable":
			modName, _ := params.Arguments["module"].(string)
			if strings.TrimSpace(modName) == "" {
				s.sendToolError(
					out,
					req.ID,
					"módulo não informado",
					"O parâmetro 'module' é obrigatório para desabilitar um módulo.",
					"Execute a ação 'list' para consultar os módulos opcionais disponíveis.",
					"pipeline_manage_modules(action=\"list\")",
				)
				return
			}
			if err := cfg.DisableModule(modName); err != nil {
				s.sendToolError(
					out,
					req.ID,
					fmt.Sprintf("ao desabilitar módulo: %v", err),
					fmt.Sprintf("O módulo %q não é reconhecido ou não pôde ser desabilitado.", modName),
					"Execute a ação 'list' para ver os módulos válidos disponíveis.",
					"pipeline_manage_modules(action=\"list\")",
				)
				return
			}
			if err := cfg.Save(); err != nil {
				s.sendResult(out, req.ID, ToolResult{
					Content: []ToolContent{
						{
							Type: "text",
							Text: fmt.Sprintf("ERRO ao salvar configuração: %v", err),
						},
					},
					IsError: true,
				})
				return
			}
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("Módulo %q desabilitado com sucesso.", modName),
					},
				},
				IsError: false,
			})

		default:
			s.sendToolError(
				out,
				req.ID,
				fmt.Sprintf("ação desconhecida: %q", action),
				"A ação informada não é suportada por pipeline_manage_modules.",
				"Use 'list', 'enable' ou 'disable'. Comece com 'list' para inspecionar os módulos.",
				"pipeline_manage_modules(action=\"list\")",
			)
		}

	case "pipeline_run_pipeline":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		deliveryID, _ := params.Arguments["delivery"].(string)
		if deliveryID == "" {
			deliveryID, _ = params.Arguments["delivery_id"].(string)
		}

		reportPath, _ := params.Arguments["report"].(string)
		if reportPath == "" {
			reportPath, _ = params.Arguments["report_path"].(string)
		}

		noGit := false
		if v, ok := params.Arguments["no_git"].(bool); ok {
			noGit = v
		} else if v, ok := params.Arguments["noGit"].(bool); ok {
			noGit = v
		}

		baseRef, _ := params.Arguments["base_ref"].(string)
		if baseRef == "" {
			baseRef, _ = params.Arguments["baseRef"].(string)
		}

		maxBytes := 0
		if v, ok := params.Arguments["max_output_bytes"].(float64); ok && v > 0 {
			maxBytes = int(v)
		}

		includeVuln := false
		if v, ok := params.Arguments["include_vuln"].(bool); ok {
			includeVuln = v
		}

		semanticGate := false
		if v, ok := params.Arguments["semantic_gate"].(bool); ok {
			semanticGate = v
		} else if v, ok := params.Arguments["semanticGate"].(bool); ok {
			semanticGate = v
		}

		opts := runner.Options{
			Dir:            targetDir,
			DeliveryID:     strings.TrimSpace(deliveryID),
			ReportPath:     strings.TrimSpace(reportPath),
			BaseRef:        strings.TrimSpace(baseRef),
			NoGit:          noGit,
			MaxOutputBytes: maxBytes,
			IncludeVuln:    includeVuln,
			SemanticGate:   semanticGate,
		}

		res, err := runner.Run(opts)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao serializar JSON: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(data),
				},
			},
			IsError: !res.OK,
		})

	case "pipeline_validate_handoff":
		var content string
		if rawContent, ok := params.Arguments["content"].(string); ok && strings.TrimSpace(rawContent) != "" {
			content = rawContent
		} else if fileArg, ok := params.Arguments["file"].(string); ok && strings.TrimSpace(fileArg) != "" {
			targetPath := fileArg
			if !filepath.IsAbs(targetPath) {
				targetPath = filepath.Join(s.RootDir, targetPath)
			}
			data, err := os.ReadFile(targetPath)
			if err != nil {
				s.sendResult(out, req.ID, ToolResult{
					Content: []ToolContent{
						{
							Type: "text",
							Text: fmt.Sprintf("ERRO ao ler arquivo de handoff: %v", err),
						},
					},
					IsError: true,
				})
				return
			}
			content = string(data)
		} else {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: argumento 'content' ou 'file' é obrigatório para validação de handoff",
					},
				},
				IsError: true,
			})
			return
		}

		res, err := handoff.ValidateContent(content)
		if res == nil {
			errMsg := "erro desconhecido ao processar handoff"
			if err != nil {
				errMsg = err.Error()
			}
			res = &handoff.ValidationResult{
				Valid:  false,
				Errors: []string{errMsg},
			}
		}

		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao serializar resultado da validação: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(data),
				},
			},
			IsError: !res.Valid,
		})

	case "pipeline_get_metrics":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		var opts []metrics.DORAOptions
		if rawDays, ok := params.Arguments["window_days"].(float64); ok && rawDays > 0 {
			opts = append(opts, metrics.DORAOptions{
				Window: time.Duration(rawDays * 24 * float64(time.Hour)),
			})
		}

		dora, err := metrics.GetDORA(targetDir, opts...)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("erro ao obter métricas DORA: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		data, _ := metrics.Load(targetDir)

		resMap := map[string]any{
			"dora":       dora,
			"deliveries": len(data.Deliveries),
			"events":     len(data.Events),
			"stages":     len(data.Stages),
		}
		rawJSON, err := json.MarshalIndent(resMap, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("erro ao serializar métricas: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(rawJSON),
				},
			},
			IsError: false,
		})

	case "pipeline_get_dashboard_html":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		data, err := dashboard.CollectDashboardData(targetDir)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("erro ao coletar dados do dashboard: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		html, err := dashboard.RenderHTML(data)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("erro ao renderizar dashboard HTML: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: html,
				},
			},
			IsError: false,
		})

	case "pipeline_eval_semantic":
		rawState, _ := params.Arguments["state"].(string)
		rawQuestion, _ := params.Arguments["question"].(string)
		rawPreset, _ := params.Arguments["preset"].(string)

		stateStr := strings.TrimSpace(rawState)
		questionStr := strings.TrimSpace(rawQuestion)
		presetStr := strings.TrimSpace(rawPreset)

		var presetMode string
		if presetStr != "" {
			pm, pq, err := semantic.ResolvePreset(presetStr)
			if err != nil {
				s.sendResult(out, req.ID, ToolResult{
					Content: []ToolContent{
						{
							Type: "text",
							Text: fmt.Sprintf("ERRO: preset semântico inválido %q: %v", presetStr, err),
						},
					},
					IsError: true,
				})
				return
			}
			presetMode = pm
			if questionStr == "" {
				questionStr = pq
			}
		}

		if stateStr == "" || questionStr == "" {
			s.sendToolError(
				out,
				req.ID,
				"argumentos 'state' e 'question' (ou 'preset') são obrigatórios e não podem ser vazios",
				"Um ou mais parâmetros obrigatórios para avaliação semântica não foram informados.",
				"Forneça 'state' com o conteúdo a avaliar e 'question' (ou 'preset' como 'yagni' ou 'minimalism').",
				"pipeline_eval_semantic(state=\"...\", question=\"...\")",
			)
			return
		}

		const maxStateBytes = 512 * 1024
		if len(rawState) > maxStateBytes {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: tamanho do state excede o limite máximo permitido de 512KB",
					},
				},
				IsError: true,
			})
			return
		}

		threshold := 0.8
		if rawThreshold, ok := params.Arguments["threshold"].(float64); ok {
			if rawThreshold < 0.0 || rawThreshold > 1.0 {
				s.sendResult(out, req.ID, ToolResult{
					Content: []ToolContent{
						{
							Type: "text",
							Text: fmt.Sprintf("ERRO: threshold inválido (deve estar entre 0.0 e 1.0): %f", rawThreshold),
						},
					},
					IsError: true,
				})
				return
			}
			threshold = rawThreshold
		}

		mode := "noul"
		if presetMode != "" {
			mode = presetMode
		}
		if rawMode, ok := params.Arguments["mode"].(string); ok && strings.TrimSpace(rawMode) != "" {
			mode = strings.ToLower(strings.TrimSpace(rawMode))
		}
		if mode != "noul" && mode != "choice" && mode != "score" {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO: mode inválido %q (use 'noul', 'choice' ou 'score')", mode),
					},
				},
				IsError: true,
			})
			return
		}

		var choices []string
		if rawChoices, exists := params.Arguments["choices"]; exists && rawChoices != nil {
			switch v := rawChoices.(type) {
			case []any:
				for _, item := range v {
					if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
						choices = append(choices, strings.TrimSpace(str))
					}
				}
			case []string:
				for _, str := range v {
					if strings.TrimSpace(str) != "" {
						choices = append(choices, strings.TrimSpace(str))
					}
				}
			case string:
				for _, part := range strings.Split(v, ",") {
					if strings.TrimSpace(part) != "" {
						choices = append(choices, strings.TrimSpace(part))
					}
				}
			}
		}
		if mode == "choice" && len(choices) < 2 {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: mode 'choice' exige pelo menos 2 opções no parâmetro 'choices'",
					},
				},
				IsError: true,
			})
			return
		}

		maxScore := 10.0
		if rawMax, ok := params.Arguments["max_score"].(float64); ok {
			maxScore = rawMax
		}
		if mode == "score" && maxScore <= 0 {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "ERRO: 'max_score' deve ser maior que zero",
					},
				},
				IsError: true,
			})
			return
		}

		rawProvider, _ := params.Arguments["provider"].(string)
		rawModel, _ := params.Arguments["model"].(string)
		rawThinkingLevel, _ := params.Arguments["thinking_level"].(string)

		provider := strings.ToLower(strings.TrimSpace(rawProvider))
		if provider == "" {
			provider = strings.ToLower(strings.TrimSpace(os.Getenv("PIPELINE_SEMANTIC_PROVIDER")))
		}

		model := strings.TrimSpace(rawModel)
		if model == "" {
			if provider == semantic.ProviderGemini || strings.Contains(strings.TrimSpace(fmt.Sprint(params.Arguments["endpoint"])), semantic.GeminiEndpointHost) {
				model = semantic.DefaultGeminiModel
			} else if provider == semantic.ProviderKronk {
				model = strings.TrimSpace(os.Getenv(semantic.EnvKronkModel))
				if model == "" {
					model = semantic.DefaultKronkModel
				}
			}
		}

		thinkingLevel := strings.ToLower(strings.TrimSpace(rawThinkingLevel))
		if thinkingLevel == "" && (provider == semantic.ProviderGemini || strings.Contains(strings.TrimSpace(fmt.Sprint(params.Arguments["endpoint"])), semantic.GeminiEndpointHost)) {
			thinkingLevel = semantic.DefaultGeminiThinkingLevel
		}

		var endpoint string
		if rawEndpoint, ok := params.Arguments["endpoint"].(string); ok && strings.TrimSpace(rawEndpoint) != "" {
			endpoint = strings.TrimSpace(rawEndpoint)
		} else {
			endpoint = strings.TrimSpace(os.Getenv(semantic.EnvSemanticEndpoint))
			if endpoint == "" {
				switch provider {
				case semantic.ProviderGemini:
					gemModel := model
					if gemModel == "" {
						gemModel = semantic.DefaultGeminiModel
					}
					endpoint = fmt.Sprintf(semantic.GeminiGenerateContentEndpointFormat, gemModel)
				case semantic.ProviderKronk:
					endpoint = strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint))
					if endpoint == "" {
						endpoint = semantic.DefaultKronkEndpoint
					}
				default:
					endpoint = strings.TrimSpace(os.Getenv(semantic.EnvJevEndpoint))
				}
			}
		}
		if endpoint == "" && provider == "" && strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint)) != "" {
			provider = semantic.ProviderKronk
			endpoint = strings.TrimSpace(os.Getenv(semantic.EnvKronkEndpoint))
			if model == "" {
				model = strings.TrimSpace(os.Getenv(semantic.EnvKronkModel))
				if model == "" {
					model = semantic.DefaultKronkModel
				}
			}
		}

		var apiKey string
		if rawKey, ok := params.Arguments["api_key"].(string); ok && strings.TrimSpace(rawKey) != "" {
			apiKey = strings.TrimSpace(rawKey)
		} else {
			apiKey = strings.TrimSpace(os.Getenv("PIPELINE_SEMANTIC_API_KEY"))
			if apiKey == "" {
				if provider == semantic.ProviderKronk {
					apiKey = strings.TrimSpace(os.Getenv(semantic.EnvKronkAPIKey))
				} else if provider == semantic.ProviderGemini || strings.Contains(endpoint, semantic.GeminiEndpointHost) {
					apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
					if apiKey == "" {
						apiKey = strings.TrimSpace(os.Getenv("JEV_API_KEY"))
					}
				} else {
					apiKey = strings.TrimSpace(os.Getenv("JEV_API_KEY"))
					if apiKey == "" {
						apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
					}
				}
			}
		}

		if endpoint == "" || (apiKey == "" && provider != semantic.ProviderKronk) {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: "Sensor semântico não configurado: JEV_ENDPOINT e JEV_API_KEY ausentes.",
					},
				},
				IsError: false,
			})
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		client := semantic.NewClient(semantic.ClientConfig{
			Endpoint:      endpoint,
			APIKey:        apiKey,
			Timeout:       15 * time.Second,
			MaxBodyBytes:  10 * 1024 * 1024,
			Provider:      provider,
			Model:         model,
			ThinkingLevel: thinkingLevel,
		})

		evalReq := semantic.EvalRequest{
			Mode:      mode,
			State:     rawState,
			Question:  questionStr,
			Threshold: threshold,
			Choices:   choices,
			MaxScore:  maxScore,
		}

		var activeDelID string
		if del, err := state.Get(s.RootDir); err == nil && del != nil {
			activeDelID = del.DeliveryID
		}

		start := time.Now()
		var decisionObj any
		var conf float64
		var err error

		switch mode {
		case "choice":
			dec, e := client.EvalChoice(ctx, evalReq)
			err = e
			if dec != nil {
				decisionObj = dec
				conf = dec.Confidence
			}
		case "score":
			dec, e := client.EvalScore(ctx, evalReq)
			err = e
			if dec != nil {
				decisionObj = dec
				if dec.MaxScore > 0 {
					conf = dec.Score / dec.MaxScore
				}
			}
		default:
			dec, e := client.EvalNoul(ctx, evalReq)
			err = e
			if dec != nil {
				decisionObj = dec
				conf = dec.Confidence
			}
		}

		_ = metrics.RecordSemanticEvalWithProvider(s.RootDir, activeDelID, mode, provider, model, time.Since(start), err == nil, conf)

		secrets := []string{apiKey, os.Getenv("JEV_API_KEY"), os.Getenv("PIPELINE_SEMANTIC_API_KEY"), os.Getenv("GEMINI_API_KEY"), os.Getenv("KRONK_API_KEY")}

		if err != nil {
			sanitized := redactSecrets(err.Error(), secrets...)
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO na avaliação semântica: %s", sanitized),
					},
				},
				IsError: true,
			})
			return
		}

		rawJSON, err := json.MarshalIndent(decisionObj, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao serializar decisão: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(rawJSON),
				},
			},
			IsError: false,
		})

	case "pipeline_list_debt":
		targetDir := s.RootDir
		if rawDir, ok := params.Arguments["dir"].(string); ok && strings.TrimSpace(rawDir) != "" {
			if filepath.IsAbs(rawDir) {
				targetDir = rawDir
			} else {
				targetDir = filepath.Join(s.RootDir, rawDir)
			}
		}

		summary, err := debt.ScanDir(targetDir)
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao escanear atalhos deliberados: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		rawJSON, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			s.sendResult(out, req.ID, ToolResult{
				Content: []ToolContent{
					{
						Type: "text",
						Text: fmt.Sprintf("ERRO ao serializar inventário de atalhos: %v", err),
					},
				},
				IsError: true,
			})
			return
		}

		s.sendResult(out, req.ID, ToolResult{
			Content: []ToolContent{
				{
					Type: "text",
					Text: string(rawJSON),
				},
			},
			IsError: false,
		})

	default:
		s.sendError(out, req.ID, CodeInvalidParams, fmt.Sprintf("ferramenta desconhecida: %s", params.Name))
	}
}

func (s *Server) sendToolError(out io.Writer, reqID any, msg, cause, hint, fixCmd string) {
	var sb strings.Builder
	sb.WriteString("ERRO: ")
	sb.WriteString(msg)
	if cause != "" {
		sb.WriteString("\nCausa: ")
		sb.WriteString(cause)
	}
	if hint != "" {
		sb.WriteString("\nDica: ")
		sb.WriteString(hint)
	}
	if fixCmd != "" {
		sb.WriteString("\nComando sugerido: ")
		sb.WriteString(fixCmd)
	}
	s.sendResult(out, reqID, ToolResult{
		Content: []ToolContent{
			{
				Type: "text",
				Text: sb.String(),
			},
		},
		IsError: true,
	})
}

func (s *Server) sendResult(out io.Writer, id any, result any) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	data, _ := json.Marshal(resp)
	fmt.Fprintf(out, "%s\n", string(data))
}

func (s *Server) sendError(out io.Writer, id any, code int, msg string) {
	resp := Response{
		JSONRPC: "2.0",
		ID:      id,
		Error: &RPCError{
			Code:    code,
			Message: msg,
		},
	}
	data, _ := json.Marshal(resp)
	fmt.Fprintf(out, "%s\n", string(data))
}

func redactSecrets(msg string, secrets ...string) string {
	out := msg
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if s != "" && strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "[REDACTED]")
		}
	}
	return out
}
