package probe_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LuizH12380/netprobe-exporter/internal/config"
	"github.com/LuizH12380/netprobe-exporter/internal/probe"
)

// --- DNS ---------------------------------------------------------------------

type fakeResolver struct {
	addrs []string
	err   error
	delay time.Duration
	asked string
}

func (f *fakeResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	f.asked = host
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.addrs, f.err
}

func TestDNSProbeSuccess(t *testing.T) {
	r := &fakeResolver{addrs: []string{"192.0.2.10"}}
	p := &probe.DNS{Host: "example.com", Resolver: r}

	res := p.Probe(context.Background())

	if !res.Success {
		t.Fatalf("esperava sucesso, obteve %+v", res)
	}
	if r.asked != "example.com" {
		t.Errorf("resolver consultado com %q", r.asked)
	}
	if res.Duration <= 0 {
		t.Errorf("duração deve ser positiva, obteve %v", res.Duration)
	}
	if res.Reason != "" {
		t.Errorf("motivo deve ficar vazio no sucesso, obteve %q", res.Reason)
	}
}

func TestDNSProbeFailure(t *testing.T) {
	p := &probe.DNS{Host: "nao-existe.invalid", Resolver: &fakeResolver{err: &net.DNSError{Err: "no such host", Name: "nao-existe.invalid", IsNotFound: true}}}

	res := p.Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonDNS || res.Err == nil {
		t.Fatalf("esperava falha com motivo dns, obteve %+v", res)
	}
}

func TestDNSProbeEmptyAnswerIsFailure(t *testing.T) {
	p := &probe.DNS{Host: "example.com", Resolver: &fakeResolver{}}

	res := p.Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonDNS {
		t.Fatalf("resposta vazia deveria falhar com motivo dns, obteve %+v", res)
	}
}

func TestDNSProbeTimeout(t *testing.T) {
	p := &probe.DNS{Host: "example.com", Resolver: &fakeResolver{addrs: []string{"192.0.2.10"}, delay: time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	res := p.Probe(ctx)

	if res.Success || res.Reason != probe.ReasonTimeout {
		t.Fatalf("esperava falha com motivo timeout, obteve %+v", res)
	}
}

// --- TCP ---------------------------------------------------------------------

func TestTCPProbeOpenPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()

	res := (&probe.TCP{Addr: ln.Addr().String()}).Probe(context.Background())

	if !res.Success || res.Duration <= 0 {
		t.Fatalf("esperava sucesso com duração positiva, obteve %+v", res)
	}
}

func TestTCPProbeClosedPort(t *testing.T) {
	// Abre e fecha um listener para obter uma porta livre (e fechada).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	res := (&probe.TCP{Addr: addr}).Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonConnect {
		t.Fatalf("esperava falha com motivo connect, obteve %+v", res)
	}
}

func TestTCPProbeCanceledContextIsTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)

	res := (&probe.TCP{Addr: "127.0.0.1:1"}).Probe(ctx)

	if res.Success || res.Reason != probe.ReasonTimeout {
		t.Fatalf("esperava falha com motivo timeout, obteve %+v", res)
	}
}

// --- HTTP --------------------------------------------------------------------

func TestHTTPProbeExpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	res := (&probe.HTTP{URL: srv.URL, ExpectStatus: 200}).Probe(context.Background())

	if !res.Success || res.StatusCode != http.StatusOK || res.Duration <= 0 {
		t.Fatalf("esperava sucesso com status 200, obteve %+v", res)
	}
}

func TestHTTPProbeUnexpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	res := (&probe.HTTP{URL: srv.URL, ExpectStatus: 200}).Probe(context.Background())

	if res.Success || res.StatusCode != http.StatusServiceUnavailable || res.Reason != probe.ReasonUnexpectedStatus {
		t.Fatalf("esperava falha unexpected_status com 503, obteve %+v", res)
	}
}

func TestHTTPProbeDoesNotFollowRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	res := (&probe.HTTP{URL: srv.URL + "/old", ExpectStatus: 301}).Probe(context.Background())

	if !res.Success || res.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("esperava 301 sem seguir o redirect, obteve %+v", res)
	}
}

func TestHTTPProbeTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	res := (&probe.HTTP{URL: srv.URL, ExpectStatus: 200}).Probe(ctx)

	if res.Success || res.Reason != probe.ReasonTimeout || res.StatusCode != 0 {
		t.Fatalf("esperava falha timeout sem status, obteve %+v", res)
	}
}

func TestHTTPProbeConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	res := (&probe.HTTP{URL: url, ExpectStatus: 200}).Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonConnect {
		t.Fatalf("esperava falha connect, obteve %+v", res)
	}
}

// --- TLS ---------------------------------------------------------------------

// newTLSServer sobe um servidor TLS em 127.0.0.1 com um certificado autoassinado
// que expira em notAfter e devolve o endereço e um pool que confia nele.
func newTLSServer(t *testing.T, notAfter time.Time) (string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "netprobe-test"},
		NotBefore:             notAfter.Add(-365 * 24 * time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.(*tls.Conn).Handshake()
			}()
		}
	}()
	return ln.Addr().String(), pool
}

func TestTLSProbeReportsDaysUntilExpiry(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	notAfter := now.Add(30 * 24 * time.Hour)
	addr, pool := newTLSServer(t, notAfter)

	p := &probe.TLS{Addr: addr, RootCAs: pool, Now: func() time.Time { return now }}
	res := p.Probe(context.Background())

	if !res.Success {
		t.Fatalf("esperava sucesso, obteve %+v (err=%v)", res, res.Err)
	}
	if !res.CertNotAfter.Equal(notAfter) {
		t.Errorf("NotAfter = %v, esperado %v", res.CertNotAfter, notAfter)
	}
	if got := res.CertExpiryDays; got < 29.99 || got > 30.01 {
		t.Errorf("CertExpiryDays = %v, esperado 30", got)
	}
}

func TestTLSProbeUntrustedCertificate(t *testing.T) {
	addr, _ := newTLSServer(t, time.Now().Add(30*24*time.Hour))

	p := &probe.TLS{Addr: addr, RootCAs: x509.NewCertPool()}
	res := p.Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonTLS {
		t.Fatalf("esperava falha com motivo tls, obteve %+v", res)
	}
}

func TestTLSProbeExpiredCertificateFails(t *testing.T) {
	now := time.Now()
	addr, pool := newTLSServer(t, now.Add(-24*time.Hour))

	p := &probe.TLS{Addr: addr, RootCAs: pool, Now: func() time.Time { return now }}
	res := p.Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonTLS {
		t.Fatalf("certificado expirado deveria falhar com motivo tls, obteve %+v", res)
	}
	// Mesmo na falha, a validade do certificado apresentado é informada (negativa).
	if got := res.CertExpiryDays; got > -0.99 || got < -1.01 {
		t.Errorf("CertExpiryDays = %v, esperado -1", got)
	}
}

func TestTLSProbeConnectionRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	res := (&probe.TLS{Addr: addr}).Probe(context.Background())

	if res.Success || res.Reason != probe.ReasonConnect {
		t.Fatalf("esperava falha connect, obteve %+v", res)
	}
}

// --- Fábrica -----------------------------------------------------------------

func TestNewBuildsProberForEachType(t *testing.T) {
	cases := []struct {
		target config.Target
		check  func(probe.Prober) bool
	}{
		{config.Target{Type: config.TypeDNS, Target: "example.com"}, func(p probe.Prober) bool {
			d, ok := p.(*probe.DNS)
			return ok && d.Host == "example.com" && d.Resolver != nil
		}},
		{config.Target{Type: config.TypeTCP, Target: "1.1.1.1:53"}, func(p probe.Prober) bool {
			c, ok := p.(*probe.TCP)
			return ok && c.Addr == "1.1.1.1:53"
		}},
		{config.Target{Type: config.TypeHTTP, Target: "https://example.com", ExpectStatus: 204}, func(p probe.Prober) bool {
			h, ok := p.(*probe.HTTP)
			return ok && h.URL == "https://example.com" && h.ExpectStatus == 204
		}},
		{config.Target{Type: config.TypeTLS, Target: "example.com:443"}, func(p probe.Prober) bool {
			s, ok := p.(*probe.TLS)
			return ok && s.Addr == "example.com:443"
		}},
	}
	for _, tc := range cases {
		p, err := probe.New(tc.target)
		if err != nil {
			t.Fatalf("New(%s) erro: %v", tc.target.Type, err)
		}
		if !tc.check(p) {
			t.Errorf("New(%s) devolveu %#v", tc.target.Type, p)
		}
	}

	if _, err := probe.New(config.Target{Type: "icmp"}); err == nil {
		t.Error("New com tipo desconhecido deveria falhar")
	}
}
