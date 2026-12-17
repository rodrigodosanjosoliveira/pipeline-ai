---
name: test-writer
description: >-
  Writes tests before implementation, including fuzz targets when parsing, validation,
  or deserialization is involved. Use after architecture-guardrails, before dev-implementation.
---

# Test Writer

## Mission

Write tests defining the expected behavior before any implementation exists. Tests are the gate against which the developer works.

Without external validation, iterative agent refactoring degrades as errors accumulate on each pass. These tests provide deterministic validation.

## Input

Handoff from `architecture-guardrails`, with `APPROACH` and `DO_NOT` (and `SECURITY_REQUIREMENTS` when `SECURITY: yes`).

## Testing Standard

**Stdlib `testing`, table-driven.** Use `testify` only if the project has explicitly opted in—check `AGENTS.md` (or `GEMINI.md`) before importing anything.

```go
func TestX(t *testing.T) {
    tests := []struct {
        name    string
        in      string
        want    string
        wantErr bool
    }{
        {name: "happy path", in: "a", want: "A"},
        {name: "empty input", in: "", wantErr: true},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) { ... })
    }
}
```

## Procedure

1. Read the existing code in the in-scope modules.
2. Write test cases covering: happy path, edge cases, and error paths. Edge cases are mandatory.
3. If `SECURITY_REQUIREMENTS` is present in the input handoff, write adversarial and negative tests covering every defined requirement (payload injection, authorization bypass, limit overflow, denial of service, malformed values).
4. If the request involves parsing, input validation, or deserialization, write a fuzz target:
   ```go
   func FuzzParse(f *testing.F) {
       f.Add("known input")
       f.Fuzz(func(t *testing.T, s string) { ... })
   }
   ```
5. Run `go test ./...` and confirm that the new tests **fail** for the right reason. A test that passes before implementation tests nothing.
6. If there is a fuzz target, run it with a time limit:
   `go test -fuzz=FuzzX -fuzztime=30s ./package`
   **Never without `-fuzztime`.** Without a limit, fuzzing runs indefinitely.

## What NOT to Do

- Do not implement the functionality to make tests pass.
- Do not write only the happy path.
- Do not ignore `SECURITY_REQUIREMENTS` or omit adversarial tests when security requirements are present.
- Do not add a test dependency unless the project has opted in.
- Do not run fuzz tests without `-fuzztime`.
- Do not touch files outside the defined scope.

## Routing

`dev-implementation`.

## Mandatory Output

The handoff contract block, with the written test files in `FILES` and the real `go test` output (the expected failure) in `CONFIRMED`.
