// Package scheduler executa cada sonda no seu intervalo até o context acabar.
package scheduler

import (
	"context"
	"sync"
	"time"

	"github.com/LuizH12380/netprobe-exporter/internal/probe"
)

// Job é um alvo pronto para rodar.
type Job struct {
	Name     string
	Type     string
	Interval time.Duration
	Timeout  time.Duration
	Prober   probe.Prober
}

// ObserveFunc recebe o resultado de cada execução.
type ObserveFunc func(Job, probe.Result)

// Run inicia uma goroutine por job: executa a sonda imediatamente e depois a
// cada Interval, sempre com prazo Timeout. Bloqueia até ctx ser cancelado e
// todas as goroutines terminarem.
func Run(ctx context.Context, jobs []Job, observe ObserveFunc) {
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() { runJob(ctx, job, observe) })
	}
	wg.Wait()
}

func runJob(ctx context.Context, job Job, observe ObserveFunc) {
	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		probeCtx, cancel := context.WithTimeout(ctx, job.Timeout)
		res := job.Prober.Probe(probeCtx)
		cancel()
		if ctx.Err() != nil {
			// Encerrando: o resultado provavelmente é um cancelamento, não uma falha real.
			return
		}
		observe(job, res)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
