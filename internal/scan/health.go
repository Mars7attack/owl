package scan

import (
	"net/http"
	"time"
)

// HTTPChecker probes a server with a GET. Any response below 500 is healthy
// (the server is reachable and serving — redirects and 404s on "/" are normal);
// a 5xx response is StatusResponded, carrying the code so a genuinely broken
// server stands out; no response is starting (port bound but HTTP not served
// yet — Vite/Next compiling, or a non-HTTP server). It is only called for ports
// that are already listening.
type HTTPChecker struct {
	Client *http.Client
}

// DefaultHealthChecker returns an HTTPChecker with a short timeout that does
// not follow redirects (a redirect already proves the server is alive).
func DefaultHealthChecker() HTTPChecker {
	return HTTPChecker{
		Client: &http.Client{
			Timeout: 600 * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (h HTTPChecker) Check(url string) (Status, int) {
	resp, err := h.Client.Get(url)
	if err != nil {
		return StatusStarting, 0
	}
	code := resp.StatusCode
	resp.Body.Close()
	if code >= 500 {
		return StatusResponded, code
	}
	return StatusHealthy, code
}
