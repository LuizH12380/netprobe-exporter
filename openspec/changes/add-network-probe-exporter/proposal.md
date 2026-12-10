# Proposal

## Why

Saber se um serviço "está no ar" exige mais do que um ping: o nome resolve? A porta abre?
O HTTP devolve o código certo? O certificado vai vencer semana que vem? Ferramentas como o
blackbox_exporter resolvem isso, mas reimplementar uma versão pequena é um ótimo exercício
de **Go idiomático, observabilidade (Prometheus, Grafana, alertas, SLO) e TDD**. Precisamos de
um exporter que leia uma lista de alvos em YAML, sonde cada alvo no seu intervalo e exponha o
resultado como métricas Prometheus, prontas para dashboards e alertas.

## What Changes

- Novo binário `netprobe-exporter` com as flags `-config` (caminho do YAML) e `-listen`
  (endereço HTTP, padrão `:9115`).
- Configuração YAML com lista de alvos `{name, type, target, interval, timeout, expect_status}`
  e validação com mensagens de erro claras (campo e alvo envolvidos).
- Quatro sondas: `dns` (resolve o nome), `tcp` (conecta em `host:porta`), `http` (status e
  código esperado) e `tls` (dias até expirar o certificado).
- Métricas: `netprobe_up`, `netprobe_duration_seconds` (histogram),
  `netprobe_http_status_code`, `netprobe_tls_cert_expiry_days` e
  `netprobe_probe_errors_total{reason}`.
- Endpoints `/metrics` e `/healthz`; logs estruturados em JSON (`log/slog`); shutdown
  gracioso em SIGINT/SIGTERM.
- `deploy/` com docker compose (exporter, Prometheus com regras de alerta, Grafana com
  datasource e dashboard provisionados).

Fora de escopo nesta change: reload a quente da configuração (`/-/reload`), ICMP, sondas
com autenticação, multi-target via parâmetro de URL no estilo blackbox_exporter.

## Capabilities

### New Capabilities
- `network-probes`: configuração de alvos, execução periódica das sondas dns/tcp/http/tls,
  exposição de métricas Prometheus e ciclo de vida do processo (health, shutdown).

### Modified Capabilities
- Nenhuma.

## Impact

- Código novo em `cmd/` e `internal/`; dependências `prometheus/client_golang` e
  `go.yaml.in/yaml/v3`.
- CI com golangci-lint, `go test -race`, `go vet`, build Docker, `promtool check rules` e
  validação OpenSpec.
