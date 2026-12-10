package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestHandlerHealthz(t *testing.T) {
	srv := httptest.NewServer(newHandler(prometheus.NewRegistry()))
	defer srv.Close()

	resp, body := get(t, srv.URL+"/healthz")
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != "ok" {
		t.Errorf("/healthz = %d %q, esperado 200 ok", resp.StatusCode, body)
	}
}

func TestHandlerMetricsServesRegistry(t *testing.T) {
	reg := prometheus.NewRegistry()
	c := prometheus.NewCounter(prometheus.CounterOpts{Name: "netprobe_test_total", Help: "teste"})
	reg.MustRegister(c)
	c.Inc()
	srv := httptest.NewServer(newHandler(reg))
	defer srv.Close()

	resp, body := get(t, srv.URL+"/metrics")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "netprobe_test_total 1") {
		t.Errorf("/metrics = %d, corpo sem a métrica: %s", resp.StatusCode, body)
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	path := writeConfig(t, "targets:\n  - name: x\n    type: icmp\n    target: example.com\n")
	var stderr bytes.Buffer

	code := run(context.Background(), []string{"-config", path}, &stderr)

	if code == 0 {
		t.Fatal("run deveria falhar com configuração inválida")
	}
	if !strings.Contains(stderr.String(), `campo \"type\"`) {
		t.Errorf("log deveria citar o campo inválido: %s", stderr.String())
	}
}

func TestRunRejectsUnknownFlag(t *testing.T) {
	if code := run(context.Background(), []string{"-nao-existe"}, io.Discard); code != 2 {
		t.Errorf("flag desconhecida deveria sair com 2, saiu com %d", code)
	}
}

// TestRunEndToEnd sobe o exporter de verdade com uma sonda TCP contra um
// listener local, espera a métrica aparecer em /metrics e encerra via context.
func TestRunEndToEnd(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()

	listen := freeAddr(t)
	path := writeConfig(t, fmt.Sprintf("targets:\n  - name: local\n    type: tcp\n    target: %s\n    interval: 1s\n    timeout: 500ms\n", target.Addr()))

	ctx, cancel := context.WithCancel(context.Background())
	var logs syncBuffer
	done := make(chan int)
	go func() { done <- run(ctx, []string{"-config", path, "-listen", listen}, &logs) }()

	want := `netprobe_up{target="local",type="tcp"} 1`
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://" + listen + "/metrics") //nolint:noctx // teste
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if strings.Contains(string(b), want) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("métrica %q não apareceu em /metrics; logs:\n%s", want, logs.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	if code := healthcheck(listen); code != 0 {
		t.Errorf("healthcheck = %d, esperado 0", code)
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("run saiu com %d após o cancelamento, esperado 0; logs:\n%s", code, logs.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run não encerrou após o cancelamento")
	}
	if !strings.Contains(logs.String(), `"msg":"encerrado"`) {
		t.Errorf("esperava log JSON de encerramento, obteve:\n%s", logs.String())
	}
}

func TestHealthcheckFailsWhenServerIsDown(t *testing.T) {
	if code := healthcheck(freeAddr(t)); code == 0 {
		t.Error("healthcheck deveria falhar sem servidor")
	}
}

// --- auxiliares ---

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx // teste
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "netprobe.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}
