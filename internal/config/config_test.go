package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuizH12380/netprobe-exporter/internal/config"
)

func TestParseValidConfigAppliesDefaults(t *testing.T) {
	data := []byte(`
targets:
  - name: site
    type: http
    target: https://example.com
    interval: 15s
  - name: resolver
    type: dns
    target: example.com
  - name: dns-tcp
    type: tcp
    target: 1.1.1.1:53
    interval: 10s
    timeout: 2s
  - name: cert
    type: tls
    target: example.com:443
    interval: 1h
`)
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatalf("Parse() erro inesperado: %v", err)
	}
	if len(cfg.Targets) != 4 {
		t.Fatalf("esperava 4 alvos, obteve %d", len(cfg.Targets))
	}

	site := cfg.Targets[0]
	if site.Name != "site" || site.Type != config.TypeHTTP || site.Target != "https://example.com" {
		t.Errorf("alvo site incorreto: %+v", site)
	}
	if site.Interval != 15*time.Second {
		t.Errorf("interval = %v, esperado 15s", site.Interval)
	}
	if site.Timeout != config.DefaultTimeout {
		t.Errorf("timeout = %v, esperado padrão %v", site.Timeout, config.DefaultTimeout)
	}
	if site.ExpectStatus != 200 {
		t.Errorf("expect_status = %d, esperado 200", site.ExpectStatus)
	}

	resolver := cfg.Targets[1]
	if resolver.Interval != config.DefaultInterval {
		t.Errorf("interval padrão = %v, esperado %v", resolver.Interval, config.DefaultInterval)
	}
	if resolver.ExpectStatus != 0 {
		t.Errorf("expect_status deve ficar 0 fora de http, obteve %d", resolver.ExpectStatus)
	}

	if got := cfg.Targets[2].Timeout; got != 2*time.Second {
		t.Errorf("timeout = %v, esperado 2s", got)
	}
}

func TestParseCustomExpectStatus(t *testing.T) {
	cfg, err := config.Parse([]byte(`
targets:
  - name: redirect
    type: http
    target: http://example.com/old
    expect_status: 301
`))
	if err != nil {
		t.Fatalf("Parse() erro inesperado: %v", err)
	}
	if cfg.Targets[0].ExpectStatus != 301 {
		t.Errorf("expect_status = %d, esperado 301", cfg.Targets[0].ExpectStatus)
	}
}

func TestParseInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string // trechos que a mensagem de erro deve conter
	}{
		{
			name: "sem alvos",
			yaml: "targets: []\n",
			want: []string{"nenhum alvo"},
		},
		{
			name: "tipo desconhecido",
			yaml: "targets:\n  - name: ping\n    type: icmp\n    target: example.com\n",
			want: []string{`alvo "ping"`, `campo "type"`, "icmp"},
		},
		{
			name: "nome ausente",
			yaml: "targets:\n  - type: dns\n    target: example.com\n",
			want: []string{"alvo #1", `campo "name"`},
		},
		{
			name: "target ausente",
			yaml: "targets:\n  - name: x\n    type: dns\n",
			want: []string{`alvo "x"`, `campo "target"`},
		},
		{
			name: "timeout maior que interval",
			yaml: "targets:\n  - name: lento\n    type: tcp\n    target: example.com:80\n    interval: 5s\n    timeout: 10s\n",
			want: []string{`alvo "lento"`, `campo "timeout"`, "interval"},
		},
		{
			name: "duração inválida",
			yaml: "targets:\n  - name: x\n    type: dns\n    target: example.com\n    interval: cinco\n",
			want: []string{`alvo "x"`, `campo "interval"`},
		},
		{
			name: "duração não positiva",
			yaml: "targets:\n  - name: x\n    type: dns\n    target: example.com\n    timeout: 0s\n",
			want: []string{`alvo "x"`, `campo "timeout"`},
		},
		{
			name: "nomes duplicados",
			yaml: "targets:\n  - name: a\n    type: dns\n    target: example.com\n  - name: a\n    type: dns\n    target: example.org\n",
			want: []string{`alvo "a"`, "duplicado"},
		},
		{
			name: "tcp sem porta",
			yaml: "targets:\n  - name: x\n    type: tcp\n    target: example.com\n",
			want: []string{`alvo "x"`, `campo "target"`, "host:porta"},
		},
		{
			name: "tls sem porta",
			yaml: "targets:\n  - name: x\n    type: tls\n    target: example.com\n",
			want: []string{`alvo "x"`, "host:porta"},
		},
		{
			name: "http sem esquema",
			yaml: "targets:\n  - name: x\n    type: http\n    target: example.com\n",
			want: []string{`alvo "x"`, `campo "target"`, "URL"},
		},
		{
			name: "dns com porta",
			yaml: "targets:\n  - name: x\n    type: dns\n    target: example.com:53\n",
			want: []string{`alvo "x"`, `campo "target"`},
		},
		{
			name: "expect_status fora da faixa",
			yaml: "targets:\n  - name: x\n    type: http\n    target: https://example.com\n    expect_status: 42\n",
			want: []string{`alvo "x"`, `campo "expect_status"`},
		},
		{
			name: "expect_status em tipo não http",
			yaml: "targets:\n  - name: x\n    type: tcp\n    target: example.com:80\n    expect_status: 200\n",
			want: []string{`alvo "x"`, `campo "expect_status"`, "http"},
		},
		{
			name: "campo desconhecido",
			yaml: "targets:\n  - name: x\n    type: dns\n    target: example.com\n    intervalo: 5s\n",
			want: []string{"intervalo"},
		},
		{
			name: "yaml malformado",
			yaml: "targets: [\n",
			want: []string{"yaml"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.yaml))
			if err == nil {
				t.Fatal("Parse() deveria falhar")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("erro %q não contém %q", err.Error(), w)
				}
			}
		})
	}
}

func TestParseReportsAllErrorsAtOnce(t *testing.T) {
	_, err := config.Parse([]byte(`
targets:
  - name: a
    type: icmp
    target: example.com
  - name: b
    type: tcp
    target: example.com
`))
	if err == nil {
		t.Fatal("Parse() deveria falhar")
	}
	for _, w := range []string{`alvo "a"`, `alvo "b"`} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("erro %q não contém %q", err.Error(), w)
		}
	}
}

func TestLoadReadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "netprobe.yml")
	if err := os.WriteFile(path, []byte("targets:\n  - name: x\n    type: dns\n    target: example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() erro inesperado: %v", err)
	}
	if len(cfg.Targets) != 1 {
		t.Errorf("esperava 1 alvo, obteve %d", len(cfg.Targets))
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "nao-existe.yml"))
	if err == nil || !strings.Contains(err.Error(), "nao-existe.yml") {
		t.Errorf("esperava erro citando o arquivo, obteve %v", err)
	}
}
