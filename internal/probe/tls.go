package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"time"
)

// TLS faz o handshake com Addr (host:porta) e mede a validade do certificado.
type TLS struct {
	Addr string
	// RootCAs opcional; nil usa as raízes do sistema.
	RootCAs *x509.CertPool
	// Now opcional (relógio injetável); nil usa time.Now.
	Now func() time.Time
}

func (t *TLS) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Probe completa o handshake verificando a cadeia e calcula os dias até a
// expiração do certificado folha. Se a verificação falhar, ainda informa a
// validade do certificado apresentado (útil para alertar certificado vencido).
func (t *TLS) Probe(ctx context.Context) Result {
	start := time.Now()
	host, _, err := net.SplitHostPort(t.Addr)
	if err != nil {
		return failure(ctx, start, ReasonTLS, err)
	}
	now := t.now()
	d := tls.Dialer{Config: &tls.Config{
		ServerName: host,
		RootCAs:    t.RootCAs,
		MinVersion: tls.VersionTLS12,
		Time:       func() time.Time { return now },
	}}

	conn, err := d.DialContext(ctx, "tcp", t.Addr)
	if err != nil {
		reason := ReasonTLS
		if isDialError(err) {
			reason = ReasonConnect
		}
		res := failure(ctx, start, reason, err)
		var verr *tls.CertificateVerificationError
		if errors.As(err, &verr) && len(verr.UnverifiedCertificates) > 0 {
			setExpiry(&res, verr.UnverifiedCertificates[0], now)
		}
		return res
	}
	elapsed := time.Since(start)
	defer func() { _ = conn.Close() }()

	res := Result{Success: true, Duration: elapsed}
	if certs := conn.(*tls.Conn).ConnectionState().PeerCertificates; len(certs) > 0 {
		setExpiry(&res, certs[0], now)
	}
	return res
}

func setExpiry(res *Result, leaf *x509.Certificate, now time.Time) {
	res.CertNotAfter = leaf.NotAfter
	res.CertExpiryDays = leaf.NotAfter.Sub(now).Hours() / 24
}
