# Contributing Guide — pipeline-ai

Thank you for your interest in contributing to **pipeline-ai**! 🎉

This repository provides an engineering toolkit and pattern for AI-agent-assisted development with deterministic governance. Any contribution that strengthens reliability, simplifies usage, or expands capabilities within the project's invariants is very welcome.

---

## Project Principles and Invariants

Before proposing changes to code or tooling, keep in mind the invariants that safeguard architectural integrity:

1. **Go 1.24+**: We use the native `tool` directive in `go.mod`.
2. **Zero External Dependencies**: The toolkit binaries (`pipeline-ai`, `pipeline-hook`, `pipeline-validate`, `pipeline-init`) rely strictly on the Go standard library (`stdlib`). No external dependency should be added without prior discussion and compelling justification.
3. **TDD with the Standard Library (`testing`)**: All new code must include table-driven unit tests.
4. **No CGO**: Builds must be 100% pure Go (`CGO_ENABLED=0`) to preserve portability and cross-compilation between Linux/WSL2 and Windows.
5. **Deterministic Formatting**: All Go code must be formatted with `gofmt`.

---

## Workflow (Branch → PR)

Guidelines for the development lifecycle:

1. **Open or find an Issue**: For non-trivial changes, open an issue describing the problem or proposal before writing code.
2. **Create a Branch**:
   - `feat/{feature-name}` for new features.
   - `fix/{bug-description}` for bug fixes.
   - `docs/{topic}` for documentation improvements.
   - Direct pushes to `main` are blocked by the local hook (`.githooks/pre-push`) and repository branch protection.
3. **Conventional Commits**: Follow the commit convention:
   - `feat(scope): concise description`
   - `fix(scope): concise description`
   - `docs(scope): concise description`
   - `test(scope): concise description`
   - `refactor(scope): concise description`
4. **Local Validation**: Before opening a Pull Request, run the mandatory gates:
   ```bash
   task check
   # or manually:
   gofmt -l .
   go vet ./...
   go test -race -v ./...
   ```
5. **Open the Pull Request**: Fill out the PR template detailing the motivation, scope of change, and test evidence.

---

## Useful Task Commands

If you have [Task](https://taskfile.dev/) installed, you can use these shortcuts:

| Command | Description |
|---|---|
| `task check` | Runs formatting check, `go vet`, and tests |
| `task test` | Runs all unit tests |
| `task test:race` | Runs tests with the race detector (`-race`) |
| `task fmt` | Formats code with `gofmt` |
| `task vet` | Runs `go vet` across all packages |
| `task build` | Builds all binaries under `cmd/` |
| `task vuln` | Runs `govulncheck` for security auditing |

---

## Code of Conduct

We expect all interactions in this repository (issues, PRs, discussions) to be guided by mutual respect, courtesy, active listening, and a focus on constructive solutions. See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) for details.
