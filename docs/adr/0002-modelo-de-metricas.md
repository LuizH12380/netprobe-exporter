# ADR 0002 — Modelo de métricas e rótulos

- **Status:** Aceito
- **Data:** 2026-12-10

## Contexto

As métricas são a interface pública do exporter: dashboards, alertas e SLOs dependem dos
nomes e rótulos. Rótulos de alta cardinalidade (mensagens de erro, IPs resolvidos) podem
explodir o número de séries no Prometheus.

## Decisão

- Prefixo `netprobe_` e rótulos fixos `target` (o `name` do YAML) e `type`.
- `netprobe_up{target,type}` (gauge 0/1): resultado da última execução.
- `netprobe_duration_seconds{target,type}` (histogram, buckets de 5 ms a 10 s): permite p95
  com `histogram_quantile` e agregação entre instâncias, o que um summary não permite.
- `netprobe_http_status_code{target}` (gauge): último código HTTP recebido (0 se não houve resposta).
- `netprobe_tls_cert_expiry_days{target}` (gauge, dias com fração): legível direto no alerta
  (`< 14`). Diverge da convenção Prometheus de expor timestamps em segundos; aceito pela
  legibilidade, já que o exporter é didático.
- `netprobe_probe_errors_total{target,type,reason}` (counter): `reason` vem de um conjunto
  fechado (`timeout`, `dns`, `connect`, `tls`, `http`, `unexpected_status`). A mensagem
  completa do erro vai só para o log.
- SLO de exemplo: disponibilidade = `avg_over_time(netprobe_up[30d])`.

## Alternativas consideradas

- **Rótulo com a mensagem de erro:** muito útil na depuração, mas cardinalidade ilimitada.
- **Summary para latência:** quantis prontos, porém não agregáveis e fixos no cliente.
- **Timestamp de expiração (`..._expiry_timestamp_seconds`), como no blackbox_exporter:**
  mais idiomático; fica como evolução possível sem quebrar a métrica atual.

## Consequências

- Número de séries previsível: (alvos × tipos) + (alvos × motivos) + buckets.
- Alertas e dashboard ficam simples de ler; quem quiser timestamps pode derivar no PromQL.
