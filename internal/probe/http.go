package probe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// maxBodyBytes limita quanto do corpo é lido (e descartado) por sonda.
const maxBodyBytes = 1 << 20

// HTTP faz um GET em URL e compara o status com ExpectStatus.
// Redirecionamentos não são seguidos: o status medido é o da primeira resposta.
type HTTP struct {
	URL          string
	ExpectStatus int
	// Client opcional; se nil, usa um cliente sem keep-alive e sem redirects.
	Client *http.Client

	once sync.Once
}

func (h *HTTP) client() *http.Client {
	h.once.Do(func() {
		if h.Client != nil {
			return
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true // cada sonda mede uma conexão nova
		h.Client = &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	})
	return h.Client
}

// Probe executa a requisição e registra o código de status.
func (h *HTTP) Probe(ctx context.Context) Result {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL, nil)
	if err != nil {
		return failure(ctx, start, ReasonHTTP, err)
	}
	req.Header.Set("User-Agent", "netprobe-exporter")

	resp, err := h.client().Do(req)
	if err != nil {
		reason := ReasonHTTP
		if isDialError(err) {
			reason = ReasonConnect
		}
		return failure(ctx, start, reason, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))

	res := Result{Duration: time.Since(start), StatusCode: resp.StatusCode}
	if resp.StatusCode != h.ExpectStatus {
		res.Reason = ReasonUnexpectedStatus
		res.Err = fmt.Errorf("status %d, esperado %d", resp.StatusCode, h.ExpectStatus)
		return res
	}
	res.Success = true
	return res
}
