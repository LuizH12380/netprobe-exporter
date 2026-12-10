# Tasks

## 1. Projeto e decisões

- [ ] 1.1 Criar `go.mod` (Go 1.26), estrutura `cmd/` e `internal/`, e `.golangci.yml`
- [ ] 1.2 Registrar ADR 0001 (stack) e ADR 0002 (modelo de métricas)

## 2. Configuração (TDD)

- [ ] 2.1 Escrever testes de carga e validação do YAML (campos obrigatórios, tipos, durações, nomes duplicados, `expect_status`) e depois implementar `internal/config`

## 3. Sondas (TDD)

- [ ] 3.1 Escrever testes da sonda DNS com resolver falso e depois implementar
- [ ] 3.2 Escrever testes da sonda TCP com listener em 127.0.0.1 e depois implementar
- [ ] 3.3 Escrever testes da sonda HTTP com `httptest.Server` e depois implementar
- [ ] 3.4 Escrever testes da sonda TLS com certificado autoassinado e depois implementar

## 4. Métricas, agendamento e processo (TDD)

- [ ] 4.1 Escrever testes do registro de métricas com `testutil` e depois implementar `internal/metrics`
- [ ] 4.2 Escrever testes do scheduler (execução periódica e parada pelo context) e depois implementar
- [ ] 4.3 Escrever testes do servidor HTTP (`/metrics`, `/healthz`) e depois implementar o `main` com slog JSON e shutdown gracioso

## 5. Entrega

- [ ] 5.1 Dockerfile multi-stage (distroless, não-root) e `deploy/` com Prometheus, regras de alerta e Grafana provisionado
- [ ] 5.2 CI (golangci-lint, `go vet`, `go test -race`, build Docker, `promtool check rules`, `openspec validate`) e Dependabot
- [ ] 5.3 README em pt-BR com arquitetura, como rodar e exemplo de `/metrics`
