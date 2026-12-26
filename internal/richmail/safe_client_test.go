package richmail

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A public address must not be able to redirect into the user's network.
func TestSafeClientChecksEveryRedirect(t *testing.T) {
	for to, want := range map[string]error{
		"http://169.254.169.254/latest/": ErrRemoteBlocked,
		"http://localhost:8080/":         ErrRemoteBlocked,
		"file:///etc/passwd":             ErrRemoteBlocked,
		"https://example.com/again":      ErrRemoteRedirect, // public, but never ends
	} {
		var reached []string
		c := SafeClient(time.Second, 3)
		c.Transport = guardedTransport{roundTrip(func(r *http.Request) (*http.Response, error) {
			reached = append(reached, r.URL.Host)
			return &http.Response{
				StatusCode: http.StatusTemporaryRedirect,
				Header:     http.Header{"Location": {to}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    r,
			}, nil
		})}
		resp, err := c.Post("https://example.com/", "text/plain", strings.NewReader("x"))
		if err == nil {
			resp.Body.Close()
		}
		if !errors.Is(err, want) {
			t.Errorf("redirect to %s: err = %v, want %v", to, err, want)
		}
		for _, host := range reached {
			if host != "example.com" {
				t.Errorf("redirect to %s reached %s", to, host)
			}
		}
	}
}
