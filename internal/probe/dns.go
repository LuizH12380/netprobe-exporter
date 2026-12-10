package probe

import (
	"context"
	"errors"
	"time"
)

// Resolver resolve nomes; *net.Resolver satisfaz esta interface.
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// DNS mede o tempo para resolver Host.
type DNS struct {
	Host     string
	Resolver Resolver
}

// Probe resolve o nome e falha se nenhum endereço for retornado.
func (d *DNS) Probe(ctx context.Context) Result {
	start := time.Now()
	addrs, err := d.Resolver.LookupHost(ctx, d.Host)
	if err == nil && len(addrs) == 0 {
		err = errors.New("resposta DNS sem endereços")
	}
	if err != nil {
		return failure(ctx, start, ReasonDNS, err)
	}
	return Result{Success: true, Duration: time.Since(start)}
}
