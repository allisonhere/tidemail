package ecosystem

import (
	"testing"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/config"
)

func readyCard(t *testing.T, options ...string) InvitationCard {
	t.Helper()
	c, eff := InvitationCard{}.Open("tide://mail/message/acct1~i@x", "2", "BEGIN:VCALENDAR\r\nEND:VCALENDAR", "org@example.com", "me@example.com", false, "", time.Time{})
	if c.Phase != PhaseLoading || eff != EffectPreview {
		t.Fatalf("open: %v %v", c.Phase, eff)
	}
	if len(options) == 0 {
		options = []string{Accept, Decline, Tentative}
	}
	c = c.Previewed(c.Gen, svc.InvitePreview{ID: "uid-1", State: "new", Title: "Standup", Options: options}, nil)
	if c.Phase != PhaseReady {
		t.Fatalf("previewed: %v", c.Phase)
	}
	return c
}

func TestInvitationHappyPathNeedsExplicitConfirmation(t *testing.T) {
	c := readyCard(t)
	c = c.Choose(Accept)
	if c.Phase != PhaseConfirming || c.Pending != Accept {
		t.Fatalf("choose: %+v", c)
	}
	// Choosing alone sends nothing; only a yes does.
	declined, eff := c.Confirm(false)
	if declined.Phase != PhaseReady || declined.Pending != "" || eff != EffectNone {
		t.Fatalf("no: %v %v", declined.Phase, eff)
	}
	c, eff = c.Confirm(true)
	if c.Phase != PhaseResponding || eff != EffectRespond {
		t.Fatalf("yes: %v %v", c.Phase, eff)
	}
	p := c.RespondParams()
	if !p.Confirm || p.Response != Accept || p.ID != "uid-1" || p.ICS == "" || p.Sender != "org@example.com" || p.Identity != "me@example.com" {
		t.Fatalf("respond params must carry id, ICS, sender and identity: %+v", p)
	}
	c, eff = c.Responded(c.Gen, svc.InviteRespondResult{Delivery: "draft", Reply: &svc.ReplyDraft{To: "org@example.com", Subject: "Accepted", Body: "ok", ICS: "x"}}, nil)
	if c.Phase != PhaseDone || eff != EffectDraft || c.Result == nil {
		t.Fatalf("responded: %v %v", c.Phase, eff)
	}
	// Further presses do nothing once done.
	if again := c.Choose(Decline); again.Phase != PhaseDone {
		t.Fatalf("choose after done: %v", again.Phase)
	}
	if again, eff := c.Confirm(true); again.Phase != PhaseDone || eff != EffectNone {
		t.Fatalf("confirm after done: %v %v", again.Phase, eff)
	}
}

func TestInvitationDuplicateAnswerMakesNoSecondDraft(t *testing.T) {
	c := readyCard(t).Choose(Accept)
	c, _ = c.Confirm(true)
	c, eff := c.Responded(c.Gen, svc.InviteRespondResult{Duplicate: true, Reply: &svc.ReplyDraft{To: "x@y.z"}}, nil)
	if c.Phase != PhaseDone || eff != EffectNone || !c.AlreadyAnswered() {
		t.Fatalf("duplicate: %v %v %v", c.Phase, eff, c.AlreadyAnswered())
	}
}

func TestInvitationIgnoresStaleReplies(t *testing.T) {
	c, _ := InvitationCard{}.Open("tide://mail/message/a~b", "1", "ics", "", "", true, "", time.Time{})
	stale := c.Gen
	c, _ = c.Open("tide://mail/message/a~c", "1", "ics", "", "", true, "", time.Time{}) // the user moved to another message
	c = c.Previewed(stale, svc.InvitePreview{ID: "old", Options: []string{Accept}}, nil)
	if c.Phase != PhaseLoading || c.Preview != nil {
		t.Fatalf("a late preview for another message was applied: %+v", c)
	}
	c = c.Previewed(c.Gen, svc.InvitePreview{ID: "new", Options: []string{Accept}}, nil)
	c = c.Choose(Accept)
	c, _ = c.Confirm(true)
	c, eff := c.Responded(c.Gen-1, svc.InviteRespondResult{Reply: &svc.ReplyDraft{}}, nil)
	if c.Phase != PhaseResponding || eff != EffectNone {
		t.Fatalf("stale respond applied: %v %v", c.Phase, eff)
	}
}

func TestInvitationOnlyOffersWhatTideCalOffers(t *testing.T) {
	cancelled := InvitationCard{Phase: PhaseReady, Preview: &svc.InvitePreview{State: "cancellation"}}
	if ok, why := cancelled.CanAnswer(Accept); ok || why != "this invitation was cancelled" {
		t.Fatalf("%v %q", ok, why)
	}
	if got := cancelled.Choose(Accept); got.Phase != PhaseReady {
		t.Fatal("a cancellation cannot be accepted")
	}
	c := readyCard(t, Accept) // only accept offered
	if got := c.Choose(Decline); got.Phase != PhaseReady {
		t.Fatal("decline was not offered")
	}
	if got := c.Choose("maybe-later"); got.Phase != PhaseReady {
		t.Fatal("an unknown answer must be ignored")
	}
	loading := InvitationCard{Phase: PhaseLoading}
	if got := loading.Choose(Accept); got.Phase != PhaseLoading {
		t.Fatal("cannot answer before the preview arrives")
	}
}

func TestInvitationFailureAndRetry(t *testing.T) {
	c, _ := InvitationCard{}.Open("tide://mail/message/a~b", "1", "ics", "", "", true, "", time.Time{})
	c = c.Previewed(c.Gen, svc.InvitePreview{}, tidewire.Errorf(tidewire.CodeUnavailable, "TideCal is not available (disconnected)"))
	if c.Phase != PhaseFailed || c.Err != "TideCal is not available right now" {
		t.Fatalf("%v %q", c.Phase, c.Err)
	}
	c, eff := c.Retry()
	if c.Phase != PhaseLoading || eff != EffectPreview || c.Err != "" {
		t.Fatalf("retry before preview: %v %v", c.Phase, eff)
	}
	c = c.Previewed(c.Gen, svc.InvitePreview{ID: "u", Options: []string{Accept}}, nil).Choose(Accept)
	c, _ = c.Confirm(true)
	c, _ = c.Responded(c.Gen, svc.InviteRespondResult{}, tidewire.Errorf(tidewire.CodeForbidden, "no"))
	if c.Phase != PhaseFailed || c.Err != "TideCal has not allowed this; check the grants for TideMail" {
		t.Fatalf("%v %q", c.Phase, c.Err)
	}
	c, eff = c.Retry()
	if c.Phase != PhaseReady || eff != EffectNone || c.Pending != "" {
		t.Fatalf("retry after respond failure returns to Ready: %v %v", c.Phase, eff)
	}
	// Hostile error text from TideCal is cleaned.
	h, _ := InvitationCard{}.Open("tide://mail/message/a~b", "1", "ics", "", "", true, "", time.Time{})
	h = h.Previewed(h.Gen, svc.InvitePreview{}, tidewire.Errorf(tidewire.CodeInvalid, "bad \x1b]52;c;ZXZpbA==\x07 calendar"))
	if h.Err != "bad ]52;c;ZXZpbA== calendar" {
		t.Fatalf("%q", h.Err)
	}
}

func TestSenderIsOnlyClaimedWhenAuthenticated(t *testing.T) {
	pass := "Authentication-Results\nmx.example.com; dkim=pass header.d=example.com; spf=pass; dmarc=pass\n"
	fail := "Authentication-Results\nmx.example.com; dkim=pass; dmarc=fail\n"
	spf := "Received-SPF\npass (example.com: domain of org@example.com designates 1.2.3.4)\n"
	none := "Received\nfrom somewhere\n"
	for _, tc := range []struct {
		name, from, headers, want string
		unverified                bool
	}{
		{"dmarc pass", "Org <Org@Example.com>", pass, "org@example.com", false},
		{"spf pass only", "org@example.com", spf, "org@example.com", false},
		{"dmarc fail overrides a dkim pass", "org@example.com", fail, "", true},
		{"no results", "org@example.com", none, "", true},
		{"no headers", "org@example.com", "", "", true},
		{"no address", "Undisclosed recipients", pass, "", true},
	} {
		got, unverified := SenderFor(tc.from, tc.headers)
		if got != tc.want || unverified != tc.unverified {
			t.Errorf("%s: %q %v", tc.name, got, unverified)
		}
	}
}

func TestIdentityIsTheOwnAddressTheMessageWasSentTo(t *testing.T) {
	acfg := config.AccountConfig{ID: "a", User: "me@example.com", From: "me@example.com", Aliases: "work@example.com"}
	if got := IdentityFor(acfg, "Team <list@example.com>, Me Work <WORK@example.com>", ""); got != "work@example.com" {
		t.Fatalf("alias: %q", got)
	}
	if got := IdentityFor(acfg, "list@example.com", "me@example.com"); got != "me@example.com" {
		t.Fatalf("cc: %q", got)
	}
	if got := IdentityFor(acfg, "bcc-recipient-hidden@elsewhere.example", ""); got != "me@example.com" {
		t.Fatalf("fallback: %q", got)
	}
}

func TestCleanMakesHostileTextSafe(t *testing.T) {
	for _, tc := range []struct {
		in   string
		max  int
		want string
	}{
		{"plain", 0, "plain"},
		{"a\x1b[31mred\x1b[0m", 0, "a[31mred[0m"},
		{"bidi \u202Eevil\u202C text\u200b", 0, "bidi evil text"},
		{"line\r\nbreak\tand   spaces", 0, "line break and spaces"},
		{"\x00\x01\x07bell", 0, "bell"},
		{"bad \xff\xfe utf8", 0, "bad ? utf8"},
		{"0123456789", 5, "0123…"},
		{"héllo wörld", 8, "héllo w…"},
		{"", 5, ""},
		{"\u2028\u2029sep", 0, "sep"},
	} {
		if got := Clean(tc.in, tc.max); got != tc.want {
			t.Errorf("Clean(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
	if got := CleanBlock("a\r\nb\t\x1b[2Jc\u202Ed\n\n", 0); got != "a\nb\t[2Jcd" {
		t.Errorf("CleanBlock = %q", got)
	}
	long := make([]byte, 5<<20)
	for i := range long {
		long[i] = 'x'
	}
	if got := Clean(string(long), 10); len([]rune(got)) != 10 {
		t.Errorf("a huge input must still be cut: %d", len([]rune(got)))
	}
}
