// Comando netprobe-exporter: executa sondas de rede configuradas em YAML e
// expõe o resultado como métricas Prometheus.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/LuizH12380/netprobe-exporter/internal/config"
	"github.com/LuizH12380/netprobe-exporter/internal/metrics"
	"github.com/LuizH12380/netprobe-exporter/internal/probe"
	"github.com/LuizH12380/netprobe-exporter/internal/scheduler"
)

// version é preenchida no build com -ldflags "-X main.version=...".
var version = "dev"

const shutdownTimeout = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

// run é o programa inteiro, separado de main para poder ser testado: recebe o
// context (cancelado por sinal), os argumentos e o destino dos logs, e devolve
// o código de saída.
func run(ctx context.Context, args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("netprobe-exporter", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "netprobe.yml", "caminho do arquivo YAML com os alvos")
	listen := fs.String("listen", ":9115", "endereço HTTP para /metrics e /healthz")
	logLevel := fs.String("log-level", "info", "nível de log: debug, info, warn ou error")
	health := fs.Bool("healthcheck", false, "consulta /healthz no endereço de -listen e sai (para HEALTHCHECK do contêiner)")
	showVersion := fs.Bool("version", false, "mostra a versão e sai")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		_, _ = fmt.Fprintln(stderr, "netprobe-exporter", version)
		return 0
	}
	if *health {
		return healthcheck(*listen)
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		_, _ = fmt.Fprintf(stderr, "nível de log inválido %q\n", *logLevel)
		return 2
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("configuração inválida", "error", err.Error())
		return 1
	}
	jobs, err := buildJobs(cfg)
	if err != nil {
		logger.Error("criando sondas", "error", err.Error())
		return 1
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := metrics.New(reg)

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", *listen)
	if err != nil {
		logger.Error("abrindo porta HTTP", "listen", *listen, "error", err.Error())
		return 1
	}
	srv := &http.Server{Handler: newHandler(reg), ReadHeaderTimeout: 5 * time.Second}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	logger.Info("iniciado", "version", version, "listen", ln.Addr().String(), "targets", len(jobs))

	schedDone := make(chan struct{})
	go func() {
		scheduler.Run(ctx, jobs, func(job scheduler.Job, res probe.Result) {
			m.Observe(job.Name, job.Type, res)
			logResult(ctx, logger, job, res)
		})
		close(schedDone)
	}()

	code := 0
	select {
	case <-ctx.Done():
		logger.Info("sinal recebido, encerrando")
	case err := <-serveErr:
		logger.Error("servidor HTTP parou", "error", err.Error())
		code = 1
	}

	// O context de run pode já estar cancelado; o shutdown precisa de prazo próprio.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("encerrando servidor HTTP", "error", err.Error())
		code = 1
	}
	if code == 0 {
		<-schedDone
	}
	logger.Info("encerrado")
	return code
}

func buildJobs(cfg *config.Config) ([]scheduler.Job, error) {
	jobs := make([]scheduler.Job, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		p, err := probe.New(t)
		if err != nil {
			return nil, fmt.Errorf("alvo %q: %w", t.Name, err)
		}
		jobs = append(jobs, scheduler.Job{Name: t.Name, Type: t.Type, Interval: t.Interval, Timeout: t.Timeout, Prober: p})
	}
	return jobs, nil
}

func logResult(ctx context.Context, logger *slog.Logger, job scheduler.Job, res probe.Result) {
	attrs := []slog.Attr{
		slog.String("target", job.Name),
		slog.String("type", job.Type),
		slog.Float64("duration_seconds", res.Duration.Seconds()),
	}
	if res.StatusCode != 0 {
		attrs = append(attrs, slog.Int("status_code", res.StatusCode))
	}
	if !res.CertNotAfter.IsZero() {
		attrs = append(attrs, slog.Float64("cert_expiry_days", res.CertExpiryDays))
	}
	if res.Success {
		logger.LogAttrs(ctx, slog.LevelDebug, "sonda ok", attrs...)
		return
	}
	attrs = append(attrs, slog.String("reason", res.Reason))
	if res.Err != nil {
		attrs = append(attrs, slog.String("error", res.Err.Error()))
	}
	logger.LogAttrs(ctx, slog.LevelWarn, "sonda falhou", attrs...)
}

func newHandler(reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})
	return mux
}

// healthcheck consulta /healthz no endereço de escuta; devolve 0 se saudável.
// Existe porque a imagem distroless não tem shell nem curl.
func healthcheck(listen string) int {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
