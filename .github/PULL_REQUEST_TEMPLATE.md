## Description

Brief summary of the motivation and what was implemented or fixed.

## Linked Issue & Delivery

- Closes #<issue-number> *(optional for release/chore PRs without a tracked issue)*
- Delivery ID: `DEL-XXX` (`docs-ai/deliveries/DEL-XXX/report.md`)

## Type of Change

- [ ] `feat`: New feature
- [ ] `fix`: Bug fix
- [ ] `docs`: Documentation change
- [ ] `refactor`: Refactoring without behavioral change
- [ ] `test`: Adding or improving tests
- [ ] `ci`: Changes to CI/CD pipeline or automation

## Verification Checklist

- [ ] Code follows project invariants (Go 1.24+, pure stdlib, no external dependencies).
- [ ] Unit tests using the `testing` package were added/updated.
- [ ] `task check` (or `gofmt -l .`, `go vet ./...`, `go test -race ./...`) passed cleanly.
- [ ] `go tool pipeline-validate docs-ai/deliveries/DEL-XXX/report.md` passed (`PASSED: no issues found.`).
- [ ] Relevant documentation (`README.md`, `docs-ai/`) was updated, if applicable.
