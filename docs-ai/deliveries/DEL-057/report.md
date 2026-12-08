---
delivery_id: DEL-057
task_code: TASK-057
title: "Gemini 4 Neon na Thinking Tier Matrix (model_routing v2 + routing_profile)"
status: concluida
require_security: false
require_migration: false
require_performance: false
require_rollback: false
---

# Contexto

A Thinking Tier Matrix em `internal/config` suportava apenas o mapeamento estático padrão baseado na geração Gemini 4 Hydrogen, sem permitir alternar entre os perfis da família Gemini 4 (`hydrogen`, `neon` e `carbon`) ou refletir o perfil ativo no servidor MCP.

Esta delivery evolui o roteamento de modelos (`model_routing v2`) em `internal/config` para suportar a família Gemini 4 completa (`hydrogen` como default retrocompatível, `neon` e `carbon`) por meio de `Config.RoutingProfile` e `ModelRoutingForProfile(profile)`, adiciona o mapeamento da skill `pr-resolver` na matriz e expõe `routing_profile` junto com a tabela de roteamento resolvida no recurso MCP `pipeline://routing`.

# Escopo

- **Configuração e Thinking Tier Matrix (`internal/config/config.go`, `internal/config/config_test.go`):**
  - Adição do campo `RoutingProfile` em `Config` e da função `ModelRoutingForProfile(profile)` suportando os perfis `hydrogen` (default retrocompatível), `neon` e `carbon`.
  - Inclusão do mapeamento da skill `pr-resolver` na Thinking Tier Matrix.
  - Resolução de modelo por skill considerando `routing_profile` e overrides explícitos em `model_routing`.
  - Testes unitários `TestModelRoutingForProfile` e `TestResolveSkillModelWithProfileAndOverride`.
- **Servidor MCP (`internal/mcp/server.go`, `internal/mcp/server_test.go`):**
  - Exposição de `routing_profile` e da tabela de roteamento resolvida no recurso MCP `pipeline://routing`.
  - Teste `TestMCPRoutingResourceWithNeonProfile` validando a exposição do perfil `neon` e da matriz resolvida.
- **Documentação e Governança:**
  - `docs-ai/deliveries/DEL-057/report.md`: Relatório completo desta delivery.
  - `docs-ai/deliveries/INDEX.md`: Registro da `DEL-057`.

**Fora de escopo:**
- Alteração de `go.mod` ou `go.sum` (100% Go stdlib).
- Alteração de superfície de segurança (`security_surface_paths`).
- Quebra de retrocompatibilidade para projetos que não definem `routing_profile` (mantido `hydrogen` como padrão).

# Implementação

1. **Thinking Tier Matrix v2 e Perfis Gemini 4 (`internal/config/config.go`):**
   - Adicionado `Config.RoutingProfile` e `ModelRoutingForProfile(profile)` cobrindo os perfis `hydrogen` (padrão retrocompatível), `neon` e `carbon`.
   - Adicionado o mapeamento da skill `pr-resolver` na matriz de roteamento.
   - Atualizada a resolução de modelos por skill para combinar `routing_profile` com overrides definidos em `model_routing`.
2. **Testes de Configuração (`internal/config/config_test.go`):**
   - Adicionados `TestModelRoutingForProfile` e `TestResolveSkillModelWithProfileAndOverride` validando todos os perfis, retrocompatibilidade e precedência de overrides.
3. **Recurso MCP `pipeline://routing` (`internal/mcp/server.go`, `internal/mcp/server_test.go`):**
   - Atualizado o recurso `pipeline://routing` para retornar `routing_profile` e a tabela de roteamento resolvida.
   - Adicionado `TestMCPRoutingResourceWithNeonProfile` garantindo a serialização correta com o perfil `neon`.

**Arquivos alterados:**
- `internal/config/config.go` — Suporte a `RoutingProfile`, `ModelRoutingForProfile(profile)` (`hydrogen`, `neon`, `carbon`) e mapeamento de `pr-resolver`
- `internal/config/config_test.go` — Testes `TestModelRoutingForProfile` e `TestResolveSkillModelWithProfileAndOverride`
- `internal/mcp/server.go` — Exposição de `routing_profile` e tabela resolvida em `pipeline://routing`
- `internal/mcp/server_test.go` — Teste `TestMCPRoutingResourceWithNeonProfile`
- `docs-ai/deliveries/DEL-057/report.md` — Relatório completo desta delivery
- `docs-ai/deliveries/INDEX.md` — Registro da `DEL-057`

# Testes

**Gates:**

```text
$ gofmt -l .
(sem saída)
$ go build ./...
(exit 0)
$ go vet ./...
(exit 0)
$ go test ./...
100% PASS (incluindo TestModelRoutingForProfile, TestResolveSkillModelWithProfileAndOverride e TestMCPRoutingResourceWithNeonProfile)
```

**Cobertura do escopo:**

| Item do escopo | Verificação |
|---|---|
| Perfis `hydrogen` (default retrocompatível), `neon` e `carbon` via `ModelRoutingForProfile` e `pr-resolver` | `TestModelRoutingForProfile` (`internal/config/config_test.go`) |
| Resolução de modelo combinando `routing_profile` e override explícito | `TestResolveSkillModelWithProfileAndOverride` (`internal/config/config_test.go`) |
| Exposição de `routing_profile` e tabela resolvida em `pipeline://routing` | `TestMCPRoutingResourceWithNeonProfile` (`internal/mcp/server_test.go`) |
| Validação do relatório e registro no índice | `go run ./cmd/pipeline-validate docs-ai/deliveries/DEL-057/report.md` |

# Code Review

**Bloqueios:** nenhum

**Sugestões acatadas:** Retrocompatibilidade preservada com `hydrogen` como perfil padrão, separação limpa entre perfis da família Gemini 4 (`hydrogen`, `neon`, `carbon`), inclusão de `pr-resolver` na matriz e exposição consistente no recurso MCP `pipeline://routing`.

**Sugestões recusadas:** nenhuma

# Final Checklist

- [x] `gofmt -l .` sem saída
- [x] `go build ./...` limpo
- [x] `go vet ./...` limpo
- [x] `go test ./...` verde
- [x] Escopo coberto por teste
- [x] Nada do fora-de-escopo foi implementado
- [x] Documentação dos módulos tocados atualizada
- [x] Delivery registrada no INDEX.md
