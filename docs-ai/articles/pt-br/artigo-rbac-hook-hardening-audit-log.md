# Governança Zero-Trust para Agentes de Código com IA em Go Puro: RBAC por Agente, Hardening do Hook PreToolUse e Logs de Auditoria SHA-256 à Prova de Adulteração

*Por Rodrigo Oliveira — Engenheiro de Software & Pós-Graduando em Engenharia de IA Aplicada*

---

Quando você executa um único assistente de código com IA em um projeto paralelo, dizer a ele *"por favor, não edite os testes durante a implementação"* ou *"altere apenas arquivos dentro de `docs/`"* parece suficiente.

Quando você opera uma esteira multiagente de engenharia em escala — onde `test-writer`, `dev-implementation`, `code-reviewer` e `docs-update` atuam de forma autônoma ao longo de janelas de contexto extensas —, **a disciplina baseada apenas em prompt falha de maneira silenciosa e previsível**. Um agente de implementação ajusta uma asserção inconveniente em `*_test.go` para deixar o build verde. Um agente de documentação invade `internal/`. Uma chamada de ferramenta envia um caminho com capitalização mista no macOS (`INTERNAL/auth.go`), um diretório com symlink seguido de `..`, ou o destino de um `move_file` apontando para `.pipeline-ai.json`. E, quando algo dá errado, ninguém possui um registro à prova de adulteração do que foi bloqueado, do porquê foi bloqueado ou se um agente alterou o próprio arquivo de log.

Neste 8º artigo técnico sobre a arquitetura do **`pipeline-ai`** — cobrindo o salto de segurança e observabilidade entre **`v0.16.0` e `v0.17.0` (`DEL-069`, `DEL-070`, `DEL-072`, `DEL-073` e `DEL-075`)** —, mostramos como transformamos fronteiras multiagente em imposição determinística em tempo de execução, *fail-closed*, escrita em Go 1.24 puro com zero dependências externas (`CGO_ENABLED=0`).

---

## 1. RBAC Zero-Trust por Padrão de Arquivo e por Agente (`agent_permissions`, `DEL-069`)

Anteriormente, o comando `pipeline-ai hook` (`PreToolUse`) aplicava acesso binário de escrita: qualquer agente listado em `editor_agents` podia escrever em qualquer caminho não imutável do repositório. Separar a autoria de testes TDD da implementação de produção ainda dependia de prompts.

A entrega `DEL-069` introduziu RBAC opcional por padrão de arquivo e por agente (`agent_permissions`) dentro de `.pipeline-ai.json`, preservando 100% de retrocompatibilidade quando omitido ou para agentes não listados:

```json
{
  "immutable_paths": [
    ".pipeline-ai.json",
    ".agents/hooks.json",
    ".pipeline-state/active-delivery.json"
  ],
  "editor_agents": [
    "dev-implementation",
    "test-writer",
    "docs-update"
  ],
  "agent_permissions": {
    "dev-implementation": {
      "deny": ["**/*_test.go"]
    },
    "test-writer": {
      "allow": ["**/*_test.go", "**/testdata/**"]
    },
    "docs-update": {
      "allow": ["docs-ai/**", "docs/**", "**/*.md", "CHANGELOG.md"]
    }
  }
}
```

### Precedência Zero-Trust Estrita

Em `internal/hook/hook.go`, toda chamada de edição atravessa uma cadeia de avaliação explícita e impossível de contornar após validar a resolução de caminhos (`ValidatePathResolution`):

1. **Autoproteção do log de auditoria (`IsAuditLogPath` / `IsAuditLogAncestor`):** Bloqueia incondicionalmente e registra qualquer escrita ou operação destrutiva de diretório mirando o log de auditoria, seu arquivo `.lock` ou backups rotacionados — antes que qualquer outra verificação seja executada.
2. **Caminhos imutáveis de governança (`IsImmutable` / `IsImmutableAncestor`):** Sempre bloqueados para todos os agentes e todas as sessões, incluindo a sessão principal com uma delivery ativa.
3. **RBAC `deny` explícito (`agent_permissions.<agent>.deny`):** Uma negação explícita sempre prevalece sobre `allow`.
4. **RBAC `allow` (`agent_permissions.<agent>.allow`):** Quando não vazio, aplica negação por padrão (*default-deny*) para todo caminho que não casar com os padrões autorizados.
5. **`protected_paths` / `editor_agents`:** Agentes nomeados que não sejam editores (como `code-reviewer` ou `pm-triage`) não podem escrever em caminhos protegidos mesmo que sejam listados em `agent_permissions`.
6. **TTL de delivery ativa (`state.IsActive`):** Restrito estritamente à sessão principal (`agent == ""`). Uma delivery ativa nunca contorna o RBAC nem eleva privilégios de agentes nomeados não editores.

Campos de identidade conflitantes (`subagentId` vs `agent_type`) e bytes NUL são rejeitados de forma *fail-closed* em `resolveAgent` antes da avaliação de política.

### Motor de Glob com Programação Dinâmica `O(P*N)` (Imune a ReDoS)

Em vez de converter globs em expressões regulares — o que abre espaço para *catastrophic backtracking* (ReDoS) em entradas adversariais —, `internal/config/rbac.go` implementa `matchGlob` usando **programação dinâmica `O(P*N)`** sobre segmentos de caminho normalizados com `/` (`P` segmentos de padrão, `N` segmentos de caminho):

```go
// internal/config/rbac.go (trecho)
prev := make([]bool, n+1)
curr := make([]bool, n+1)
prev[0] = true

for _, pat := range patSegs {
	clear(curr)
	if pat == "**" {
		curr[0] = prev[0]
		for j := 1; j <= n; j++ {
			curr[j] = prev[j] || curr[j-1]
		}
	} else {
		for j := 1; j <= n; j++ {
			if prev[j-1] {
				matched, err := path.Match(pat, pathSegs[j-1])
				if err != nil {
					if failClosedOnErr {
						return true
					}
					continue
				}
				if matched {
					curr[j] = true
				}
			}
		}
	}
	prev, curr = curr, prev
}
return prev[n]
```

Dois detalhes sutis eliminam armadilhas clássicas de globs:
- **Semântica de diretório com barra final (`splitPatternSegments`):** Uma barra ao final (`docs-ai/`) expande para um glob recursivo de diretório (`docs-ai/**`) casando tudo abaixo de `docs-ai`, enquanto um caminho sem barra (`docs-ai`) casa apenas aquele segmento exato.
- **Validação de sintaxe e segurança no carregamento (`validateGlobPattern`):** Rejeita padrões vazios ou só com espaços, bytes NUL, caminhos absolutos Unix, prefixos de drive Windows, segmentos de travessia `..`, padrões degenerados compostos apenas por ponto (`.`, `./`, `.//`), chaves de agente duplicadas após *case-folding* (`normalizeAgentName`) e sintaxe inválida de `path.Match`.

---

## 2. Fechando Vetores Reais de Bypass no `PreToolUse` (`DEL-072`)

Ter um motor RBAC é apenas metade da batalha. Em uma auditoria de hardening de segurança (`DEL-072`), atacamos sistematicamente nosso próprio hook `PreToolUse` em casos extremos de macOS, Linux e Windows — e fechamos seis classes concretas de bypass.

### Autoimutabilidade da Governança e Guardas de Ancestrais Destrutivos

Se um agente apenas com regras de negação (como `dev-implementation`) puder editar `.pipeline-ai.json` ou `.agents/hooks.json`, ele pode desativar os próprios guardrails. Todas as configurações padrão (`.pipeline-ai.json` da raiz, templates embarcados de scaffold `api`/`cli`/`desktop` e `examples/`) agora protegem:
- `.pipeline-ai.json`
- `.agents/hooks.json`
- `.pipeline-state/active-delivery.json`

`Config.IsImmutable` avalia **tanto** o caminho lexical quanto o caminho resolvido por symlink, impedindo ataques de substituição por link simbólico. Para ferramentas destrutivas de árvore (`delete_file` e `move_file`), o hook também executa `IsAuditLogAncestor`, `IsImmutableAncestor` e `IsProtectedAncestor` para que nenhum agente possa contornar travas de arquivo excluindo ou renomeando `.agents`, `.pipeline-state` ou `internal`.

### Sensibilidade Assimétrica a Maiúsculas e Minúsculas em Unicode

A sensibilidade a caixa entre sistemas operacionais esconde uma armadilha perigosa:
- No **macOS (APFS)** e no **Windows (NTFS)**, regras `deny` sensíveis a caixa permitem que um agente contorne `internal/` ou `**/*_test.go` usando `INTERNAL/auth.go` ou `service_TEST.go`.
- No **Linux (ext4)**, a toolchain do Go trata `foo_TEST.go` como **código de produção** (apenas `*_test.go` em minúsculas é excluído dos binários de produção). Se regras `allow` de RBAC usassem *case-folding* ingenuamente, `test-writer` (autorizado em `**/*_test.go`) poderia criar `internal/auth/backdoor_TEST.go` e compilá-lo no binário de produção!

A entrega `DEL-072` resolve ambos os lados com **sensibilidade assimétrica a caixa em Unicode**:
- **Negações e guardas de segurança** (`IsProtected`, `IsImmutable`, `IsSecuritySurface`, `IsAuditLogPath` e RBAC `deny` via `matchGlobFold`) utilizam *case-folding* Unicode (`foldCase`: `strings.ToLower(strings.ToUpper(s))`) com tratamento de erro *fail-closed* em tempo de execução.
- **RBAC `allow`** (`matchGlob`) permanece **estritamente sensível a maiúsculas e minúsculas**, garantindo que `test-writer` só possa escrever arquivos `*_test.go` em minúsculas.
- **Rejeição de intervalos invertidos de classes de caracteres (`validateFoldedGlobPattern` + `validateSegmentSyntax`):** A função `path.Match` do Go trata silenciosamente intervalos invertidos (`lo > hi`) como casamento vazio em vez de erro. Como aplicar *case-folding* em `[A-_]` produz `[a-_]` (onde `'a'` = 97 > `'_'` = 95), um padrão `deny` dobrado poderia parar de casar silenciosamente! `validateSegmentSyntax` analisa intervalos `[...]` explicitamente e rejeita intervalos invertidos no carregamento da configuração.

### Resolução POSIX da Esquerda para a Direita de `<symlink>/..` e Superfície Ampliada de Ferramentas

Kernels reais de sistemas operacionais resolvem `<symlink>/..` da esquerda para a direita — expandindo `<symlink>` *antes* de remover `..`. Chamar `filepath.Clean`, `filepath.Abs` ou `filepath.Join` cedo demais colapsa `<symlink>/..` lexicamente e avalia o diretório errado!

- **`joinRawAbs` + `resolveSymlinkAncestors` POSIX (`internal/config/config.go`):** Percorre componentes estritamente da esquerda para a direita, expandindo symlinks antes de aplicar `..`, com um limite rígido de **`maxSymlinkHops = 40`**. `ValidatePathResolution` falha de modo *fail-closed* em loops de symlinks em *todas* as sessões (mesmo sessões principais com delivery ativa).
- **Descoberta de configuração pelo caminho-alvo e pelo alvo do symlink (`loadApplicableConfigs`):** Descobre `.pipeline-ai.json` a partir do `startDir` normalizado da sessão (`filepath.Abs(start)` uma única vez), do caminho lexical de destino *e* do caminho-alvo resolvido por symlink POSIX — eliminando o ponto cego onde um `cwd` externo ou um symlink entre repositórios escapava da governança.
- **14 ferramentas de edição, extração multichave e legado *fail-closed*:** `editTools` cobre todas as 14 ferramentas de edição de forma *case-insensitive* (`write_to_file`, `replace_file_content`, `multi_replace_file_content`, `write_file`, `edit_file`, `create_file`, `patch_file`, `apply_patch`, `delete_file`, `move_file`, `edit`, `write`, `multiedit`, `notebookedit`) com paridade byte a byte entre `.agents/hooks.json`, `plugin/hooks.json` e templates embarcados. `filePaths()` extrai **todos** os caminhos não vazios nas 28 chaves de `ToolCall.Args` do Antigravity e nos 9 campos legados de `ToolInput` (impedindo bypass pelo destino de `move_file` ou sombreamento entre chaves), e `ToolInput == nil` no formato legado agora falha de forma *fail-closed*.
- **Sinal operacional (`pipeline-ai doctor`):** `CheckGovernanceHardening` em `internal/doctor/doctor.go` emite aviso sempre que `agent_permissions` está ativo sem `.pipeline-ai.json` listado em `immutable_paths`.

---

## 3. Log de Auditoria JSONL Encadeado por SHA-256 à Prova de Adulteração (`DEL-070`)

Bloquear edições não autorizadas apenas em `stderr` é efêmero. A entrega `DEL-070` adicionou `internal/audit` e o bloco de configuração `hook_audit` para produzir uma trilha de auditoria *append-only* à prova de adulteração:

```json
"hook_audit": {
  "enabled": true,
  "path": ".pipeline-state/hook-audit.jsonl",
  "log_allow": false,
  "max_bytes": 1048576,
  "max_backups": 3
}
```

- **Apenas negações por padrão (`0600` / `0750`):** Toda decisão `deny` pós-configuração é gravada automaticamente no caminho ignorado pelo Git `.pipeline-state/hook-audit.jsonl`; decisões `allow` são omitidas, a menos que `log_allow: true` seja habilitado explicitamente.
- **Encadeamento por hash SHA-256:** Cada `Entry` registra `ts`, `agent_type`, `tool`, `target_path`, `decision`, `reason`, `delivery_id`, `prev_hash` e `hash`, encadeados a partir de um `GenesisHash` de 64 zeros. Cada arquivo rotacionado (`.1..N`) inicia sua própria cadeia gênese nova para que a rotação limitada (`max_bytes` = 1 MiB, `max_backups` = 3) preserve a integridade independente por arquivo.
- **Verificação canônica exata byte a byte (`ReadEntries` / `VerifyChain`):** Rejeita symlinks e arquivos não regulares, limita linhas a `64 KiB` (`maxLineBytes`), rejeita linhas em branco e `\r`, decodifica com `DisallowUnknownFields` e valida **igualdade exata byte a byte com `json.Marshal`** para que espaços injetados, chaves duplicadas ou lixo ao final da linha não passem despercebidos na detecção de adulteração.
- **Zero vazamento de segredos ou conteúdo:** `recordAudit` grava somente metadados da decisão — nunca conteúdo de arquivos, patches ou segredos de ambiente — e remove caracteres de controle ASCII enquanto trunca em fronteiras válidas de runas UTF-8 (`MaxReasonBytes = 512`, `maxTargetPathBytes = 1024`, `maxMetadataBytes = 128`).

---

## 4. Locking Cross-Processo no SO, Backups Rotacionados e Observabilidade via Dashboard/MCP (`DEL-073` & `DEL-075`)

Na entrega `DEL-070`, seguimos nossa própria *Decision Ladder* e entregamos primeiro um mutex em processo — registrando-o explicitamente no Debt Ledger (`// shortcut: in-process mutex only | upgrade: add cross-process file lock if concurrent hook invocations contend`). A entrega `DEL-073` aposentou esse atalho de forma limpa (`pipeline-ai debt -dir .` voltou para `0`) sem adicionar uma única dependência externa:

- **Locks de SO em Go stdlib pura (`CGO_ENABLED=0`):**
  - Unix (`internal/audit/lock_unix.go`): `syscall.Flock` (`LOCK_EX` para `Append`/`rotateFiles`, `LOCK_SH` para `SummarizeFile`/`SummarizeFileInRoot`) em `<logPath>.lock` (`0600`).
  - Windows (`internal/audit/lock_windows.go`): `kernel32.dll` `LockFileEx` / `UnlockFileEx` com verificações explícitas de `proc.Find()` e zero CGO.
  - **Zero efeitos colaterais em leitura:** `acquireCrossProcessReadLock` retorna uma função de liberação *no-op* quando `<logPath>.lock` não existe, para que verificações somente leitura nunca criem arquivos de lock no disco.
- **Recusa de FIFO e symlink TOCTOU (`openNoFollow`):** Abre arquivos de auditoria e lock com `O_NOFOLLOW|O_NONBLOCK` e verifica imediatamente `f.Stat().Mode().IsRegular()`, neutralizando tanto condições de corrida TOCTOU de troca de symlink quanto ataques de DoS por bloqueio em *named pipes* (FIFO).
- **Recusa de symlinks contidos na raiz e verificação limitada de backups:** `HasAuditFilesInRoot` e `SummarizeFileInRoot` percorrem e recusam diretórios pais ou intermediários que sejam symlinks. `discoverRotatedBackups` descobre o arquivo ativo e os backups numéricos rotacionados (`.1..N`) de forma *case-insensitive* (`strings.EqualFold`) até `maxScannedBackups = 100`, detecta adulteração quando o arquivo ativo some mas backups permanecem, e reporta `Files Verified` (`ativo + rotacionados`).
- **Três superfícies de observabilidade:**
  - **CLI:** `pipeline-ai metrics audit [-dir] [-json]` (código de saída `0` quando todas as cadeias são válidas, saída `1` em caso de adulteração) e `pipeline-ai metrics summary`.
  - **MCP Nativo (`DEL-075`):** `pipeline_metrics_audit` (parte do servidor MCP de 17 ferramentas em `internal/mcp/server.go`) executa `loadContainedConfig` + `audit.SummarizeFileInRoot` sem criar arquivos colaterais e retorna `IsError: !sum.ChainValid`.
  - **Dashboard HTML Interativo (`pipeline-ai dashboard`):** A Aba 1 (`#tab-dora`) renderiza o painel **PreToolUse Hook Audit Log** (badge `VALID`/`TAMPERED`, `Files Verified`, detalhamento de negações com porcentagens limitadas a `[0, 100]` via `sortedBreakdown` e candidatos a falso positivo) usando Go `html/template` seguro contra XSS.

```mermaid
flowchart TD
    IN["JSON PreToolUse da IDE / Agente<br/>(14 ferramentas de edição, 28 chaves Antigravity / 9 legadas)"] --> PARSE["Validar JSON, filePaths(), resolveAgent<br/>+ filepath.Abs(startDir)"]
    PARSE --> DISC["loadApplicableConfigs<br/>(cwd + lexical + destino symlink POSIX 40 saltos)"]
    DISC --> LOOP{"ValidatePathResolution<br/>(maxSymlinkHops = 40)"}
    LOOP -- "loop / erro" --> DENY["Deny Fail-Closed<br/>+ recordAudit"]
    LOOP -- "seguro" --> T1{"1. IsAuditLogPath /<br/>IsAuditLogAncestor?"}
    T1 -- "match" --> DENY
    T1 -- "não" --> T2{"2. IsImmutable /<br/>IsImmutableAncestor?"}
    T2 -- "match" --> DENY
    T2 -- "não" --> T3{"3. RBAC deny (foldCase)<br/>ou allow (case-sensitive)?"}
    T3 -- "negado" --> DENY
    T3 -- "ok" --> T4{"4. Protected Path?<br/>editor_agents ou TTL ativo principal"}
    T4 -- "negado" --> DENY
    T4 -- "permitido" --> ALLOW["Permitir Escrita<br/>(log apenas se log_allow: true)"]

    DENY --> LOCK["Lock Exclusivo de SO (flock / LockFileEx)<br/>O_NOFOLLOW|O_NONBLOCK + IsRegular()"]
    LOCK --> CHAIN["Gravar JSONL Encadeado SHA-256<br/>+ Rotação Limitada (.1..N)"]
    CHAIN --> VERIFY["Verificação com Lock Compartilhado<br/>(SummarizeFileInRoot, max 100 backups)"]
    VERIFY --> OBS["CLI metrics audit · MCP pipeline_metrics_audit<br/>· Dashboard HTML (html/template)"]
```

---

## 5. Verificação com Zero Dependências e Fuzzing Contínuo

Cada camada desta pilha de segurança foi construída estritamente sobre a **biblioteca padrão do Go 1.24** (`go.mod` possui zero dependências externas em tempo de execução, com compilação cruzada `CGO_ENABLED=0` para `darwin/arm64`, `linux/amd64` e `windows/amd64`) e endurecida continuamente com fuzz testing nativo do Go:

| Alvo de Fuzz | Pacote / Arquivo | Invariantes de Segurança Verificadas | Execuções Verificadas |
|---|---|---|---|
| `FuzzCheckAgentWrite` | `internal/config/rbac_fuzz_test.go` | Validação de globs, casamento DP `O(P*N)`, recusa de travessia/NUL, precedência `deny` vence | `685,997` execs (30s) |
| `FuzzCaseFoldedRBAC` | `internal/config/hardening_test.go` | `deny` assimétrico com `foldCase` Unicode vs `allow` estritamente sensível a caixa, intervalos invertidos `[A-_]` | `680,129` execs (30s) |
| `FuzzAuditVerifyAndParse` | `internal/audit/audit_fuzz_test.go` | Parsing JSONL canônico estrito, teto de 64 KiB, detecção de adulteração da cadeia SHA-256 | `92,489` execs (30s) |
| `FuzzRenderHTML` | `internal/dashboard/dashboard_fuzz_test.go` | Renderização `html/template` segura contra XSS e contenção de porcentagens de detalhamento | `969,418` execs (30s) |

*(Na entrega `DEL-075`, a fronteira MCP que expõe `pipeline_metrics_audit` e suas ferramentas irmãs de paridade adicionou um quinto alvo, `FuzzMCPParityTools`, aprovado com `729,115` execuções em 30s.)*

---

## Experimente Você Mesmo

Execute toda a pilha de governança e auditoria em qualquer repositório Go:

```bash
# Inspecione a contagem de regras RBAC e o diagnóstico Governance Hardening
pipeline-ai doctor

# Verifique as cadeias de hash SHA-256 nos logs PreToolUse ativos + rotacionados
pipeline-ai metrics audit -json

# Gere o dashboard HTML autocontido com o painel PreToolUse Hook Audit Log
pipeline-ai dashboard
```

- **Guia Interativo Passo a Passo (GitHub Pages):** [https://rodrigodosanjosoliveira.github.io/pipeline-ai/](https://rodrigodosanjosoliveira.github.io/pipeline-ai/)
- **Repositório Open-Source (Licença MIT):** [https://github.com/rodrigodosanjosoliveira/pipeline-ai](https://github.com/rodrigodosanjosoliveira/pipeline-ai)
