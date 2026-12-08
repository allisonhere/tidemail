package ecosystem

import (
	"context"
	"fmt"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"
)

// Command IDs TideMail registers with a shared palette.
const (
	CmdInvitations = "tidemail.invitations"
	CmdSearch      = "tidemail.search"
	CmdOpen        = "tidemail.open"
)

func commandList() []svc.Command {
	return []svc.Command{
		{ID: CmdInvitations, App: App, Title: "Mail: review invitations", Summary: "Show messages that carry calendar invitations.", Keywords: []string{"calendar", "invite", "meeting"}, Effect: "read"},
		{ID: CmdSearch, App: App, Title: "Mail: search", Summary: "Search cached mail.", Keywords: []string{"find", "message"}, Effect: "read",
			Args: []svc.Arg{{Name: "query", Label: "Search for", Required: true}}},
		{ID: CmdOpen, App: App, Title: "Mail: open message", Summary: "Show a message in the running TideMail.", Keywords: []string{"message", "draft"}, Effect: "local",
			Args: []svc.Arg{{Name: "ref", Label: "Message reference", Required: true}}},
	}
}

func (s *Service) commandsList(context.Context, *tidewire.Call) (any, error) {
	return svc.CommandsResult{Commands: commandList()}, nil
}

func (s *Service) commandsInvoke(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.InvokeParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	var cmd *svc.Command
	for _, x := range commandList() {
		if x.ID == p.ID {
			x := x
			cmd = &x
		}
	}
	if cmd == nil {
		return nil, tidewire.Errorf(tidewire.CodeNotFound, "unknown command")
	}
	if cmd.NeedsConfirmation() && !p.Confirmed {
		return nil, tidewire.Errorf(tidewire.CodeForbidden, "this command needs the user's confirmation")
	}
	for _, a := range cmd.Args {
		if a.Required && p.Args[a.Name] == "" {
			return nil, invalid("the %q argument is required", a.Name)
		}
	}
	switch p.ID {
	case CmdInvitations:
		r, err := s.listInvitations(ctx, c, svc.MailInvitationsParams{Page: svc.Page{Limit: maxPage}})
		if err != nil {
			return nil, err
		}
		out := svc.InvokeResult{Message: fmt.Sprintf("%d invitation(s) waiting", len(r.Items))}
		if len(r.Items) > 0 {
			out.Open = r.Items[0].Ref
		}
		return out, nil
	case CmdSearch:
		sp := specOf(svc.ParseQuery(p.Args["query"]), "", "", 0, 0, false)
		msgs, _, err := s.find(ctx, sp, maxPage, 0)
		if err != nil {
			return nil, err
		}
		out := svc.InvokeResult{Message: fmt.Sprintf("%d message(s) found", len(msgs))}
		for _, m := range msgs {
			if it, ok := s.item(m, false); ok {
				out.Open = it.Ref
				break
			}
		}
		return out, nil
	default: // CmdOpen
		r, err := tidewire.ParseRef(p.Args["ref"])
		if err != nil {
			return nil, err
		}
		if r.App != "mail" {
			return nil, invalid("expected a mail reference")
		}
		if !s.open(r) {
			return nil, tidewire.Errorf(tidewire.CodeUnavailable, "no TideMail window is running to show it")
		}
		return svc.InvokeResult{Message: "opened"}, nil
	}
}
