# ADR 0001 — Escolha de stack e arquitetura

- **Status:** Aceito
- **Data:** 2026-12-10

## Contexto

O netprobe-exporter executa sondagens de rede (DNS, TCP, HTTP, TLS) e expõe o resultado
para o Prometheus. O projeto existe para exercitar **Go idiomático, observabilidade e TDD**,
então a stack precisa:

- gerar um binário estático pequeno, fácil de empacotar em contêiner sem shell;
- ter uma biblioteca de métricas oficial e madura;
- permitir testar as sondas **sem rede externa** (CI determinístico);
- rodar várias sondas concorrentes com cancelamento simples.

## Decisão

- **Go 1.26** com módulos; binário estático (`CGO_ENABLED=0`).
- **prometheus/client_golang** com *registry* próprio (não o global).
- **go.yaml.in/yaml/v3** (fork mantido do antigo `gopkg.in/yaml.v3`) para a configuração, com `KnownFields(true)` (campo desconhecido é erro).
- **log/slog** com `JSONHandler` para logs estruturados (sem dependência externa).
- **net/http** da biblioteca padrão para `/metrics` e `/healthz`.
- **Arquitetura em pacotes `internal/`:** `config`, `probe` (interface `Prober` com
  dependências injetáveis), `metrics`, `scheduler`; `cmd/netprobe-exporter` só faz o wiring.
- **Testes** com o pacote `testing` da biblioteca padrão, `httptest`, listeners em
  `127.0.0.1` e certificados autoassinados gerados em memória; `go test -race` no CI.
- **golangci-lint v2** para lint.
- **Imagem** multi-stage: build em `golang:1.26`, runtime em
  `gcr.io/distroless/static-debian12:nonroot`.

## Alternativas consideradas

- **Python + prometheus_client:** rápido de escrever, mas imagem maior e concorrência menos
  natural; o objetivo é praticar Go.
- **Usar o blackbox_exporter pronto:** é a escolha certa em produção, mas não exercita
  implementação, testes e modelagem de métricas.
- **testify/gomock:** ergonomia melhor, porém a biblioteca padrão é suficiente e mantém as
  dependências mínimas; dublês são escritos à mão via interfaces.
- **Imagem `scratch`:** ainda menor, mas sem certificados de CA nem usuário não-root
  pré-configurado; distroless `static:nonroot` traz os dois.
- **viper/koanf para configuração:** recursos demais para um único arquivo YAML.

## Consequências

- Positivas: binário único, imagem com poucos MB, testes rápidos e sem rede, poucas
  dependências diretas.
- Negativas: sem shell na imagem (depuração via `docker compose exec` não funciona; usar logs
  e `/metrics`); o healthcheck do contêiner precisa ser feito pelo próprio binário ou por fora.
