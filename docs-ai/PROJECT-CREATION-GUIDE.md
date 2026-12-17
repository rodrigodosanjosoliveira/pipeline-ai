# New Project Creation Guide (pipeline-ai)

> Practical, deterministic playbook for initializing new projects with the **pipeline-ai** pattern natively integrated with the **Antigravity** ecosystem.

---

## 1. Prerequisites on WSL2 / Linux

- **Go 1.24+**: Required to support the `tool` directive in `go.mod`.
- **Git** and **GitHub CLI (`gh`)**: Authenticated for Pull Request submission.
- **Node.js / npm**: Required for projects with a React / Wails frontend.

---

## 2. How to Create a New Project (1 Command)

Create the new project directory and run `pipeline-init` directly via `go run`:

```bash
mkdir ~/workspace/my-new-app
cd ~/workspace/my-new-app

go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init@latest
```

The utility starts in **interactive mode**, prompting for:
1. **Project name** (e.g., `my-new-app`)
2. **Format**:
   - `1) desktop` (Go + Wails v3 + React in a single binary)
   - `2) api` (Go API server + React UI)
   - `3) cli` (Go terminal / command-line application)
3. **Database**:
   - `1) PostgreSQL`
   - `2) MongoDB`
   - `3) DynamoDB`
4. **Go module path** (e.g., `github.com/rodrigodosanjosoliveira/my-new-app`)

---

## 3. Non-Interactive Creation (Via Flags)

For automation scripts or quick initialization without prompts:

### CLI / Terminal Example (Pure Go):
```bash
go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-ai@latest init \
  -name=my-cli \
  -type=cli \
  -db=postgres \
  -module=github.com/rodrigodosanjosoliveira/my-cli
```

### Desktop Example (Wails v3 + PostgreSQL):
```bash
go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init@latest \
  -name=desktop-manager \
  -type=desktop \
  -db=postgres \
  -module=github.com/rodrigodosanjosoliveira/desktop-manager
```

### API Example (Go API + MongoDB):
```bash
go run github.com/rodrigodosanjosoliveira/pipeline-ai/cmd/pipeline-init@latest \
  -name=catalog-api \
  -type=api \
  -db=mongo \
  -module=github.com/rodrigodosanjosoliveira/catalog-api
```

---

## 4. What Is Generated Automatically

Running the command scaffolds a ready-to-use project:

| Component | What gets configured |
|---|---|
| **Git & Hooks** | `git init` executed, `.githooks/pre-push` hook installed (blocking direct pushes to `main`), and `.gitignore` configured for Go and credentials. |
| **Go & Toolchain** | `go.mod` initialized with `tool` directives pointing to `pipeline-hook` and `pipeline-validate`. |
| **Antigravity Hooks** | `.agents/hooks.json` configured with `PreToolUse` (active blocking of protected paths) and `PostToolUse` (`gofmt -w .`). |
| **Native Skills** | All pipeline skills installed under `.agents/skills/` (`pm-triage`, `architecture-guardrails`, `test-writer`, `dev-implementation`, `code-reviewer`, `security-review`, `supply-chain-review`, `qa-validation`, `release-ops`, `docs-update`, `git-delivery`, `agent-auditor`). |
| **Governance Rules** | `AGENTS.md` and `GEMINI.md` populated from templates; contextual rules under `.agents/rules/`. |
| **Go Governance** | `.pipeline-ai.json` configured according to the chosen format (`desktop`, `api`, or `cli`). |
| **Root Documentation** | `docs-ai/01-GLOBAL-INVARIANTS.md`, `docs-ai/03-MODULE-QUICK-MAP.md`, `docs-ai/DECISIONS.md`, and deliveries structure with `INDEX.md`. |
| **Taskfile & Starter Code** | `Taskfile.yml` with deterministic tasks (`build`, `test`, `vet`, `validate`) and initial Go entrypoint (`main.go`). |

---

## 5. Getting Started in Antigravity

1. **Open the project in Antigravity IDE or Antigravity:**
   ```bash
   cd ~/workspace/my-new-app
   ```
   In Antigravity IDE: **File → Open Folder** → select your WSL2 directory.

2. **Start your first request:**
   - In the Antigravity chat, invoke the `pm-triage` skill:
   ```text
   Hi! I'd like to open a new technical request to implement feature X.
   ```
   - `pm-triage` reads `AGENTS.md`, assigns `DEL-001` in `docs-ai/deliveries/INDEX.md`, and drives the sequential stages with verified deterministic gates.
