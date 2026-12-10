// Package probe implementa as sondas de rede do netprobe-exporter.
//
// Cada sonda recebe as dependências que tocam a rede (resolver, cliente HTTP,
// raízes de confiança, relógio) como campos, para que os testes usem dublês.
package probe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/LuizH12380/netprobe-exporter/internal/config"
)

// Motivos de falha. Formam um conjunto fechado porque viram rótulo de métrica.
const (
	ReasonTimeout          = "timeout"
	ReasonDNS              = "dns"
	ReasonConnect          = "connect"
	ReasonTLS              = "tls"
	ReasonHTTP             = "http"
	ReasonUnexpectedStatus = "unexpected_status"
)

// Result é o resultado de uma execução de sonda.
type Result struct {
	Success  bool
	Duration time.Duration
	// Reason é o motivo da falha (uma das constantes Reason*); vazio no sucesso.
	Reason string
	// Err é o erro original, para log. Nunca deve virar rótulo de métrica.
	Err error

	// StatusCode é o código HTTP recebido (0 se não houve resposta). Só http.
	StatusCode int
	// CertNotAfter e CertExpiryDays descrevem o certificado folha. Só tls.
	CertNotAfter   time.Time
	CertExpiryDays float64
}

// Prober executa uma sonda contra um alvo fixo. O prazo vem do ctx.
type Prober interface {
	Probe(ctx context.Context) Result
}

// New cria a sonda adequada ao tipo do alvo, com dependências reais.
func New(t config.Target) (Prober, error) {
	switch t.Type {
	case config.TypeDNS:
		return &DNS{Host: t.Target, Resolver: net.DefaultResolver}, nil
	case config.TypeTCP:
		return &TCP{Addr: t.Target}, nil
	case config.TypeHTTP:
		return &HTTP{URL: t.Target, ExpectStatus: t.ExpectStatus}, nil
	case config.TypeTLS:
		return &TLS{Addr: t.Target}, nil
	default:
		return nil, fmt.Errorf("tipo de sonda desconhecido %q", t.Type)
	}
}

// failure monta um Result de falha, trocando o motivo por timeout quando o
// prazo do ctx expirou ou o erro é de timeout.
func failure(ctx context.Context, start time.Time, reason string, err error) Result {
	if isTimeout(ctx, err) {
		reason = ReasonTimeout
	}
	return Result{Duration: time.Since(start), Reason: reason, Err: err}
}

func isTimeout(ctx context.Context, err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// isDialError informa se o erro aconteceu ao abrir a conexão TCP.
func isDialError(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}
