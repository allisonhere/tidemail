package ai

import (
	"errors"
	"fmt"
	"net/http"
)

// maxResponseBytes bounds a provider's reply.
const maxResponseBytes = 8 << 20

// httpClient makes every provider request. Go drops the Authorization header
// when a redirect leaves the host, but not the x-api-key and x-goog-api-key
// ones, so a redirect to another host, or from HTTPS to HTTP, is refused.
// Callers bound the time with their context: a local model can be slow.
var httpClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		from := via[0].URL
		if req.URL.Hostname() != from.Hostname() || (from.Scheme == "https" && req.URL.Scheme != "https") {
			return fmt.Errorf("refusing redirect to %s://%s", req.URL.Scheme, req.URL.Host)
		}
		return nil
	},
}
