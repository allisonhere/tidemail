package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	tea "github.com/charmbracelet/bubbletea"
)

// compiledRule pairs a stored rule record with its decoded definition.
type compiledRule struct {
	rec  db.RuleRecord
	rule filter.Rule
}

// compileRules decodes all enabled rules, in evaluation (priority) order.
func compileRules(records []db.RuleRecord) []compiledRule {
	out := make([]compiledRule, 0, len(records))
	for _, rec := range records {
		if !rec.Enabled {
			continue
		}
		var r filter.Rule
		if err := json.Unmarshal([]byte(rec.JSON), &r); err != nil {
			continue
		}
		out = append(out, compiledRule{rec: rec, rule: r})
	}
	return out
}

// matchRules returns the rules to apply to msg, in priority order, from those whose
// account scope includes accountID. The first match ends the list, except that a
// rule that adds a tag lets the ones after it run too, and they see its tag.
func matchRules(rules []compiledRule, accountID int64, msg db.Message) []compiledRule {
	var matched []compiledRule
	for _, cr := range rules {
		if cr.rec.AccountID != 0 && cr.rec.AccountID != accountID {
			continue
		}
		if !cr.rule.Matches(msg) {
			continue
		}
		matched = append(matched, cr)
		if cr.rule.Action.Type != filter.ActionTag {
			break
		}
		msg = filter.WithAddedTag(msg, cr.rule.Action)
	}
	return matched
}

// accountFolderNames returns the folder names for an account, used to validate
// AI-generated "move" targets.
func (m Model) accountFolderNames(accountID int64) []string {
	var names []string
	for _, mb := range m.mailboxes {
		if mb.AccountID == accountID {
			names = append(names, mb.Name)
		}
	}
	return names
}

// allAccountFolderNames returns the de-duplicated union of folder names across
// all accounts, used to validate "move" targets for an All-accounts rule.
func (m Model) allAccountFolderNames() []string {
	seen := map[string]struct{}{}
	var names []string
	for _, mb := range m.mailboxes {
		key := strings.ToLower(mb.Name)
		if _, ok := seen[key]; ok || mb.Name == "" {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, mb.Name)
	}
	return names
}

// generateFilterCmd asks the configured AI provider to turn an English
// description into a structured rule, validated against the account's folders.
func (m *Model) generateFilterCmd(english string, accountID int64) tea.Cmd {
	aicfg := m.cfg.AI
	folders := m.accountFolderNames(accountID)
	if accountID == 0 {
		// All-accounts rule: offer the union of every account's folders so the AI
		// can target one that exists somewhere.
		folders = m.allAccountFolderNames()
	}
	tags := filterTags(m.tagChoices(accountID))
	targets := filterTags(withNewTags(m.tagTargets(accountID), m.filterManager.tags.choices))
	return func() tea.Msg {
		provider, err := ai.New(aicfg)
		if err != nil {
			return FilterGeneratedMsg{English: english, Err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		raw, err := provider.Complete(ctx, filter.Prompt(english, folders, tags, targets))
		if err != nil {
			return FilterGeneratedMsg{English: english, Err: err}
		}
		rule, err := filter.Parse(raw, folders)
		if err == nil {
			err = filter.ResolveTags(&rule, tags)
		}
		if err == nil {
			err = filter.ResolveActionTag(&rule, targets)
		}
		if err != nil {
			return FilterGeneratedMsg{English: english, Err: err}
		}
		return FilterGeneratedMsg{English: english, Rule: rule}
	}
}

// mailboxTarget bundles a mailbox with its account config for a run command.
type mailboxTarget struct {
	mailbox db.Mailbox
	acfg    config.AccountConfig
}

type filterFolderTarget struct {
	account    db.Account
	acfg       config.AccountConfig
	configured bool
}

// prepareFilterFoldersCmd resolves or creates a move rule's target folder in
// every account covered by the scope selected during rule creation.
func (m *Model) prepareFilterFoldersCmd(intent filterSaveIntent) tea.Cmd {
	database := m.db
	sessions := m.sessions
	name := strings.TrimSpace(m.filterManager.draft.Action.Target)
	targets := make([]filterFolderTarget, 0, len(m.accounts))
	for _, account := range m.accounts {
		if m.filterManager.draftAcct != 0 && account.ID != m.filterManager.draftAcct {
			continue
		}
		acfg, cfgErr := m.accountConfigFor(account)
		configured := cfgErr == nil
		targets = append(targets, filterFolderTarget{account: account, acfg: acfg, configured: configured})
	}
	return func() tea.Msg {
		result := FilterFoldersPreparedMsg{Intent: intent}
		if name == "" {
			result.Err = fmt.Errorf("move action requires a target folder")
			return result
		}
		if len(targets) == 0 {
			result.Err = fmt.Errorf("no accounts are available for this rule")
			return result
		}
		for _, target := range targets {
			if mb, found, err := resolveFolder(database, target.account.ID, name); err != nil {
				result.Err = fmt.Errorf("prepare folder for %s: %w", target.account.Name, err)
				return result
			} else if found {
				result.Mailboxes = append(result.Mailboxes, mb)
				continue
			}
			if !target.configured {
				result.Err = fmt.Errorf("create folder for %s: account configuration not found", target.account.Name)
				return result
			}

			var mailbox db.Mailbox
			var err error
			if target.acfg.IMAPHost == "" {
				mailbox, err = resolveOrCreateFolder(context.Background(), database, nil, target.account.ID, name)
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				err = sessions.Do(ctx, target.acfg, func(client *imapClient.Client) error {
					mailbox, err = resolveOrCreateFolder(ctx, database, client, target.account.ID, name)
					return err
				})
				cancel()
			}
			if err != nil {
				result.Err = fmt.Errorf("create folder for %s: %w", target.account.Name, err)
				return result
			}
			result.Mailboxes = append(result.Mailboxes, mailbox)
		}
		return result
	}
}

// applyRulesCmd applies enabled rules to the messages in the given mailboxes.
// When dryRun is true it only counts matches without changing anything. A
// non-zero onlyRuleID narrows the run to that single rule, so a per-rule
// test/run reports what that rule does rather than what the whole set does.
func (m *Model) applyRulesCmd(mailboxIDs []int64, dryRun bool, onlyRuleID int64) tea.Cmd {
	database := m.db
	records, _ := database.ListRules()
	if onlyRuleID != 0 {
		kept := records[:0]
		for _, rec := range records {
			if rec.ID == onlyRuleID {
				kept = append(kept, rec)
			}
		}
		records = kept
	}
	rules := compileRules(records)
	needTags := rulesUseTags(rules)
	targets := make([]mailboxTarget, 0, len(mailboxIDs))
	// A mailbox whose account settings cannot be resolved is skipped rather than
	// failing the whole run: a rule set spanning every mailbox must still run for
	// the healthy accounts, and the run already reports partial progress with the
	// first error it hit. The destructive single-batch actions take the opposite
	// line, because a half-applied archive or move is worse than none.
	var unresolved error
	for _, id := range mailboxIDs {
		if mb := m.mailboxByID(id); mb != nil {
			acfg, err := m.accountCfgForMailbox(id)
			if err != nil {
				if unresolved == nil {
					unresolved = err
				}
				continue
			}
			targets = append(targets, mailboxTarget{mailbox: *mb, acfg: acfg})
		}
	}
	sessions := m.sessions
	return func() tea.Msg {
		if len(rules) == 0 {
			return FilterRunMsg{DryRun: dryRun, Err: fmt.Errorf("no enabled rules")}
		}
		var matched, applied int
		var firstErr error
		recordErr := func(err error) {
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
		recordErr(unresolved)
		for _, t := range targets {
			msgs, err := database.ListMessages(t.mailbox.ID)
			if err == nil && needTags {
				// Without tags a "not tagged" rule would match everything, so a
				// mailbox whose tags cannot be read is skipped.
				err = filter.LoadTags(database, t.mailbox.AccountID, msgs)
			}
			if err != nil {
				recordErr(err)
				continue
			}
			// Match first, then act: a connection is only needed (and the
			// account's pooled session only held) when something matched.
			type pendingAction struct {
				msg   db.Message
				rules []compiledRule
			}
			var pending []pendingAction
			for _, msg := range msgs {
				matching := matchRules(rules, t.mailbox.AccountID, msg)
				if len(matching) == 0 {
					continue
				}
				matched++
				if dryRun {
					continue
				}
				pending = append(pending, pendingAction{msg: msg, rules: matching})
			}
			if len(pending) == 0 {
				continue
			}
			apply := func(client *imapClient.Client) error {
				for _, p := range pending {
					ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
					acted, _, err := applyMatchedRules(ctx, database, client, t.mailbox, p.msg, p.rules)
					cancel()
					recordErr(err)
					if acted {
						applied++
					}
				}
				return nil
			}
			if t.acfg.IMAPHost == "" {
				// Local-only account: applyFilterAction treats a nil client as local.
				recordErr(apply(nil))
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			recordErr(sessions.Do(ctx, t.acfg, apply))
			cancel()
		}
		return FilterRunMsg{Matched: matched, Applied: applied, DryRun: dryRun, Err: firstErr}
	}
}

// applyRulesOnArrival runs enabled rules against just-fetched messages during a
// sync, using the already-connected client. newMsgs may lack DB ids (they come
// straight off the wire), so it re-reads the mailbox to recover ids by UID.
//
// Folders that hold filed mail are left alone: a message moved there looks new,
// and a delete rule would erase it from Trash for good.
//
// It returns the messages that should still count as new arrivals in this
// mailbox — i.e. those NOT acted on by a rule. A message that was moved,
// archived, sent to spam, deleted, or marked read is filtered out so the caller
// does not report it in NewCount or raise a "new mail" notification for it. One that
// was only tagged is still new mail.
func applyRulesOnArrival(ctx context.Context, database *db.DB, client *imapClient.Client, mailbox db.Mailbox, newMsgs []db.Message, deferPluginTags bool) ([]db.Message, error) {
	if len(newMsgs) == 0 || !db.ReceivesMail(mailbox) {
		return newMsgs, nil
	}
	records, err := database.ListRules()
	if err != nil || len(records) == 0 {
		return newMsgs, err
	}
	rules := compileRules(records)
	if deferPluginTags {
		rules = withoutPluginTagWaiters(rules)
	}
	if len(rules) == 0 {
		return newMsgs, nil
	}
	stored, err := database.ListMessages(mailbox.ID)
	if err != nil {
		return newMsgs, err
	}
	// Only the stored rows of this sync's arrivals are matched, so tags are
	// loaded for those rather than for the whole mailbox.
	arrived := make(map[uint32]bool, len(newMsgs))
	for _, nm := range newMsgs {
		arrived[nm.UID] = true
	}
	candidates := make([]db.Message, 0, len(newMsgs))
	for _, sm := range stored {
		if arrived[sm.UID] {
			candidates = append(candidates, sm)
		}
	}
	if rulesUseTags(rules) {
		if err := filter.LoadTags(database, mailbox.AccountID, candidates); err != nil {
			return newMsgs, err
		}
	}
	byUID := make(map[uint32]db.Message, len(candidates))
	for _, sm := range candidates {
		byUID[sm.UID] = sm
	}
	survivors := make([]db.Message, 0, len(newMsgs))
	var firstErr error
	for _, nm := range newMsgs {
		sm, ok := byUID[nm.UID]
		if !ok {
			survivors = append(survivors, nm)
			continue
		}
		matching := matchRules(rules, mailbox.AccountID, sm)
		if len(matching) == 0 {
			survivors = append(survivors, nm)
			continue
		}
		_, handled, err := applyMatchedRules(ctx, database, client, mailbox, sm, matching)
		if err != nil || !handled {
			// The action failed, was a no-op or only added a tag, so the message is
			// still in the mailbox — keep reporting it as new.
			if err != nil && firstErr == nil {
				firstErr = err
			}
			survivors = append(survivors, nm)
		}
	}
	return survivors, firstErr
}

// rulesUseTags reports whether any rule tests a tag, so tags are loaded only
// when needed.
func rulesUseTags(rules []compiledRule) bool {
	for _, cr := range rules {
		if cr.rule.UsesTags() {
			return true
		}
	}
	return false
}

// withoutPluginTagWaiters drops the rules that test for the absence of a plugin
// tag. On mail that has only just arrived, "not tagged" is true simply because
// no plugin has run yet; those rules wait for the annotations instead.
func withoutPluginTagWaiters(rules []compiledRule) []compiledRule {
	kept := make([]compiledRule, 0, len(rules))
	for _, cr := range rules {
		if !cr.rule.WaitsForPluginTags() {
			kept = append(kept, cr)
		}
	}
	return kept
}

// pluginEventsActive reports whether any plugin is running automatically on new
// mail, so new mail is about to gain plugin tags.
func (m Model) pluginEventsActive() bool {
	for _, st := range m.plugins.eventStatus {
		if st.Enabled && !st.Paused {
			return true
		}
	}
	return false
}

// applyTagRulesToMessageCmd re-evaluates the tag rules for one message whose
// plugin annotations were just stored, since rules ran at arrival before any
// plugin had tagged it. Only rules that test a tag run, and only when the
// message is in an inbox, as with a rule-triggered run.
func (m *Model) applyTagRulesToMessageCmd(messageID int64) tea.Cmd {
	database := m.db
	if database == nil || !m.cfg.Display.FiltersEnabled {
		return nil
	}
	records, err := database.ListRules()
	if err != nil {
		return nil
	}
	var rules []compiledRule
	for _, cr := range compileRules(records) {
		if cr.rule.UsesTags() {
			rules = append(rules, cr)
		}
	}
	if len(rules) == 0 {
		return nil
	}
	msg, err := database.GetMessage(messageID)
	if err != nil {
		return nil // moved or deleted since the plugin ran
	}
	mb := m.mailboxByID(msg.MailboxID)
	if mb == nil || !strings.EqualFold(mb.Name, "INBOX") {
		return nil
	}
	acfg, err := m.accountCfgForMailbox(mb.ID)
	if err != nil {
		return nil
	}
	mailbox, sessions := *mb, m.sessions
	return func() tea.Msg {
		one := []db.Message{msg}
		if err := filter.LoadTags(database, mailbox.AccountID, one); err != nil {
			return FilterRunMsg{Err: err}
		}
		matching := matchRules(rules, mailbox.AccountID, one[0])
		if len(matching) == 0 {
			return nil
		}
		var applied int
		apply := func(client *imapClient.Client) error {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			acted, _, err := applyMatchedRules(ctx, database, client, mailbox, one[0], matching)
			if acted {
				applied++
			}
			return err
		}
		var err error
		if acfg.IMAPHost == "" {
			err = apply(nil)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			err = sessions.Do(ctx, acfg, apply)
			cancel()
		}
		return FilterRunMsg{Matched: 1, Applied: applied, Err: err}
	}
}
