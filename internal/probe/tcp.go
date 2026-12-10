package probe

import (
	"context"
	"net"
	"time"
)

// TCP mede o tempo do handshake TCP com Addr (host:porta).
type TCP struct {
	Addr string
}

// Probe abre e fecha uma conexão TCP.
func (t *TCP) Probe(ctx context.Context) Result {
	start := time.Now()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", t.Addr)
	if err != nil {
		return failure(ctx, start, ReasonConnect, err)
	}
	elapsed := time.Since(start)
	_ = conn.Close()
	return Result{Success: true, Duration: elapsed}
}
