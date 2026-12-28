package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

// msTestServer stands in for login.microsoftonline.com. tokenResponses is
// consumed one per poll; a response of "pending" yields authorization_pending.
type msTestServer struct {
	srv        *httptest.Server
	tokenCalls atomic.Int32
	tokenFn    func(call int32, w http.ResponseWriter)
}

func newMSTestServer(t *testing.T, tokenFn func(call int32, w http.ResponseWriter)) *msTestServer {
	t.Helper()
	ts := &msTestServer{tokenFn: tokenFn}
	mux := http.NewServeMux()
	mux.HandleFunc("/devicecode", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"device_code":"dev-123","user_code":"ABCD-EFGH","verification_uri":"https://microsoft.com/devicelogin","expires_in":900,"interval":1}`)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		ts.tokenFn(ts.tokenCalls.Add(1), w)
	})
	ts.srv = httptest.NewServer(mux)
	t.Cleanup(ts.srv.Close)

	old := msEndpoint
	msEndpoint = oauth2.Endpoint{
		AuthURL:       ts.srv.URL + "/authorize",
		TokenURL:      ts.srv.URL + "/token",
		DeviceAuthURL: ts.srv.URL + "/devicecode",
	}
	t.Cleanup(func() { msEndpoint = old })
	return ts
}

func writePending(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprint(w, `{"error":"authorization_pending"}`)
}

func writeToken(w http.ResponseWriter, access, refresh string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    3600,
		"refresh_token": refresh,
	})
}

func TestStartMSDeviceFlow(t *testing.T) {
	newMSTestServer(t, func(_ int32, w http.ResponseWriter) { writePending(w) })
	da, err := StartMSDeviceFlow(context.Background(), "client-id")
	if err != nil {
		t.Fatalf("StartMSDeviceFlow: %v", err)
	}
	if da.UserCode != "ABCD-EFGH" {
		t.Errorf("user code = %q, want ABCD-EFGH", da.UserCode)
	}
	if da.VerificationURI != "https://microsoft.com/devicelogin" {
		t.Errorf("verification uri = %q", da.VerificationURI)
	}
}

func TestPollMSDeviceTokenPendingThenSuccess(t *testing.T) {
	newMSTestServer(t, func(call int32, w http.ResponseWriter) {
		if call == 1 {
			writePending(w)
			return
		}
		writeToken(w, "access-1", "refresh-1")
	})
	da, err := StartMSDeviceFlow(context.Background(), "client-id")
	if err != nil {
		t.Fatalf("StartMSDeviceFlow: %v", err)
	}
	tok, err := PollMSDeviceToken(context.Background(), "client-id", da)
	if err != nil {
		t.Fatalf("PollMSDeviceToken: %v", err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh-1" {
		t.Errorf("token = %q/%q, want access-1/refresh-1", tok.AccessToken, tok.RefreshToken)
	}
}

func TestPollMSDeviceTokenCancel(t *testing.T) {
	newMSTestServer(t, func(_ int32, w http.ResponseWriter) { writePending(w) })
	da, err := StartMSDeviceFlow(context.Background(), "client-id")
	if err != nil {
		t.Fatalf("StartMSDeviceFlow: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	done := make(chan error, 1)
	go func() {
		_, err := PollMSDeviceToken(ctx, "client-id", da)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error after cancel, got nil")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PollMSDeviceToken did not return after ctx cancel")
	}
}

func TestMSAccessTokenCachesAndRotates(t *testing.T) {
	ts := newMSTestServer(t, func(_ int32, w http.ResponseWriter) {
		writeToken(w, "access-new", "refresh-rotated")
	})
	const account = "rotate-test"
	ForgetMSToken(account)
	t.Cleanup(func() { ForgetMSToken(account) })

	var persistedName, persistedToken string
	oldPersist := PersistRefreshToken
	PersistRefreshToken = func(name, tok string) error { persistedName, persistedToken = name, tok; return nil }
	t.Cleanup(func() { PersistRefreshToken = oldPersist })

	got, err := MSAccessToken(context.Background(), "client-id", account, "refresh-seed")
	if err != nil {
		t.Fatalf("MSAccessToken: %v", err)
	}
	if got != "access-new" {
		t.Errorf("access token = %q, want access-new", got)
	}
	if persistedName != account || persistedToken != "refresh-rotated" {
		t.Errorf("persisted %q/%q, want %s/refresh-rotated", persistedName, persistedToken, account)
	}
	if tok, ok := LatestRefreshToken(account); !ok || tok != "refresh-rotated" {
		t.Errorf("LatestRefreshToken = %q,%v, want refresh-rotated,true", tok, ok)
	}

	// Second call must hit the cache, not the network.
	if _, err := MSAccessToken(context.Background(), "client-id", account, "refresh-seed"); err != nil {
		t.Fatalf("MSAccessToken (cached): %v", err)
	}
	if n := ts.tokenCalls.Load(); n != 1 {
		t.Errorf("token endpoint called %d times, want 1", n)
	}
}

func TestMSAccessTokenNoRefreshToken(t *testing.T) {
	const account = "empty-test"
	ForgetMSToken(account)
	t.Cleanup(func() { ForgetMSToken(account) })
	if _, err := MSAccessToken(context.Background(), "client-id", account, ""); err == nil ||
		!strings.Contains(err.Error(), "no refresh token") {
		t.Errorf("expected 'no refresh token' error, got %v", err)
	}
}

func TestExtractAuthCodeMicrosoftStyle(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"M.C511_BAY.2.abc-def", "M.C511_BAY.2.abc-def"},
		{"  M.C511_BAY.2.abc-def\n", "M.C511_BAY.2.abc-def"},
		{"https://localhost/?code=M.C511_BAY.2.abc&state=tidemail", "M.C511_BAY.2.abc"},
		{"https://localhost/?state=tidemail&code=M.C511_BAY.2.abc", "M.C511_BAY.2.abc"},
		{"https://localhost/#code=frag-code&state=x", "frag-code"},
		{"localhost/?code=no-scheme", "no-scheme"},
		{"", ""},
		{"error=access_denied&error_description=denied", ""},
	}
	for _, tc := range cases {
		if got := ExtractAuthCode(tc.in); got != tc.want {
			t.Errorf("ExtractAuthCode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

type msCodeServer struct {
	srv      *httptest.Server
	calls    atomic.Int32
	mu       sync.Mutex
	code     string
	verifier string
	redirect string
}

func newMSCodeServer(t *testing.T) *msCodeServer {
	t.Helper()
	ts := &msCodeServer{}
	ts.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.calls.Add(1)
		_ = r.ParseForm()
		ts.mu.Lock()
		ts.code = r.Form.Get("code")
		ts.verifier = r.Form.Get("code_verifier")
		ts.redirect = r.Form.Get("redirect_uri")
		ts.mu.Unlock()
		writeToken(w, "access-ac", "refresh-ac")
	}))
	t.Cleanup(ts.srv.Close)
	old := msEndpoint
	msEndpoint = oauth2.Endpoint{AuthURL: ts.srv.URL + "/authorize", TokenURL: ts.srv.URL + "/token"}
	t.Cleanup(func() { msEndpoint = old })
	return ts
}

func (ts *msCodeServer) captured() (code, verifier, redirect string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.code, ts.verifier, ts.redirect
}

func msStateFromAuthURL(t *testing.T, flow *MSAuthCodeFlow) (string, url.Values) {
	t.Helper()
	u, err := url.Parse(flow.AuthURL)
	if err != nil {
		t.Fatalf("parse AuthURL: %v", err)
	}
	q := u.Query()
	return q.Get("state"), q
}

func msCodeCallbackURL(state, code string) string {
	q := url.Values{}
	if state != "" {
		q.Set("state", state)
	}
	if code != "" {
		q.Set("code", code)
	}
	return "https://localhost/?" + q.Encode()
}

func TestMSAuthCodeFlowUsesRandomState(t *testing.T) {
	f1 := NewMSAuthCodeFlow("tb-client-id")
	f2 := NewMSAuthCodeFlow("tb-client-id")
	s1, q1 := msStateFromAuthURL(t, f1)
	s2, _ := msStateFromAuthURL(t, f2)
	if s1 == "" || s1 == "tidemail" {
		t.Errorf("state = %q, want random non-tidemail state", s1)
	}
	if s1 == s2 {
		t.Errorf("two flows share state %q", s1)
	}
	for _, frag := range []string{"code_challenge=", "code_challenge_method=S256", "redirect_uri=https%3A%2F%2Flocalhost", "prompt=select_account"} {
		if !strings.Contains(f1.AuthURL, frag) {
			t.Errorf("AuthURL missing %q", frag)
		}
	}

	srv := newMSCodeServer(t)
	if _, err := f1.Exchange(context.Background(), msCodeCallbackURL(s1, "the-code")); err != nil {
		t.Fatalf("valid Exchange: %v", err)
	}
	_, verifier, _ := srv.captured()
	if verifier == "" {
		t.Fatal("token request had no PKCE verifier")
	}
	if s1 == verifier {
		t.Fatal("state must not equal the PKCE verifier")
	}
	if got, want := q1.Get("code_challenge"), oauth2.S256ChallengeFromVerifier(verifier); got != want {
		t.Fatalf("code_challenge = %q, want S256(verifier) %q", got, want)
	}
}

func TestMSAuthCodeFlowRejectsStateMismatch(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	state, _ := msStateFromAuthURL(t, f)
	const wantErr = "auth: sign-in state does not match; use the current sign-in URL"
	cases := map[string]string{
		"mismatched": "https://localhost/?code=the-code&state=wrong",
		"missing":    "https://localhost/?code=the-code",
		"empty":      "https://localhost/?code=the-code&state=",
		"duplicate":  "https://localhost/?code=the-code&state=" + url.QueryEscape(state) + "&state=evil",
	}
	for name, pasted := range cases {
		t.Run(name, func(t *testing.T) {
			before := srv.calls.Load()
			_, err := f.Exchange(context.Background(), pasted)
			if err == nil || err.Error() != wantErr {
				t.Fatalf("Exchange(%q) error = %v, want %q", pasted, err, wantErr)
			}
			if srv.calls.Load() != before {
				t.Fatal("rejected state callback made a token request")
			}
		})
	}
}

func TestMSAuthCodeFlowRejectsUnexpectedCallbackShape(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	state, _ := msStateFromAuthURL(t, f)
	const wantErr = "auth: paste the redirect URL from this sign-in attempt"
	cases := []string{
		"https://evil.example/?code=the-code&state=" + url.QueryEscape(state),
		"http://localhost/?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost:8443/?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost:443/?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost:/?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost//?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost/other?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost/?code=the-code&state=" + url.QueryEscape(state) + "#frag",
		"https://user@localhost/?code=the-code&state=" + url.QueryEscape(state),
		"https://localhost/%2F?code=the-code&state=" + url.QueryEscape(state),
	}
	for _, pasted := range cases {
		t.Run(pasted, func(t *testing.T) {
			before := srv.calls.Load()
			_, err := f.Exchange(context.Background(), pasted)
			if err == nil || err.Error() != wantErr {
				t.Fatalf("Exchange(%q) error = %v, want %q", pasted, err, wantErr)
			}
			if srv.calls.Load() != before {
				t.Fatal("rejected callback shape made a token request")
			}
		})
	}
}

func TestMSAuthCodeFlowReportsErrorCallback(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	state, _ := msStateFromAuthURL(t, f)
	const stateErr = "auth: sign-in state does not match; use the current sign-in URL"
	cases := []struct {
		name    string
		pasted  string
		wantErr string
	}{
		{"access denied", "https://localhost/?error=access_denied&state=" + url.QueryEscape(state), "auth: Microsoft access was denied; start the sign-in again"},
		{"server error", "https://localhost/?error=server_error&state=" + url.QueryEscape(state), "auth: Microsoft sign-in failed; start the sign-in again"},
		{"state before error", "https://localhost/?error=access_denied&state=wrong", stateErr},
		{"error before code", "https://localhost/?error=access_denied&code=the-code&state=" + url.QueryEscape(state), "auth: Microsoft access was denied; start the sign-in again"},
		{"untrusted error text", "https://localhost/?error=%1B%5B31msecret&state=" + url.QueryEscape(state), "auth: Microsoft sign-in failed; start the sign-in again"},
		{"duplicate error", "https://localhost/?error=access_denied&error=server_error&state=" + url.QueryEscape(state), "auth: paste the redirect URL from this sign-in attempt"},
		{"duplicate error before state", "https://localhost/?error=access_denied&error=server_error&state=wrong", "auth: paste the redirect URL from this sign-in attempt"},
		{"duplicate code before error", "https://localhost/?error=access_denied&code=a&code=b&state=" + url.QueryEscape(state), "auth: no authorization code in redirect URL"},
		{"malformed escape", "https://localhost/?code=the-code&state=%zz", "auth: paste the redirect URL from this sign-in attempt"},
		{"semicolon query", "https://localhost/?code=the-code&state=" + url.QueryEscape(state) + ";x=y", "auth: paste the redirect URL from this sign-in attempt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := srv.calls.Load()
			_, err := f.Exchange(context.Background(), tc.pasted)
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("Exchange error = %v, want %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("error echoed raw provider text: %v", err)
			}
			if srv.calls.Load() != before {
				t.Fatal("error callback made a token request")
			}
		})
	}
}

func TestMSAuthCodeFlowRejectsMissingCode(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	state, _ := msStateFromAuthURL(t, f)
	const wantErr = "auth: no authorization code in redirect URL"
	for _, pasted := range []string{
		"https://localhost/?state=" + url.QueryEscape(state),
		"https://localhost/?code=&state=" + url.QueryEscape(state),
		"https://localhost/?code=a&code=b&state=" + url.QueryEscape(state),
	} {
		before := srv.calls.Load()
		_, err := f.Exchange(context.Background(), pasted)
		if err == nil || err.Error() != wantErr {
			t.Fatalf("Exchange(%q) error = %v, want %q", pasted, err, wantErr)
		}
		if srv.calls.Load() != before {
			t.Fatal("missing/duplicate code made a token request")
		}
	}
}

func TestMSAuthCodeFlow(t *testing.T) {
	srv := newMSCodeServer(t)
	flow := NewMSAuthCodeFlow("tb-client-id")
	for _, frag := range []string{"client_id=tb-client-id", "code_challenge=", "code_challenge_method=S256", "redirect_uri=https%3A%2F%2Flocalhost", "prompt=select_account"} {
		if !strings.Contains(flow.AuthURL, frag) {
			t.Errorf("AuthURL missing %q: %s", frag, flow.AuthURL)
		}
	}
	state, q := msStateFromAuthURL(t, flow)
	callback := "https://localhost/?code=the-code&state=" + url.QueryEscape(state)
	tok, err := flow.Exchange(context.Background(), callback)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if tok.RefreshToken != "refresh-ac" {
		t.Errorf("refresh token = %q, want refresh-ac", tok.RefreshToken)
	}
	gotCode, gotVerifier, gotRedirect := srv.captured()
	if gotCode != "the-code" {
		t.Errorf("server saw code %q, want the-code", gotCode)
	}
	if gotVerifier == "" {
		t.Error("server saw no code_verifier — PKCE not sent")
	}
	if gotRedirect != "https://localhost" {
		t.Errorf("server saw redirect_uri %q, want https://localhost", gotRedirect)
	}
	if got, want := q.Get("code_challenge"), oauth2.S256ChallengeFromVerifier(gotVerifier); got != want {
		t.Fatalf("code_challenge = %q, want S256(verifier) %q", got, want)
	}
	if srv.calls.Load() != 1 {
		t.Fatalf("token calls = %d, want 1", srv.calls.Load())
	}
	if _, err := flow.Exchange(context.Background(), "   "); err == nil {
		t.Error("Exchange with empty paste should error")
	}
}

func TestMSAuthCodeFlowValidRedirectVariants(t *testing.T) {
	variants := []string{
		"https://localhost?code=the-code&state=%s",
		"https://localhost/?code=the-code&state=%s",
		"  https://localhost/?code=the-code&state=%s  ",
		"https://localhost/?code=the-code&state=%s&session_state=abc",
		"https://LOCALHOST/?code=the-code&state=%s",
		"HTTPS://localhost/?code=the-code&state=%s",
	}
	for _, tmpl := range variants {
		t.Run(tmpl, func(t *testing.T) {
			srv := newMSCodeServer(t)
			f := NewMSAuthCodeFlow("tb-client-id")
			state, _ := msStateFromAuthURL(t, f)
			pasted := strings.Replace(tmpl, "%s", url.QueryEscape(state), 1)
			if _, err := f.Exchange(context.Background(), pasted); err != nil {
				t.Fatalf("Exchange(%q): %v", pasted, err)
			}
			if srv.calls.Load() != 1 {
				t.Fatalf("token calls = %d, want 1", srv.calls.Load())
			}
			gotCode, verifier, redirect := srv.captured()
			if gotCode != "the-code" || verifier == "" || redirect != "https://localhost" {
				t.Fatalf("variant captured code=%q verifier=%q redirect=%q", gotCode, verifier, redirect)
			}
		})
	}
}

func TestMSAuthCodeFlowBareCode(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	for _, code := range []string{"M.C511_BAY.2.abc-def", "  M.C511_BAY.2.abc-def  ", strings.Repeat("a", 4096)} {
		before := srv.calls.Load()
		if _, err := f.Exchange(context.Background(), code); err != nil {
			t.Fatalf("Exchange bare code %q: %v", code, err)
		}
		if srv.calls.Load() != before+1 {
			t.Fatalf("bare code %q did not exchange once", code)
		}
		gotCode, verifier, redirect := srv.captured()
		if gotCode != strings.TrimSpace(code) || verifier == "" || redirect != "https://localhost" {
			t.Fatalf("bare code exchange captured code=%q verifier=%q redirect=%q", gotCode, verifier, redirect)
		}
	}

	const wantErr = "auth: paste the authorization code or the full redirect URL"
	invalid := []string{
		"", "   ", "//evil.example/?code=x&state=bad", "localhost/?code=x&state=bad",
		"?code=x&state=bad", "#code=x", "https:localhost/?code=x", "code=x&state=y",
		"a b", "abc/def", "abc:def", "abc%2Fdef", strings.Repeat("a", 4097),
	}
	for _, pasted := range invalid {
		before := srv.calls.Load()
		_, err := f.Exchange(context.Background(), pasted)
		if err == nil || err.Error() != wantErr {
			t.Fatalf("Exchange(%q) error = %v, want %q", pasted, err, wantErr)
		}
		if srv.calls.Load() != before {
			t.Fatalf("invalid bare code %q made a token request", pasted)
		}
	}
}

func TestMSAuthCodeFlowZeroValueStateFailsClosed(t *testing.T) {
	srv := newMSCodeServer(t)
	zero := &MSAuthCodeFlow{}
	if _, err := zero.Exchange(context.Background(), "https://localhost/?code=c&state=s"); err == nil || err.Error() != "auth: sign-in state does not match; use the current sign-in URL" {
		t.Fatalf("zero-value flow Exchange error = %v", err)
	}
	if _, err := zero.Exchange(context.Background(), "https://localhost/?code=c&state=%zz"); err == nil || err.Error() != "auth: paste the redirect URL from this sign-in attempt" {
		t.Fatalf("zero-value malformed query error = %v", err)
	}
	if _, err := zero.Exchange(context.Background(), "M.C511_BAY.2.abc-def"); err == nil || err.Error() != "auth: sign-in state does not match; use the current sign-in URL" {
		t.Fatalf("zero-value bare code error = %v", err)
	}
	missingVerifier := &MSAuthCodeFlow{state: "state"}
	if _, err := missingVerifier.Exchange(context.Background(), "M.C511_BAY.2.abc-def"); err == nil || err.Error() != "auth: sign-in state does not match; use the current sign-in URL" {
		t.Fatalf("missing-verifier bare code error = %v", err)
	}
	if _, err := missingVerifier.Exchange(context.Background(), "https://localhost/?code=c&state=state"); err == nil || err.Error() != "auth: sign-in state does not match; use the current sign-in URL" {
		t.Fatalf("missing-verifier redirect error = %v", err)
	}
	if srv.calls.Load() != 0 {
		t.Fatal("invalid flow made a token request")
	}
}

func TestMSAuthCodeFlowStateIsPerFlow(t *testing.T) {
	srv := newMSCodeServer(t)
	f1 := NewMSAuthCodeFlow("tb-client-id")
	f2 := NewMSAuthCodeFlow("tb-client-id")
	s1, _ := msStateFromAuthURL(t, f1)
	const wantErr = "auth: sign-in state does not match; use the current sign-in URL"
	_, err := f2.Exchange(context.Background(), msCodeCallbackURL(s1, "the-code"))
	if err == nil || err.Error() != wantErr {
		t.Fatalf("flow2 accepted flow1 state: %v, want %q", err, wantErr)
	}
	if srv.calls.Load() != 0 {
		t.Fatal("cross-flow state rejection made a token request")
	}
}

func TestMSAuthCodeFlowErrorsDoNotLeakAndFlowCanRetry(t *testing.T) {
	srv := newMSCodeServer(t)
	f := NewMSAuthCodeFlow("tb-client-id")
	state, _ := msStateFromAuthURL(t, f)
	const badState = "WRONG_STATE_SECRET"
	const code = "SECRET_CODE"
	badCallback := "https://localhost/?code=" + code + "&state=" + badState
	_, err := f.Exchange(context.Background(), badCallback)
	if err == nil {
		t.Fatal("wrong state accepted")
	}
	if srv.calls.Load() != 0 {
		t.Fatal("rejected callback made a token request")
	}
	for _, secret := range []string{state, f.verifier, badState, code, "localhost", "code="} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaked %q: %v", secret, err)
		}
	}
	if _, err := f.Exchange(context.Background(), msCodeCallbackURL(state, code)); err != nil {
		t.Fatalf("same flow retry after rejection: %v", err)
	}
	if srv.calls.Load() != 1 {
		t.Fatalf("token calls = %d, want 1 after retry", srv.calls.Load())
	}
}

func FuzzMSAuthorizationCode(f *testing.F) {
	for _, seed := range []string{
		"M.C511_BAY.2.abc-def",
		"https://localhost/?code=c&state=state",
		"https://localhost?code=c&state=state&session_state=x",
		"https://evil.example/?code=c&state=state",
		"//evil.example/?code=c&state=state",
		"?code=c&state=state",
		"#code=c&state=state",
		"https://localhost:443/?code=c&state=state",
		"https://localhost/%2F?code=c&state=state",
		"https://localhost/?code=c&state=state&state=evil",
		"https://localhost/?code=c&state=%zz",
		"https://localhost/?error=a&error=b&state=state",
		"https://localhost:/?code=c&state=state",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, pasted string) {
		flow := &MSAuthCodeFlow{state: "state", verifier: "verifier", clientID: "client"}
		code, err := flow.authorizationCode(pasted)
		if err == nil && code == "" {
			t.Fatal("successful validation returned an empty code")
		}
	})
}
