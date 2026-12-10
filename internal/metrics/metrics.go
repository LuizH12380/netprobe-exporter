// Package metrics define e atualiza as métricas Prometheus do exporter.
// O modelo de nomes e rótulos está descrito no ADR 0002.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LuizH12380/netprobe-exporter/internal/probe"
)

// DurationBuckets cobre de 5 ms a 10 s, faixa típica de latência de rede.
var DurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// Metrics agrupa os coletores do exporter.
type Metrics struct {
	up         *prometheus.GaugeVec
	duration   *prometheus.HistogramVec
	statusCode *prometheus.GaugeVec
	certExpiry *prometheus.GaugeVec
	errors     *prometheus.CounterVec
}

// New cria os coletores e os registra em reg.
func New(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		up: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "netprobe_up",
			Help: "Resultado da última sonda (1 = sucesso, 0 = falha).",
		}, []string{"target", "type"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "netprobe_duration_seconds",
			Help:    "Duração das sondas em segundos.",
			Buckets: DurationBuckets,
		}, []string{"target", "type"}),
		statusCode: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "netprobe_http_status_code",
			Help: "Último código de status HTTP recebido (0 se não houve resposta).",
		}, []string{"target"}),
		certExpiry: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "netprobe_tls_cert_expiry_days",
			Help: "Dias até a expiração do certificado folha (negativo se já expirou).",
		}, []string{"target"}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "netprobe_probe_errors_total",
			Help: "Total de sondas com falha, por motivo.",
		}, []string{"target", "type", "reason"}),
	}
	reg.MustRegister(m.up, m.duration, m.statusCode, m.certExpiry, m.errors)
	return m
}

// Duration expõe o histogram (útil em testes).
func (m *Metrics) Duration() *prometheus.HistogramVec { return m.duration }

// Observe registra o resultado de uma execução da sonda target do tipo typ.
func (m *Metrics) Observe(target, typ string, r probe.Result) {
	up := 0.0
	if r.Success {
		up = 1
	} else {
		m.errors.WithLabelValues(target, typ, r.Reason).Inc()
	}
	m.up.WithLabelValues(target, typ).Set(up)
	m.duration.WithLabelValues(target, typ).Observe(r.Duration.Seconds())

	switch typ {
	case "http":
		m.statusCode.WithLabelValues(target).Set(float64(r.StatusCode))
	case "tls":
		if !r.CertNotAfter.IsZero() || r.CertExpiryDays != 0 {
			m.certExpiry.WithLabelValues(target).Set(r.CertExpiryDays)
		}
	}
}
