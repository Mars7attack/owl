package scan

import (
	"net/http"
	"time"
)

// HTTPChecker reports a server as healthy if it answers an HTTP request at all
// (any status code) and starting otherwise. It is only called for ports that
// are already listening, so "starting" means the port is bound but HTTP is not
// being served yet — the classic Vite/Next "still compiling" state, or a
// non-HTTP server.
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

func (h HTTPChecker) Check(url string) Status {
	resp, err := h.Client.Get(url)
	if err != nil {
		return StatusStarting
	}
	resp.Body.Close()
	return StatusHealthy
}
