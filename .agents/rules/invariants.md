# Pipeline Invariants

Mandatory guidelines and constraints for any development in this project:

1. **Go 1.24+**: The `tool` directive in `go.mod` is not supported by earlier versions.
2. **Tests with stdlib `testing`**: Table-driven tests by default. Use `testify` only if the project explicitly opts in.
3. **No CGO in desktop projects**: Essential to keep WSL2 -> Windows cross-compilation working without Docker containers.
4. **External dependencies require justification**: The standard library covers most needs. Any change to `go.mod` or `go.sum` requires passing through `supply-chain-review`.
5. **No secrets in code**: Keys, tokens, and credentials must come exclusively from environment variables.
6. **Active code protection**: Direct edits to protected paths outside authorized agents are blocked at runtime via the `PreToolUse` hook.
7. **Deterministic automatic formatting**: Every edited file is formatted with `gofmt -w` via the `PostToolUse` hook.
