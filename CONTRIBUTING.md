# Contributing to `k8s-finops-xray`

Thank you for contributing!

## Principles

1. **Zero external dependencies:** Keep `go.mod` strictly Go standard library so the static binary stays tiny and easy to audit in air-gapped environments.
2. **Strictly read-only:** Never add mutating Kubernetes commands or secret-reading scopes.
3. **Test everything:** Every new rule or parser fix must include unit tests passing `go test -race ./...`.

## Local Development

```bash
make vet
make test
make build
./bin/kubectl-xray --demo
```

## Pull Request Checklist

- [ ] `go vet ./...` passes with zero warnings
- [ ] `go test -v -race ./...` passes with tests covering new behavior and edge cases
- [ ] `README.md` / `docs/ARCHITECTURE.md` updated if flags or rules changed
- [ ] Conventional, concise commit messages
