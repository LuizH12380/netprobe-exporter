// Package config carrega e valida a configuração de alvos do netprobe-exporter.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Tipos de sonda suportados.
const (
	TypeDNS  = "dns"
	TypeTCP  = "tcp"
	TypeHTTP = "http"
	TypeTLS  = "tls"
)

// Valores padrão aplicados quando o campo é omitido.
const (
	DefaultInterval     = 30 * time.Second
	DefaultTimeout      = 5 * time.Second
	DefaultExpectStatus = 200
)

// Target é um alvo já validado e com padrões aplicados.
type Target struct {
	Name         string
	Type         string
	Target       string
	Interval     time.Duration
	Timeout      time.Duration
	ExpectStatus int // só para http; 0 nos demais tipos
}

// Config é a configuração completa do exporter.
type Config struct {
	Targets []Target
}

type rawTarget struct {
	Name         string `yaml:"name"`
	Type         string `yaml:"type"`
	Target       string `yaml:"target"`
	Interval     string `yaml:"interval"`
	Timeout      string `yaml:"timeout"`
	ExpectStatus *int   `yaml:"expect_status"`
}

type rawConfig struct {
	Targets []rawTarget `yaml:"targets"`
}

// Load lê e valida o arquivo YAML em path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lendo configuração: %w", err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("configuração %s inválida: %w", path, err)
	}
	return cfg, nil
}

// Parse decodifica e valida a configuração. Todos os problemas encontrados são
// devolvidos juntos (errors.Join), cada um citando o alvo e o campo envolvidos.
func Parse(data []byte) (*Config, error) {
	var raw rawConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("yaml inválido: %w", err)
	}
	if len(raw.Targets) == 0 {
		return nil, errors.New("nenhum alvo configurado em \"targets\"")
	}

	cfg := &Config{Targets: make([]Target, 0, len(raw.Targets))}
	seen := make(map[string]bool, len(raw.Targets))
	var errs []error
	for i, rt := range raw.Targets {
		t, targetErrs := validate(i, rt)
		errs = append(errs, targetErrs...)
		if rt.Name != "" {
			if seen[rt.Name] {
				errs = append(errs, fmt.Errorf("alvo %q: nome duplicado", rt.Name))
			}
			seen[rt.Name] = true
		}
		cfg.Targets = append(cfg.Targets, t)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

func validate(index int, rt rawTarget) (Target, []error) {
	label := fmt.Sprintf("alvo %q", rt.Name)
	if rt.Name == "" {
		label = fmt.Sprintf("alvo #%d", index+1)
	}
	var errs []error
	fail := func(field, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: campo %q: %s", label, field, fmt.Sprintf(format, args...)))
	}

	t := Target{Name: rt.Name, Type: rt.Type, Target: strings.TrimSpace(rt.Target)}

	if rt.Name == "" {
		fail("name", "obrigatório")
	}

	switch rt.Type {
	case TypeDNS, TypeTCP, TypeHTTP, TypeTLS:
	case "":
		fail("type", "obrigatório (use dns, tcp, http ou tls)")
	default:
		fail("type", "tipo desconhecido %q (use dns, tcp, http ou tls)", rt.Type)
	}

	if t.Target == "" {
		fail("target", "obrigatório")
	} else if msg := checkTarget(rt.Type, t.Target); msg != "" {
		fail("target", "%s", msg)
	}

	var err error
	if t.Interval, err = parseDuration(rt.Interval, DefaultInterval); err != nil {
		fail("interval", "%v", err)
	}
	if t.Timeout, err = parseDuration(rt.Timeout, DefaultTimeout); err != nil {
		fail("timeout", "%v", err)
	}
	if t.Interval > 0 && t.Timeout > t.Interval {
		fail("timeout", "deve ser menor ou igual a interval (%s > %s)", t.Timeout, t.Interval)
	}

	switch {
	case rt.ExpectStatus != nil && rt.Type != TypeHTTP:
		fail("expect_status", "só se aplica a alvos do tipo http")
	case rt.ExpectStatus != nil && (*rt.ExpectStatus < 100 || *rt.ExpectStatus > 599):
		fail("expect_status", "deve estar entre 100 e 599, obteve %d", *rt.ExpectStatus)
	case rt.ExpectStatus != nil:
		t.ExpectStatus = *rt.ExpectStatus
	case rt.Type == TypeHTTP:
		t.ExpectStatus = DefaultExpectStatus
	}

	return t, errs
}

func parseDuration(s string, def time.Duration) (time.Duration, error) {
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("duração inválida %q (exemplos: 500ms, 15s, 1m)", s)
	}
	if d <= 0 {
		return 0, fmt.Errorf("deve ser positivo, obteve %q", s)
	}
	return d, nil
}

// checkTarget valida o formato do campo target conforme o tipo e devolve uma
// mensagem de erro, ou "" se estiver correto.
func checkTarget(typ, target string) string {
	switch typ {
	case TypeTCP, TypeTLS:
		host, port, err := net.SplitHostPort(target)
		if err != nil || host == "" || port == "" {
			return fmt.Sprintf("esperado host:porta, obteve %q", target)
		}
	case TypeHTTP:
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Sprintf("esperada URL http:// ou https://, obteve %q", target)
		}
	case TypeDNS:
		if strings.ContainsAny(target, ":/ ") {
			return fmt.Sprintf("esperado apenas o nome do host (sem porta ou esquema), obteve %q", target)
		}
	}
	return ""
}
