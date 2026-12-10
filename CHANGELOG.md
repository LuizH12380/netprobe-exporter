# Changelog

Formato baseado em [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/); versões seguem [SemVer](https://semver.org/lang/pt-BR/).

## [0.1.0] - 2026-12-10

### Adicionado

- Configuração de alvos em YAML com validação completa (todos os erros de uma vez, citando alvo e campo).
- Sondas `dns`, `tcp`, `http` (código esperado, sem seguir redirects) e `tls` (dias até expirar, inclusive para certificado já vencido).
- Métricas `netprobe_up`, `netprobe_duration_seconds`, `netprobe_http_status_code`, `netprobe_tls_cert_expiry_days` e `netprobe_probe_errors_total`.
- Endpoints `/metrics` e `/healthz`, logs JSON com `log/slog`, shutdown gracioso em SIGINT/SIGTERM e flag `-healthcheck` para contêineres sem shell.
- Imagem Docker multi-stage em distroless não-root.
- `deploy/` com docker compose: Prometheus (regras de gravação, alertas e testes de regras) e Grafana (datasource e dashboard provisionados).
- CI com golangci-lint, `go vet`, `go test -race`, build Docker, `promtool` e validação OpenSpec; Dependabot.

[0.1.0]: https://github.com/LuizH12380/netprobe-exporter/releases/tag/v0.1.0
