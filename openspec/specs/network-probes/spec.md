# network-probes Specification

## Purpose

Executa sondagens de rede (DNS, TCP, HTTP e TLS) descritas num arquivo YAML validado, cada alvo no seu intervalo e com timeout próprio, e expõe o resultado como métricas Prometheus em `/metrics` (estado, duração em histogram, status HTTP, dias até a expiração do certificado e erros por motivo), com `/healthz`, logs JSON e encerramento gracioso.

## Requirements

### Requirement: Carregar e validar a configuração de alvos
O sistema SHALL load the list of targets from a YAML file, where each target has `name`, `type` (`dns`, `tcp`, `http` or `tls`), `target`, `interval`, `timeout` and an optional `expect_status`, and MUST refuse to start with an error that names the offending target and field when the configuration is invalid. Valores padrão: `interval` 30s, `timeout` 5s, `expect_status` 200 (apenas para `http`).

#### Scenario: Configuração válida
- **WHEN** o arquivo lista um alvo `http` chamado `site` com `target: https://example.com` e `interval: 15s`
- **THEN** a configuração é carregada com intervalo de 15 segundos, timeout de 5 segundos e status esperado 200

#### Scenario: Tipo desconhecido
- **WHEN** um alvo tem `type: icmp`
- **THEN** a carga falha com uma mensagem que cita o nome do alvo e o campo `type`

#### Scenario: Timeout maior que o intervalo
- **WHEN** um alvo tem `interval: 5s` e `timeout: 10s`
- **THEN** a carga falha informando que `timeout` deve ser menor ou igual a `interval`

#### Scenario: Nomes duplicados
- **WHEN** dois alvos usam o mesmo `name`
- **THEN** a carga falha citando o nome duplicado

### Requirement: Sondar resolução DNS
O sistema SHALL resolve the configured hostname using an injectable resolver and MUST report success only when at least one address is returned within the timeout.

#### Scenario: Nome resolvido
- **WHEN** o resolver retorna `192.0.2.10` para `example.com`
- **THEN** a sonda é bem-sucedida e registra a duração da resolução

#### Scenario: Nome inexistente
- **WHEN** o resolver retorna erro para `nao-existe.invalid`
- **THEN** a sonda falha com o motivo `dns`

### Requirement: Sondar conexão TCP
O sistema SHALL open a TCP connection to the configured `host:port` and MUST report the connection time on success and the reason `connect` or `timeout` on failure.

#### Scenario: Porta aberta
- **WHEN** há um listener em `127.0.0.1` na porta configurada
- **THEN** a sonda é bem-sucedida e registra a duração da conexão

#### Scenario: Porta fechada
- **WHEN** nenhuma aplicação escuta na porta configurada
- **THEN** a sonda falha com o motivo `connect`

### Requirement: Sondar HTTP com código esperado
O sistema SHALL perform an HTTP GET on the configured URL, MUST record the response status code and MUST report success only when the status code equals `expect_status`.

#### Scenario: Status esperado
- **WHEN** o servidor responde 200 e `expect_status` é 200
- **THEN** a sonda é bem-sucedida e o código 200 é registrado

#### Scenario: Status inesperado
- **WHEN** o servidor responde 503 e `expect_status` é 200
- **THEN** a sonda falha com o motivo `unexpected_status` e o código 503 é registrado

#### Scenario: Servidor lento
- **WHEN** o servidor demora mais que o `timeout` para responder
- **THEN** a sonda falha com o motivo `timeout`

### Requirement: Sondar validade do certificado TLS
O sistema SHALL complete a TLS handshake with the configured `host:port` and MUST report the number of days until the leaf certificate expires.

#### Scenario: Certificado válido
- **WHEN** o servidor apresenta um certificado confiável que expira em 30 dias
- **THEN** a sonda é bem-sucedida e informa 30 dias até a expiração

#### Scenario: Certificado não confiável
- **WHEN** o servidor apresenta um certificado assinado por uma CA desconhecida
- **THEN** a sonda falha com o motivo `tls`

### Requirement: Expor métricas Prometheus
O sistema SHALL expose on `/metrics` the gauges `netprobe_up{target,type}`, `netprobe_http_status_code{target}`, `netprobe_tls_cert_expiry_days{target}`, the histogram `netprobe_duration_seconds{target,type}` and the counter `netprobe_probe_errors_total{target,type,reason}`, updated after every probe execution.

#### Scenario: Sonda bem-sucedida
- **WHEN** a sonda `site` do tipo `http` é executada com sucesso em 120 ms
- **THEN** `netprobe_up{target="site",type="http"}` vale 1 e o histogram recebe uma observação de 0,12 s

#### Scenario: Sonda com falha
- **WHEN** a sonda `site` falha com o motivo `timeout`
- **THEN** `netprobe_up{target="site",type="http"}` vale 0 e `netprobe_probe_errors_total{target="site",type="http",reason="timeout"}` é incrementado

### Requirement: Executar sondas periodicamente e encerrar com graça
O sistema SHALL run each target immediately at startup and then on its own interval, MUST expose `/healthz` returning HTTP 200, and MUST stop probing and shut down the HTTP server gracefully when it receives SIGINT or SIGTERM.

#### Scenario: Execução periódica
- **WHEN** um alvo tem intervalo de 20 ms e o scheduler roda por 110 ms
- **THEN** a sonda é executada pelo menos 3 vezes

#### Scenario: Encerramento
- **WHEN** o context do processo é cancelado (SIGTERM)
- **THEN** nenhuma nova sonda é iniciada e o scheduler retorna
