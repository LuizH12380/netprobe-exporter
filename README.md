# netprobe-exporter

[![CI](https://github.com/LuizH12380/netprobe-exporter/actions/workflows/ci.yml/badge.svg)](https://github.com/LuizH12380/netprobe-exporter/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.26-00ADD8)
[![Licença: MIT](https://img.shields.io/badge/licen%C3%A7a-MIT-blue.svg)](LICENSE)

Exporter Prometheus escrito em Go que executa **sondagens de rede** configuradas em YAML
(DNS, TCP, HTTP e TLS) e expõe o resultado em `/metrics`. Vem com uma stack de
observabilidade pronta em `deploy/`: Prometheus com regras de alerta testadas e Grafana com
dashboard provisionado (incluindo um SLO de disponibilidade de exemplo).

## Por que existe

É um projeto de portfólio para exercitar, numa fatia pequena mas completa:

- **Go idiomático**: interfaces pequenas, injeção de dependência, `context` para prazos e
  cancelamento, `log/slog`, shutdown gracioso, binário estático.
- **Observabilidade e SRE**: modelagem de métricas com rótulos de baixa cardinalidade,
  histogram para p95, regras de gravação, alertas (com `promtool test rules`), SLO e burn rate,
  dashboard como código.
- **TDD em Go**: cada pacote nasceu dos testes, usando só dublês locais
  (`httptest.Server`, listeners em `127.0.0.1`, resolver falso, certificado autoassinado gerado
  no teste). Nada de rede externa no CI; tudo roda com `go test -race`.
- **Spec-driven development** com [OpenSpec](openspec/) e decisões registradas em [ADRs](docs/adr/).

## Arquitetura

```mermaid
flowchart LR
    cfg[(netprobe.yml)] --> config[internal/config<br/>carga e validação]
    config --> main[cmd/netprobe-exporter<br/>wiring, sinais, HTTP]
    main --> sched[internal/scheduler<br/>uma goroutine por alvo]
    sched -->|"Probe(ctx com timeout)"| probes

    subgraph probes [internal/probe]
        dns[DNS<br/>Resolver injetável]
        tcp[TCP]
        http[HTTP<br/>status esperado]
        tls[TLS<br/>dias até expirar]
    end

    probes -.->|rede| alvos((example.com<br/>1.1.1.1:53))
    sched -->|Result| metrics[internal/metrics<br/>registry próprio]
    metrics --> ep["/metrics"]
    main --> hz["/healthz"]

    ep --> prom[Prometheus<br/>regras e alertas]
    prom --> graf[Grafana<br/>dashboard provisionado]
```

Cada alvo roda imediatamente na partida e depois no seu `interval`, sempre com prazo
`timeout`. SIGINT/SIGTERM cancela o `context`: o scheduler para de iniciar sondas e o servidor
HTTP é encerrado com `Shutdown` (prazo de 5 s).

## Métricas

| Métrica | Tipo | Rótulos | Descrição |
|---|---|---|---|
| `netprobe_up` | gauge | `target`, `type` | 1 se a última sonda teve sucesso, 0 se falhou |
| `netprobe_duration_seconds` | histogram | `target`, `type` | Duração das sondas (buckets de 5 ms a 10 s) |
| `netprobe_http_status_code` | gauge | `target` | Último código HTTP (0 se não houve resposta) |
| `netprobe_tls_cert_expiry_days` | gauge | `target` | Dias até o certificado expirar (negativo se expirou) |
| `netprobe_probe_errors_total` | counter | `target`, `type`, `reason` | Falhas por motivo: `timeout`, `dns`, `connect`, `tls`, `http`, `unexpected_status` |

A mensagem completa do erro vai só para o log JSON, nunca para rótulos
(ver [ADR 0002](docs/adr/0002-modelo-de-metricas.md)).

## Configuração

```yaml
targets:
  - name: example-http        # obrigatório e único; vira o rótulo "target"
    type: http                # dns | tcp | http | tls
    target: https://example.com
    interval: 15s             # padrão 30s
    timeout: 5s               # padrão 5s; precisa ser <= interval
    expect_status: 200        # só http; padrão 200; redirects não são seguidos
  - name: example-dns
    type: dns
    target: example.com       # só o nome, sem porta
  - name: cloudflare-dns-tcp
    type: tcp
    target: 1.1.1.1:53        # host:porta
  - name: example-cert
    type: tls
    target: example.com:443   # host:porta
    interval: 5m
```

A configuração é validada inteira antes de subir, e todos os problemas aparecem de uma vez:

```text
configuração netprobe.yml inválida: alvo "ping": campo "type": tipo desconhecido "icmp" (use dns, tcp, http ou tls)
alvo "lento": campo "timeout": deve ser menor ou igual a interval (10s > 5s)
```

## Como rodar

Requisitos: Go 1.26+ (local) ou Docker com o plugin compose.

### Local com `go run`

```bash
go run ./cmd/netprobe-exporter -config deploy/netprobe.yml -listen :9115
curl -s localhost:9115/metrics | grep ^netprobe_
curl -s localhost:9115/healthz   # ok
```

Flags: `-config` (padrão `netprobe.yml`), `-listen` (padrão `:9115`), `-log-level`
(`debug`, `info`, `warn`, `error`), `-version` e `-healthcheck` (usado pelo `HEALTHCHECK` da
imagem, que não tem shell).

### Stack completa com Docker Compose

```bash
docker compose -f deploy/docker-compose.yml up -d --build
```

| Serviço | URL |
|---|---|
| Exporter | http://localhost:9115/metrics |
| Prometheus (alvos, regras, alertas) | http://localhost:9090/alerts |
| Grafana (acesso anônimo de leitura; admin/admin) | http://localhost:3000/d/netprobe-overview |

As portas ficam presas em `127.0.0.1`. Para derrubar tudo, inclusive volumes:
`docker compose -f deploy/docker-compose.yml down -v`.

A imagem usa build multi-stage e `gcr.io/distroless/static-debian13:nonroot` (cerca de 12 MB,
sem shell, usuário não-root) e o compose roda o contêiner com sistema de arquivos somente leitura.

### Exemplo de saída de `/metrics`

Saída real da stack local (trecho):

```text
netprobe_duration_seconds_sum{target="cloudflare-dns-tcp",type="tcp"} 0.022701854
netprobe_duration_seconds_count{target="cloudflare-dns-tcp",type="tcp"} 1
netprobe_duration_seconds_sum{target="example-http",type="http"} 0.103400099
netprobe_duration_seconds_count{target="example-http",type="http"} 1
netprobe_http_status_code{target="example-http"} 200
netprobe_tls_cert_expiry_days{target="example-cert"} 74.40864013121626
netprobe_up{target="cloudflare-dns-tcp",type="tcp"} 1
netprobe_up{target="example-cert",type="tls"} 1
netprobe_up{target="example-dns",type="dns"} 1
netprobe_up{target="example-http",type="http"} 1
```

E o log estruturado (JSON, em stderr):

```json
{"time":"2026-12-10T14:04:41.492486187Z","level":"INFO","msg":"iniciado","version":"dev","listen":"[::]:9115","targets":4}
```

## Alertas e SLO

Definidos em [`deploy/prometheus/rules.yml`](deploy/prometheus/rules.yml) e cobertos por testes
unitários em [`deploy/prometheus/rules_test.yml`](deploy/prometheus/rules_test.yml):

| Alerta | Condição | Severidade |
|---|---|---|
| `NetprobeTargetDown` | `netprobe_up == 0` por 2 min | critical |
| `NetprobeHighLatencyP95` | p95 de 5 min acima de 1 s por 10 min | warning |
| `NetprobeCertExpiringSoon` | certificado expira em menos de 14 dias | warning |
| `NetprobeSLOBurnRateHigh` | última hora queimando o orçamento de erro 14,4x (SLO 99%) | critical |
| `NetprobeExporterDown` | Prometheus não coleta o exporter por 1 min | critical |

```bash
# valida e testa as regras sem instalar o Prometheus
docker run --rm -v "$PWD/deploy/prometheus:/rules:ro" -w /rules --entrypoint promtool \
  prom/prometheus:v3.16.0 test rules rules_test.yml
```

## Testes

```bash
go test -race ./...
go test -cover ./...
golangci-lint run
```

Cobertura atual por pacote: `config` 97%, `probe` 97%, `metrics` 100%, `scheduler` 94%,
`cmd/netprobe-exporter` 74% (inclui um teste ponta a ponta que sobe o exporter, espera a
métrica aparecer em `/metrics` e encerra pelo `context`).

O CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) roda golangci-lint, `go vet`,
`go test -race`, build da imagem Docker com smoke test, `promtool check rules` e
`promtool test rules`, e `openspec validate --all --strict`.

## Estrutura de pastas

```text
.
├── cmd/netprobe-exporter/   # main: flags, slog, HTTP, sinais, healthcheck
├── internal/
│   ├── config/              # carga e validação do YAML
│   ├── probe/               # sondas dns, tcp, http, tls (interface Prober)
│   ├── metrics/             # coletores Prometheus
│   └── scheduler/           # execução periódica por alvo
├── deploy/
│   ├── docker-compose.yml   # exporter + Prometheus + Grafana
│   ├── netprobe.yml         # alvos de exemplo
│   ├── prometheus/          # scrape config, regras e testes de regras
│   └── grafana/             # datasource e dashboard provisionados
├── docs/adr/                # decisões de arquitetura
├── openspec/                # specs vivas e changes (spec-driven)
├── Dockerfile               # multi-stage, distroless, não-root
└── .golangci.yml
```

## Documentação

- [ADRs](docs/adr/README.md): [0001 — stack](docs/adr/0001-escolha-de-stack.md),
  [0002 — modelo de métricas](docs/adr/0002-modelo-de-metricas.md).
- [OpenSpec](openspec/): especificação viva em `openspec/specs/` e histórico de changes em
  `openspec/changes/`.

## Roadmap

- [ ] `/-/reload` e recarga da configuração por SIGHUP.
- [ ] Sonda ICMP (com `CAP_NET_RAW`) e sonda DNS contra um servidor específico.
- [ ] Expiração TLS também como timestamp (`..._expiry_timestamp_seconds`).
- [ ] Exemplars ligando latência alta a logs.
- [ ] Publicação da imagem no GHCR com release automatizada.

## Licença

[MIT](LICENSE) © 2026 Luiz Henrique de Jesus
