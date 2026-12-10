# Design

## Context

Ver proposal.md (Why). Stack decidida no ADR 0001 (`docs/adr/0001-escolha-de-stack.md`) e
modelo de métricas no ADR 0002 (`docs/adr/0002-modelo-de-metricas.md`).

## Goals / Non-Goals

**Goals:**
- Fatia vertical: YAML → sondas periódicas → `/metrics` → Prometheus/Grafana/alertas.
- Toda a lógica testável sem rede externa (`httptest`, listeners em 127.0.0.1, resolver
  falso, certificado autoassinado gerado no teste), com `go test -race`.
- Imagem pequena e segura (distroless, usuário não-root).

**Non-Goals:**
- Reload a quente, ICMP, descoberta de serviços.

## Decisions

- **Pacotes:** `internal/config` (carga/validação), `internal/probe` (interface `Prober` e
  implementações), `internal/metrics` (registro e atualização), `internal/scheduler` (uma
  goroutine por alvo com `time.Ticker`), `cmd/netprobe-exporter` (wiring, HTTP, sinais).
- **Interface de sonda:** `Probe(ctx, target) Result`, em que `Result` traz `Success`,
  `Duration`, `ErrReason` (rótulo de baixa cardinalidade: `timeout`, `dns`, `connect`,
  `tls`, `unexpected_status`, `http`), `StatusCode` e `CertExpiry`. O erro bruto vai só para o log,
  nunca para rótulos (evita explosão de cardinalidade).
- **Injeção de dependências:** a sonda DNS recebe um `Resolver` (interface com
  `LookupHost`), a TLS recebe `RootCAs` e um relógio `Now func() time.Time`, a HTTP recebe
  `*http.Client` configurável. Assim os testes não tocam a rede externa.
- **Timeout:** cada execução roda com `context.WithTimeout(timeout)`; `timeout` precisa ser
  menor ou igual a `interval` (validação).
- **Registry próprio** (`prometheus.NewRegistry`) em vez do global, mais coletores de Go e de
  processo, para testes isolados com `testutil`.
- **Histogram** com buckets de 5 ms a 10 s, adequados a latência de rede; p95 calculado no
  Prometheus com `histogram_quantile`.
- **Shutdown:** `signal.NotifyContext` (SIGINT/SIGTERM) cancela o scheduler e chama
  `http.Server.Shutdown` com prazo de 5 s.

## Risks / Trade-offs

- Uma goroutine por alvo é simples, mas não limita concorrência global; aceitável para
  dezenas de alvos.
- `netprobe_tls_cert_expiry_days` em dias (float) é mais legível nos alertas, mas foge da
  convenção Prometheus de usar segundos/timestamps; registrado no ADR 0002.
