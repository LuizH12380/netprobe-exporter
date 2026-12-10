package metrics_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/LuizH12380/netprobe-exporter/internal/metrics"
	"github.com/LuizH12380/netprobe-exporter/internal/probe"
)

func newMetrics(t *testing.T) (*metrics.Metrics, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	return metrics.New(reg), reg
}

func TestObserveSuccess(t *testing.T) {
	m, reg := newMetrics(t)

	m.Observe("site", "http", probe.Result{Success: true, Duration: 120 * time.Millisecond, StatusCode: 200})

	want := `
# HELP netprobe_up Resultado da última sonda (1 = sucesso, 0 = falha).
# TYPE netprobe_up gauge
netprobe_up{target="site",type="http"} 1
# HELP netprobe_http_status_code Último código de status HTTP recebido (0 se não houve resposta).
# TYPE netprobe_http_status_code gauge
netprobe_http_status_code{target="site"} 200
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "netprobe_up", "netprobe_http_status_code"); err != nil {
		t.Error(err)
	}

	if n := testutil.CollectAndCount(m.Duration(), "netprobe_duration_seconds"); n != 1 {
		t.Errorf("esperava 1 série no histogram, obteve %d", n)
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != "netprobe_duration_seconds" {
			continue
		}
		h := f.GetMetric()[0].GetHistogram()
		if h.GetSampleCount() != 1 || h.GetSampleSum() < 0.119 || h.GetSampleSum() > 0.121 {
			t.Errorf("histogram: count=%d sum=%v, esperado 1 e 0.12", h.GetSampleCount(), h.GetSampleSum())
		}
	}
}

func TestObserveFailureIncrementsErrors(t *testing.T) {
	m, reg := newMetrics(t)

	fail := probe.Result{Reason: probe.ReasonTimeout, Duration: time.Second, Err: errors.New("deadline")}
	m.Observe("site", "http", fail)
	m.Observe("site", "http", fail)

	want := `
# HELP netprobe_up Resultado da última sonda (1 = sucesso, 0 = falha).
# TYPE netprobe_up gauge
netprobe_up{target="site",type="http"} 0
# HELP netprobe_probe_errors_total Total de sondas com falha, por motivo.
# TYPE netprobe_probe_errors_total counter
netprobe_probe_errors_total{reason="timeout",target="site",type="http"} 2
# HELP netprobe_http_status_code Último código de status HTTP recebido (0 se não houve resposta).
# TYPE netprobe_http_status_code gauge
netprobe_http_status_code{target="site"} 0
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "netprobe_up", "netprobe_probe_errors_total", "netprobe_http_status_code"); err != nil {
		t.Error(err)
	}
}

func TestObserveTLSExpiry(t *testing.T) {
	m, reg := newMetrics(t)

	m.Observe("cert", "tls", probe.Result{Success: true, Duration: 50 * time.Millisecond, CertNotAfter: time.Now().Add(30 * 24 * time.Hour), CertExpiryDays: 30})

	want := `
# HELP netprobe_tls_cert_expiry_days Dias até a expiração do certificado folha (negativo se já expirou).
# TYPE netprobe_tls_cert_expiry_days gauge
netprobe_tls_cert_expiry_days{target="cert"} 30
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "netprobe_tls_cert_expiry_days"); err != nil {
		t.Error(err)
	}
}

func TestObserveTLSWithoutCertificateDoesNotSetExpiry(t *testing.T) {
	m, reg := newMetrics(t)

	m.Observe("cert", "tls", probe.Result{Reason: probe.ReasonConnect})

	if n, err := testutil.GatherAndCount(reg, "netprobe_tls_cert_expiry_days"); err != nil || n != 0 {
		t.Errorf("sem certificado não deve haver série de expiração (n=%d, err=%v)", n, err)
	}
}

func TestNonHTTPTargetsDoNotExposeStatusCode(t *testing.T) {
	m, reg := newMetrics(t)

	m.Observe("resolver", "dns", probe.Result{Success: true, Duration: time.Millisecond})

	if n, err := testutil.GatherAndCount(reg, "netprobe_http_status_code"); err != nil || n != 0 {
		t.Errorf("alvo dns não deve expor status HTTP (n=%d, err=%v)", n, err)
	}
}

func TestMetricsPassLint(t *testing.T) {
	m, reg := newMetrics(t)
	m.Observe("site", "http", probe.Result{Reason: probe.ReasonUnexpectedStatus, StatusCode: 503})
	m.Observe("cert", "tls", probe.Result{Success: true, CertExpiryDays: 10})

	problems, err := testutil.GatherAndLint(reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		// Dias em vez de segundos é uma decisão consciente (ADR 0002).
		if p.Metric == "netprobe_tls_cert_expiry_days" {
			continue
		}
		t.Errorf("lint: %s: %s", p.Metric, p.Text)
	}
}
