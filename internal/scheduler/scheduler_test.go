package scheduler_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LuizH12380/netprobe-exporter/internal/probe"
	"github.com/LuizH12380/netprobe-exporter/internal/scheduler"
)

type countingProber struct {
	calls       atomic.Int64
	sawDeadline atomic.Bool
}

func (c *countingProber) Probe(ctx context.Context) probe.Result {
	c.calls.Add(1)
	if _, ok := ctx.Deadline(); ok {
		c.sawDeadline.Store(true)
	}
	return probe.Result{Success: true}
}

type recorder struct {
	mu      sync.Mutex
	results map[string]int
}

func (r *recorder) observe(job scheduler.Job, _ probe.Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.results == nil {
		r.results = map[string]int{}
	}
	r.results[job.Name]++
}

func (r *recorder) count(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.results[name]
}

func TestRunProbesImmediatelyAndPeriodically(t *testing.T) {
	p := &countingProber{}
	rec := &recorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Millisecond)
	defer cancel()

	scheduler.Run(ctx, []scheduler.Job{{Name: "a", Type: "tcp", Interval: 20 * time.Millisecond, Timeout: 10 * time.Millisecond, Prober: p}}, rec.observe)

	if got := p.calls.Load(); got < 3 {
		t.Errorf("esperava pelo menos 3 execuções em 110ms com intervalo de 20ms, obteve %d", got)
	}
	if rec.count("a") != int(p.calls.Load()) {
		t.Errorf("cada execução deve ser observada: %d observações para %d execuções", rec.count("a"), p.calls.Load())
	}
	if !p.sawDeadline.Load() {
		t.Error("a sonda deve receber um context com prazo (timeout)")
	}
}

func TestRunRunsJobsIndependently(t *testing.T) {
	fast, slow := &countingProber{}, &countingProber{}
	rec := &recorder{}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	scheduler.Run(ctx, []scheduler.Job{
		{Name: "fast", Interval: 10 * time.Millisecond, Timeout: 5 * time.Millisecond, Prober: fast},
		{Name: "slow", Interval: time.Hour, Timeout: time.Second, Prober: slow},
	}, rec.observe)

	if slow.calls.Load() != 1 {
		t.Errorf("o alvo lento deve rodar só na partida, rodou %d vezes", slow.calls.Load())
	}
	if fast.calls.Load() < 3 {
		t.Errorf("o alvo rápido deveria rodar várias vezes, rodou %d", fast.calls.Load())
	}
}

func TestRunReturnsWhenContextIsCanceled(t *testing.T) {
	p := &countingProber{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		scheduler.Run(ctx, []scheduler.Job{{Name: "a", Interval: time.Hour, Timeout: time.Second, Prober: p}}, func(scheduler.Job, probe.Result) {})
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run não retornou após o cancelamento do context")
	}
	before := p.calls.Load()
	time.Sleep(20 * time.Millisecond)
	if p.calls.Load() != before {
		t.Error("nenhuma sonda deve rodar depois do cancelamento")
	}
}
