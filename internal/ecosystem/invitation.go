package ecosystem

import (
	"strings"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/conversation"
	"github.com/allisonhere/tidemail/internal/plugin"
	"github.com/allisonhere/tidemail/internal/smtp"
)

// Responses a user can give to an invitation, as TideCal names them.
const (
	Accept    = "accept"
	Decline   = "decline"
	Tentative = "tentative"
)

// Phase is where an invitation card is in its life.
type Phase int

// Phases. The card moves Idle → Loading → Ready → Confirming → Responding →
// Done, and any step may end in Failed. Nothing leaves TideMail in any phase:
// Done means a reply draft was prepared for the user to review and send.
const (
	PhaseIdle Phase = iota
	PhaseLoading
	PhaseReady
	PhaseConfirming // the user chose an answer; waiting for an explicit yes
	PhaseResponding
	PhaseDone
	PhaseFailed
)

// Effect is the work the interface must start after a transition.
type Effect int

// Effects.
const (
	EffectNone Effect = iota
	EffectPreview
	EffectRespond
	EffectDraft
)

// InvitationCard is the state machine behind the reader's invitation card. It
// holds no I/O: each method returns the new state and the effect to run, and
// the interface feeds the outcome back. That keeps duplicate presses, stale
// replies and failures in one tested place.
type InvitationCard struct {
	Phase   Phase
	Message string // tide://mail/message/... of the message holding the part
	Part    string // calendar part of that message
	ICS     string
	Sender  string // authenticated From address, or "" when it could not be verified
	// Identity is the address the invitation was sent to.
	Identity string
	// Unverified is set when Sender is empty because the message's own
	// authentication results did not vouch for the From address.
	Unverified bool

	Preview *svc.InvitePreview
	Pending string // the answer waiting for confirmation
	Result  *svc.InviteRespondResult
	Err     string

	// Previous is the answer already recorded for this part, if any.
	Previous   string
	PreviousAt time.Time

	// Gen increases on every request so a late reply for an earlier one is
	// ignored.
	Gen uint64
}

// Open starts a card for a calendar part. previous and at come from Answered.
func (c InvitationCard) Open(msgRef, part, ics, sender, identity string, unverified bool, previous string, at time.Time) (InvitationCard, Effect) {
	return InvitationCard{Phase: PhaseLoading, Message: msgRef, Part: part, ICS: ics, Sender: sender, Identity: identity,
		Unverified: unverified, Previous: previous, PreviousAt: at, Gen: c.Gen + 1}, EffectPreview
}

// PreviewParams are the arguments of calendar.invitation.preview.
func (c InvitationCard) PreviewParams() svc.InvitePreviewParams {
	return svc.InvitePreviewParams{ICS: c.ICS, Sender: c.Sender}
}

// Previewed records TideCal's answer to a preview. gen must match the request.
func (c InvitationCard) Previewed(gen uint64, p svc.InvitePreview, err error) InvitationCard {
	if gen != c.Gen || c.Phase != PhaseLoading {
		return c
	}
	if err != nil {
		c.Phase, c.Err = PhaseFailed, Failure(err)
		return c
	}
	c.Phase, c.Preview, c.Err = PhaseReady, &p, ""
	return c
}

// CanAnswer reports whether the preview offers response, and why not when it
// does not (a cancellation, an invalid or stale invitation).
func (c InvitationCard) CanAnswer(response string) (bool, string) {
	if c.Preview == nil || c.Phase != PhaseReady {
		return false, "the invitation is not ready"
	}
	for _, o := range c.Preview.Options {
		if o == response {
			return true, ""
		}
	}
	switch c.Preview.State {
	case "cancellation":
		return false, "this invitation was cancelled"
	case "reply":
		return false, "this is a reply, not an invitation"
	case "invalid":
		return false, "this invitation could not be read"
	case "stale":
		return false, "a newer version of this invitation exists"
	}
	return false, "TideCal does not offer this answer for the invitation"
}

// Choose records which answer the user picked and asks for confirmation. It
// does nothing unless the card is ready and the answer is offered.
func (c InvitationCard) Choose(response string) InvitationCard {
	if ok, _ := c.CanAnswer(response); !ok {
		return c
	}
	c.Phase, c.Pending = PhaseConfirming, response
	return c
}

// Confirm answers the on-screen question "send this answer?". Only a yes
// starts the request; anything else returns to Ready.
func (c InvitationCard) Confirm(yes bool) (InvitationCard, Effect) {
	if c.Phase != PhaseConfirming {
		return c, EffectNone
	}
	if !yes {
		c.Phase, c.Pending = PhaseReady, ""
		return c, EffectNone
	}
	c.Phase, c.Gen = PhaseResponding, c.Gen+1
	return c, EffectRespond
}

// RespondParams are the arguments of calendar.invitation.respond. They carry
// the calendar text, the sender and the identity as well as the ID, so the
// answer does not depend on TideCal still holding the preview.
func (c InvitationCard) RespondParams() svc.InviteRespondParams {
	id := ""
	if c.Preview != nil {
		id = c.Preview.ID
	}
	return svc.InviteRespondParams{ID: id, Response: c.Pending, Confirm: true, ICS: c.ICS, Sender: c.Sender, Identity: c.Identity}
}

// Responded records the answer to a respond request. When TideCal says the
// same answer was already recorded (Duplicate) no new draft is made.
func (c InvitationCard) Responded(gen uint64, res svc.InviteRespondResult, err error) (InvitationCard, Effect) {
	if gen != c.Gen || c.Phase != PhaseResponding {
		return c, EffectNone
	}
	if err != nil {
		c.Phase, c.Err = PhaseFailed, Failure(err)
		return c, EffectNone
	}
	c.Result = &res
	c.Phase = PhaseDone
	if res.Duplicate || res.Reply == nil {
		return c, EffectNone
	}
	return c, EffectDraft
}

// Retry returns a failed card to the point it can continue from.
func (c InvitationCard) Retry() (InvitationCard, Effect) {
	if c.Phase != PhaseFailed {
		return c, EffectNone
	}
	c.Err = ""
	if c.Preview == nil {
		c.Phase, c.Gen = PhaseLoading, c.Gen+1
		return c, EffectPreview
	}
	c.Phase, c.Pending = PhaseReady, ""
	return c, EffectNone
}

// AlreadyAnswered reports whether the invitation was answered before, from
// TideCal's duplicate flag or TideMail's own record.
func (c InvitationCard) AlreadyAnswered() bool {
	return (c.Result != nil && c.Result.Duplicate) || c.Previous != "" ||
		(c.Preview != nil && (c.Preview.State == "duplicate" || (c.Preview.Response != "" && c.Preview.Response != "needs-action")))
}

// Failure turns an error from TideCal into one short, quiet, cleaned sentence.
func Failure(err error) string {
	if e := tidewire.AsError(err); e != nil {
		switch e.Code {
		case tidewire.CodeUnavailable, tidewire.CodeTimeout:
			return "TideCal is not available right now"
		case tidewire.CodeForbidden:
			return "TideCal has not allowed this; check the grants for TideMail"
		}
		return Clean(e.Message, 200)
	}
	return "the request failed"
}

// SenderFor decides what to tell TideCal about who sent a message. It returns
// the From address only when the message's own authentication results vouch
// for it (DMARC pass, or a DKIM or SPF pass with no DMARC failure). Otherwise
// it returns "" and unverified=true: TideMail does not claim to have
// established a sender it could not check. headers is the cached
// authentication header text of the message.
func SenderFor(from, headers string) (sender string, unverified bool) {
	addr := conversation.BareAddress(from)
	if addr == "" {
		return "", true
	}
	a := plugin.AuthFromHeaders(headers)
	if a == nil || a.DMARC == "fail" {
		return "", true
	}
	if a.DMARC == "pass" || a.DKIM == "pass" || a.SPF == "pass" {
		return addr, false
	}
	return "", true
}

// IdentityFor returns the address of the account's own that the message was
// sent to: the first recipient that is one of the account's addresses, else the
// account's main sending address.
func IdentityFor(acfg config.AccountConfig, to, cc string) string {
	own := conversation.MyAddresses(append(acfg.SendingAddresses(), smtp.AccountSender(acfg), acfg.User)...)
	for _, p := range conversation.ParseParticipants(to, cc) {
		if own[p.Addr] {
			return p.Addr
		}
	}
	return conversation.BareAddress(smtp.AccountSender(acfg))
}

// ReplyDraftText returns the subject, body and ICS file name for a draft made
// from TideCal's reply. Fields are cleaned: the reply text came from another
// application.
func ReplyDraftText(r svc.ReplyDraft) (to, subject, body string) {
	return strings.TrimSpace(Clean(r.To, 320)), Clean(r.Subject, 998), CleanBlock(r.Body, maxDraftBody)
}
