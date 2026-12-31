package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/mail"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"golang.org/x/oauth2"

	"github.com/allisonhere/tidemail/internal/auth"
	"github.com/allisonhere/tidemail/internal/autodiscover"
	"github.com/allisonhere/tidemail/internal/clipboard"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailapp"
	"github.com/allisonhere/tidemail/internal/passprompt"
)

// ── managerChrome ─────────────────────────────────────────────────────────────

type managerChrome struct {
	baseBg             lipgloss.Color
	surfaceBg          lipgloss.Color
	fieldBg            lipgloss.Color
	statusBg           lipgloss.Color // the status line's band: a darker gray than the form
	accent             lipgloss.Color
	accentFg           lipgloss.Color
	highlight          lipgloss.Color
	highlightFg        lipgloss.Color
	border             lipgloss.Color
	text               lipgloss.Color
	muted              lipgloss.Color
	errorFg            lipgloss.Color
	successFg          lipgloss.Color
	cursor             lipgloss.Color // text cursor
	pendingFg          lipgloss.Color
	header             lipgloss.Style
	sectionLabel       lipgloss.Style
	sectionLabelActive lipgloss.Style
	body               lipgloss.Style
	panel              lipgloss.Style
	panelSelected      lipgloss.Style
	key                lipgloss.Style
	keyLabel           lipgloss.Style
	statusBar          lipgloss.Style
	plainUI            bool
	// theme is the theme the chrome was built from; the status pill reads its
	// alert pills from it.
	theme Theme
}

func newManagerChrome(width int, t Theme, plainUI bool) managerChrome {
	baseBg := modalSurface(t)
	surfaceDelta := 0.04
	fieldDelta := 0.08
	if !isDark(baseBg) {
		surfaceDelta = -surfaceDelta
		fieldDelta = -fieldDelta
	}
	surfaceBg := adjustLightness(baseBg, surfaceDelta)
	fieldBg := adjustLightness(baseBg, fieldDelta)
	// Darker than the form on dark and light themes alike, and grayed so it
	// reads as a neutral band under the form rather than a tinted panel.
	statusBg := desaturate(adjustLightness(baseBg, -0.05), 0.35)
	accent := t.BorderFocus
	if accent == "" {
		accent = t.OverlayBorder
	}
	if accent == "" {
		accent = t.Border
	}
	accentFg := accentReadableOn(t.Fg, accent, 4.5)
	text := readableText(t.Fg, baseBg, 4.5)
	muted := mutedText(text, baseBg)
	var highlight lipgloss.Color
	if isDark(baseBg) {
		highlight = adjustLightness(accent, -0.16)
	} else {
		highlight = adjustLightness(accent, 0.12)
	}
	highlightFg := accentReadableOn(t.Fg, highlight, 4.5)
	if isMonochromeTheme(t) {
		// A monochrome theme selects with its inverse bar, as the message list does.
		if bg, fg, ok := monoSelection(t); ok {
			highlight, highlightFg = bg, fg
		}
	}
	border := t.OverlayBorder
	if border == "" {
		border = t.Border
	}
	if border == "" {
		border = accent
	}
	errorFg := t.Error
	if errorFg == "" {
		errorFg = accent
	}
	// A theme names its success color (a bare Theme literal falls back to its
	// unread/accent color). greener nudges a cyan one, like Rosé Pine's foam,
	// toward green so success still reads as success, and leaves other hues
	// alone. The status band below the form is darker than the form, so the
	// text must clear both.
	successFg := t.Success
	if successFg == "" {
		successFg = t.Unread
	}
	if successFg == "" {
		successFg = accent
	}
	if !isAlertGreen(successFg) {
		successFg = greener(successFg)
	}
	successFg = accentReadableOn(successFg, baseBg, 4.5)
	successFg = accentReadableOn(successFg, statusBg, 4.5)
	cursor := t.Cursor
	if cursor == "" {
		cursor = accent
	}
	cursor = accentReadableOn(cursor, baseBg, 3)
	pendingFg := t.BorderFocus
	if pendingFg == "" {
		pendingFg = accent
	}

	return managerChrome{
		baseBg:      baseBg,
		surfaceBg:   surfaceBg,
		statusBg:    statusBg,
		fieldBg:     fieldBg,
		plainUI:     plainUI,
		theme:       t,
		accent:      accent,
		accentFg:    accentFg,
		highlight:   highlight,
		highlightFg: highlightFg,
		border:      border,
		text:        text,
		muted:       muted,
		errorFg:     errorFg,
		successFg:   successFg,
		cursor:      cursor,
		pendingFg:   pendingFg,
		header: lipgloss.NewStyle().
			Width(width).
			Background(accent).
			Foreground(accentFg).
			Bold(true).
			Padding(0, 1),
		sectionLabel: lipgloss.NewStyle().
			Background(baseBg).
			Foreground(muted).
			Padding(0, 1).
			Bold(true),
		sectionLabelActive: lipgloss.NewStyle().
			Background(highlight).
			Foreground(highlightFg).
			Padding(0, 1).
			Bold(true),
		body: lipgloss.NewStyle().
			Background(baseBg).
			Foreground(text),
		panel: lipgloss.NewStyle().
			Width(max(1, width-4)).
			Background(surfaceBg).
			Foreground(text).
			Border(lipPaneBorder(plainUI)).
			BorderForeground(border).
			BorderBackground(surfaceBg).
			Padding(0, 1),
		panelSelected: lipgloss.NewStyle().
			Background(highlight).
			Foreground(highlightFg).
			Bold(true).
			Padding(0, 1),
		key: lipgloss.NewStyle().
			Background(accent).
			Foreground(accentFg).
			Bold(true).
			Padding(0, 1),
		keyLabel: lipgloss.NewStyle().
			Background(baseBg).
			Foreground(muted),
		statusBar: lipgloss.NewStyle().
			Width(width).
			Background(surfaceBg).
			Foreground(readableText(accent, surfaceBg, 3)).
			Border(lipPaneBorder(plainUI), true, false, false, false).
			BorderForeground(border).
			Padding(0, 1),
	}
}

func renderManagerActions(width int, chrome managerChrome, pairs ...string) string {
	bar := lipgloss.NewStyle().
		Width(width).
		Background(chrome.baseBg).
		Border(lipPaneBorder(chrome.plainUI), true, false, false, false).
		BorderForeground(chrome.border).
		Padding(0, 0)
	parts := make([]string, 0, len(pairs)/2)
	spacer := lipgloss.NewStyle().Background(chrome.baseBg).Render(" ")
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, lipgloss.JoinHorizontal(
			lipgloss.Left,
			chrome.key.Render(strings.ToUpper(pairs[i])),
			spacer,
			chrome.keyLabel.Render(strings.ToUpper(pairs[i+1])),
		))
	}
	if len(parts) == 0 {
		return bar.Render(clampView("", width, 1, chrome.baseBg))
	}
	bg := lipgloss.NewStyle().Background(chrome.baseBg)
	sep := bg.Render("  ")
	left := strings.Join(parts[:max(0, len(parts)-1)], sep)
	right := parts[len(parts)-1]
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	row := clampView(left+bg.Render(strings.Repeat(" ", gap))+right, width, 1, chrome.baseBg)
	if w := lipgloss.Width(row); w < width {
		row += lipgloss.NewStyle().Background(chrome.baseBg).Render(strings.Repeat(" ", width-w))
	}
	return bar.Render(row)
}

// ── AccountManager ────────────────────────────────────────────────────────────

type amMode int

const (
	amList amMode = iota
	amAdd
	amEdit
	amConfirmDelete
	amPickSigHTML // browsing for the HTML signature file
	amIdentities  // the account's sending identities, opened from the form
	amIdentityEdit
	amIdentityConfirmDelete
)

type amField int

const (
	// The login comes first: it is what server discovery reads, so the rows
	// below can fill in from it.
	amFieldUser amField = iota
	amFieldProvider
	amFieldName
	amFieldColor
	amFieldIMAPHost
	amFieldIMAPPort
	amFieldIMAPTLS
	amFieldSMTPHost
	amFieldSMTPPort
	amFieldSMTPTLS
	amFieldAuthMethod
	amFieldPass
	amFieldPassCmd
	amFieldOAuthSignIn
	amFieldOAuthCode
	amFieldFrom
	amFieldAliases
	amFieldIdentities
	amFieldFormat
	amFieldSignature
	amFieldSignatureHTML
	amFieldSyncInterval
	amFieldSMTPUser
	amFieldSMTPPass
	amFieldSMTPPassCmd
	amFieldCount
)

// mailFormats are the choices for AccountConfig.MailFormat.
var mailFormats = []struct{ Name, Value, Hint string }{
	{"HTML", "", "Formatted mail, with a plain text copy inside"},
	{"Plain text", config.MailFormatPlain, "No HTML part; long lines wrap at 72 columns"},
	{"Match", config.MailFormatMatch, "Plain text, but HTML when answering HTML mail"},
}

func mailFormatIndex(value string) int {
	return max(0, slices.IndexFunc(mailFormats, func(f struct{ Name, Value, Hint string }) bool { return f.Value == value }))
}

var accountColorList = []struct {
	Name string
	Hex  string
}{
	{"None", ""},
	{"Blue", "#89b4fa"},
	{"Green", "#a6e3a1"},
	{"Red", "#f38ba8"},
	{"Purple", "#cba6f7"},
	{"Orange", "#fab387"},
	{"Teal", "#94e2d5"},
	{"Pink", "#f5c2e7"},
	{"Yellow", "#f9e2af"},
	{"Cyan", "#89dceb"},
	{"Lavender", "#b4befe"},
	{"Coral", "#eba0ac"},
	{"Mint", "#a6e3a1"},
	{"Rosewater", "#f5e0dc"},
	{"Flamingo", "#f2cdcd"},
	{"Peach", "#fab387"},
	{"Maroon", "#eba0ac"},
	{"Mauve", "#cba6f7"},
	{"Sapphire", "#74c7ec"},
	{"Sky", "#89dceb"},
	{"Crimson", "#ff3366"},
	{"Electric Blue", "#3b82ff"},
	{"Vivid Violet", "#8b5cf6"},
	{"Emerald", "#00d084"},
	{"Hot Pink", "#ff4fd8"},
	{"Aqua", "#00e5ff"},
	{"Amber", "#ffb000"},
	{"Lime", "#7CFC00"},
}

type AccountManager struct {
	db *db.DB
	// backgroundPolicy wraps long-running commands (device-code polling) for
	// the test settle helper; nil in production.
	backgroundPolicy func(tea.Cmd) tea.Cmd

	accounts  []db.Account
	mailboxes []db.Mailbox
	configs   []config.AccountConfig
	cursor    int

	mode amMode

	nameInput     textinput.Model
	imapHostInput textinput.Model
	imapPortInput textinput.Model
	imapTLS       bool
	smtpHostInput textinput.Model
	smtpPortInput textinput.Model
	smtpTLS       bool
	userInput     textinput.Model
	smtpUserInput textinput.Model
	smtpPassInput textinput.Model
	passInput     textinput.Model
	// Commands that print the password (password_command and
	// smtp_password_command), e.g. "pass show mail/work".
	passCmdInput     textinput.Model
	smtpPassCmdInput textinput.Model
	fromInput        textinput.Model
	aliasesInput     textinput.Model
	syncInput        textinput.Model
	sigArea          textarea.Model
	sigHTMLInput     textinput.Model
	sigPicker        pathPicker
	pickReturn       amMode

	embedSignatureImages bool // preserve the config-only option on save

	// identities is the account's sending identities while the form is open.
	// Edits stay here until the account is saved, and buildCfg writes them
	// back, so saving never drops them. See account_identities.go.
	identities []config.IdentityConfig
	// identityReturn is the form mode (add or edit) the identity list was
	// opened from; identityCursor is the selected row in that list.
	identityReturn amMode
	identityCursor int
	// The identity editor: identityEditIndex is the entry being edited, or -1
	// for a new one.
	identityEditIndex  int
	identityField      idField
	idFromInput        textinput.Model
	idSigArea          textarea.Model
	idSigHTMLInput     textinput.Model
	identityInvalid    idField
	hasIdentityInvalid bool

	provider      string
	focusedField  amField
	editAccountID int64
	// editConfigID is the stable ID of the config block the form is editing. It
	// must survive a rename — it is what tells the save path which [[account]]
	// block to update rather than which one happens to share the new name.
	editConfigID string
	colorIdx     int
	formatIdx    int // into mailFormats

	// OAuth sign-in state for the Gmail and Outlook providers. useOAuth is the
	// Auth-method selector (App password ⇄ OAuth). Gmail uses browser sign-in;
	// Microsoft retains its device-code and paste-back flows.
	oauthCfg          config.OAuthConfig
	oauthBrowser      string
	oauthBrowserFlow  *auth.GoogleBrowserFlow
	useOAuth          bool
	oauthSignedIn     bool
	oauthRefreshToken string
	// Snapshot of the account as loaded, so a provider cycle that returns to the
	// original provider restores the account's auth state instead of re-applying
	// a default (a stray arrow key on the Provider row must be harmless).
	origProvider     string
	origAuthMethod   string
	origRefreshToken string
	// unencryptedIMAPHost is the server the account may log in to without TLS,
	// or "" (see config.AccountConfig.IMAPAllowUnencrypted).
	unencryptedIMAPHost string
	oauthActive         bool
	oauthAwaitingCode   bool // paste-back flow: waiting for the pasted code/URL
	oauthFlow           authCodeExchanger
	oauthFlowURL        string
	oauthURLCopied      bool // the sign-in URL made it to the clipboard
	oauthCodeInput      textinput.Model
	oauthCtx            context.Context
	oauthCancel         context.CancelFunc

	// defaultConfigID is the stable config ID of the default sender, or "" when
	// the user has not picked one. Only an explicit choice is starred, so the
	// list never claims a default nobody set.
	defaultConfigID string

	busy      bool
	busyMsg   string
	statusMsg string

	// discoveredFor is the address the last server lookup ran for, so leaving
	// the Email row again with the same address doesn't repeat it.
	discoveredFor string
	// Keep the applied result so editing the address clears only inferred rows.
	discoveredResult autodiscover.Result
	discoveredFrom   bool

	// The row the last save or test rejected, marked red until it is edited or
	// the next attempt replaces it. Tracked separately from statusMsg because
	// the zero amField is a real row and cannot double as "nothing".
	invalidField    amField
	hasInvalidField bool
}

func NewAccountManager(database *db.DB) AccountManager {
	am := AccountManager{db: database, provider: "Custom", imapTLS: true, smtpTLS: true}
	am.nameInput = newAMInput("display name", false)
	am.imapHostInput = newAMInput("imap.example.com", false)
	am.imapPortInput = newAMInput("993", false)
	am.smtpHostInput = newAMInput("smtp.example.com", false)
	am.smtpPortInput = newAMInput("587", false)
	am.userInput = newAMInput("you@example.com", false)
	am.smtpUserInput = newAMInput("same as email / login", false)
	am.smtpPassInput = newAMInput("same as password", true)
	am.passInput = newAMInput("password", true)
	// IMAP and SMTP set no password length limit, so neither does the form:
	// a cap here would also silently cut a longer password loaded from the
	// config, and saving would write the cut copy back.
	am.smtpPassInput.CharLimit = 0
	am.passInput.CharLimit = 0
	am.passCmdInput = newAMInput("optional, e.g. pass show mail/work", false)
	am.passCmdInput.CharLimit = 1024
	am.smtpPassCmdInput = newAMInput("optional, e.g. pass show mail/smtp", false)
	am.smtpPassCmdInput.CharLimit = 1024
	am.fromInput = newAMInput("Your Name <you@example.com>", false)
	am.aliasesInput = newAMInput("Name <alias@example.com>,", false)
	am.syncInput = newAMInput("0 = push", false)
	am.sigArea = newAMSigArea()
	am.sigHTMLInput = newAMInput("~/signature.html", false)
	am.oauthCodeInput = newAMInput("code, or full browser redirect URL", false)
	am.oauthCodeInput.CharLimit = 2048 // a pasted redirect URL is long
	am.idFromInput = newAMInput("Your Name <you@other.example>", false)
	am.idSigArea = newAMSigArea()
	am.idSigArea.Placeholder = "blank uses the account's signature"
	am.idSigHTMLInput = newAMInput("blank uses the account's file", false)
	return am
}

// newAMSigArea builds the signature field. It is a textarea rather than a
// single-line input because a signature is usually several lines, and the old
// field made people type a literal \n escape to get one — a convention to learn,
// and an awkward key to reach on a Nordic layout.
const signatureFieldHeight = 4

func newAMSigArea() textarea.Model {
	ta := textarea.New()
	ta.Placeholder = "signature (enter for a new line)"
	ta.ShowLineNumbers = false
	ta.CharLimit = 2048
	ta.SetHeight(signatureFieldHeight)
	ta.Prompt = ""
	return ta
}

func newAMInput(placeholder string, password bool) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = 256
	if password {
		ti.EchoMode = textinput.EchoPassword
	}
	return ti
}

func (am *AccountManager) setData(accounts []db.Account, mailboxes []db.Mailbox, configs []config.AccountConfig, oauthCfg config.OAuthConfig, defaultConfigID string) {
	// Row order is always derived from config order, never held independently.
	// That is what lets an optimistic reorder revert for free when the config
	// write fails: re-running setData with the unchanged config restores it.
	am.accounts = sortAccountsByConfigOrder(accounts, configs)
	am.mailboxes = mailboxes
	am.configs = configs
	am.oauthCfg = oauthCfg
	am.defaultConfigID = defaultConfigID
	am.cursor = clamp(am.cursor, 0, max(0, len(am.accounts)-1))
}

func (am *AccountManager) focusField(f amField) {
	am.focusedField = f
	am.nameInput.Blur()
	am.imapHostInput.Blur()
	am.imapPortInput.Blur()
	am.smtpHostInput.Blur()
	am.smtpPortInput.Blur()
	am.userInput.Blur()
	am.smtpUserInput.Blur()
	am.smtpPassInput.Blur()
	am.passInput.Blur()
	am.passCmdInput.Blur()
	am.smtpPassCmdInput.Blur()
	am.fromInput.Blur()
	am.syncInput.Blur()
	am.sigArea.Blur()
	am.aliasesInput.Blur()
	am.sigHTMLInput.Blur()
	am.oauthCodeInput.Blur()
	switch f {
	case amFieldName:
		am.nameInput.Focus()
	case amFieldColor:
		// no input to focus; handled in updateForm
	case amFieldIMAPHost:
		am.imapHostInput.Focus()
	case amFieldIMAPPort:
		am.imapPortInput.Focus()
	case amFieldSMTPHost:
		am.smtpHostInput.Focus()
	case amFieldSMTPPort:
		am.smtpPortInput.Focus()
	case amFieldUser:
		am.userInput.Focus()
	case amFieldSMTPUser:
		am.smtpUserInput.Focus()
	case amFieldSMTPPass:
		am.smtpPassInput.Focus()
	case amFieldPass:
		am.passInput.Focus()
	case amFieldPassCmd:
		am.passCmdInput.Focus()
	case amFieldSMTPPassCmd:
		am.smtpPassCmdInput.Focus()
	case amFieldOAuthCode:
		am.oauthCodeInput.Focus()
	case amFieldFrom:
		am.fromInput.Focus()
	case amFieldAliases:
		am.aliasesInput.Focus()
	case amFieldSyncInterval:
		am.syncInput.Focus()
	case amFieldSignature:
		_ = am.sigArea.Focus()
	case amFieldSignatureHTML:
		am.sigHTMLInput.Focus()
	}
}

func (am *AccountManager) populateFormFrom(acfg config.AccountConfig) {
	am.provider = acfg.Provider
	// Unknown providers (empty, or presets that no longer exist, e.g. the
	// removed Outlook preset) edit as Custom so the saved hosts stay visible.
	if _, ok := providerPresets[am.provider]; !ok {
		am.provider = "Custom"
	}
	am.editConfigID = acfg.ID
	am.nameInput.SetValue(acfg.Name)
	am.imapHostInput.SetValue(acfg.IMAPHost)
	am.imapPortInput.SetValue(portFieldValue(acfg.IMAPPort))
	am.imapTLS = acfg.IMAPTLS
	am.smtpHostInput.SetValue(acfg.SMTPHost)
	am.smtpPortInput.SetValue(portFieldValue(acfg.SMTPPort))
	am.smtpTLS = acfg.SMTPTLS
	am.userInput.SetValue(acfg.User)
	am.smtpUserInput.SetValue(acfg.SMTPUser)
	am.smtpPassInput.SetValue(acfg.SMTPPassword)
	am.passInput.SetValue(acfg.Password)
	am.passCmdInput.SetValue(acfg.PasswordCommand)
	am.smtpPassCmdInput.SetValue(acfg.SMTPPasswordCommand)
	// A password a command printed is not the account's to edit: the field
	// stays empty and the command runs again on save or test.
	if acfg.PasswordCommand != "" {
		am.passInput.SetValue("")
	}
	if acfg.SMTPPasswordCommand != "" {
		am.smtpPassInput.SetValue("")
	}
	am.fromInput.SetValue(acfg.From)
	am.aliasesInput.SetValue(acfg.Aliases)
	am.identities = slices.Clone(acfg.Identities)
	am.syncInput.SetValue(strconv.Itoa(acfg.SyncMinutes))
	// The form is single-line; real newlines round-trip as literal \n escapes.
	am.sigArea.SetValue(acfg.Signature)
	am.sigHTMLInput.SetValue(acfg.SignatureHTMLFile)
	am.embedSignatureImages = acfg.EmbedSignatureImages
	am.formatIdx = mailFormatIndex(acfg.MailFormat)
	am.unencryptedIMAPHost = ""
	if acfg.IMAPAllowUnencrypted {
		am.unencryptedIMAPHost = acfg.IMAPHost
	}
	// Auth method comes from the explicit marker, never from "a token exists".
	am.useOAuth = acfg.AuthMethod == config.AuthOAuth2
	// Carry the existing refresh token so buildCfg preserves OAuth on save.
	am.oauthRefreshToken = acfg.RefreshToken
	am.oauthSignedIn = acfg.RefreshToken != ""
	am.oauthAwaitingCode = false
	// Snapshot for the provider-cycle restore (see the amFieldProvider handler).
	am.origProvider = am.provider
	am.origAuthMethod = acfg.AuthMethod
	am.origRefreshToken = acfg.RefreshToken
}

func (am AccountManager) buildCfg() config.AccountConfig {
	imapPort, _ := parsePort(am.imapPortInput.Value(), defaultIMAPPort)
	smtpPort, _ := parsePort(am.smtpPortInput.Value(), defaultSMTPPort)
	cfg := config.AccountConfig{
		ID:                am.editConfigID,
		Provider:          am.provider,
		Name:              strings.TrimSpace(am.nameInput.Value()),
		IMAPHost:          strings.TrimSpace(am.imapHostInput.Value()),
		IMAPPort:          imapPort,
		IMAPTLS:           am.imapTLS,
		SMTPHost:          strings.TrimSpace(am.smtpHostInput.Value()),
		SMTPPort:          smtpPort,
		SMTPTLS:           am.smtpTLS,
		User:              strings.TrimSpace(am.userInput.Value()),
		SMTPUser:          strings.TrimSpace(am.smtpUserInput.Value()),
		SMTPPassword:      am.smtpPassInput.Value(),
		Password:          am.passInput.Value(),
		From:              strings.TrimSpace(am.fromInput.Value()),
		Aliases:           strings.Join(config.SplitAddressList(am.aliasesInput.Value()), ", "),
		SyncMinutes:       func() int { n, _ := parseSyncMinutes(am.syncInput.Value()); return n }(),
		Signature:         strings.TrimSpace(am.sigArea.Value()),
		SignatureHTMLFile: strings.TrimSpace(am.sigHTMLInput.Value()),
		Identities:        slices.Clone(am.identities),

		EmbedSignatureImages: am.embedSignatureImages,
		MailFormat:           mailFormats[am.formatIdx].Value,

		PasswordCommand:     strings.TrimSpace(am.passCmdInput.Value()),
		SMTPPasswordCommand: strings.TrimSpace(am.smtpPassCmdInput.Value()),
	}
	if preset, ok := providerPresets[am.provider]; ok {
		cfg.IMAPHost = preset.IMAPHost
		cfg.IMAPPort = preset.IMAPPort
		cfg.IMAPTLS = preset.IMAPTLS
		cfg.SMTPHost = preset.SMTPHost
		cfg.SMTPPort = preset.SMTPPort
		cfg.SMTPTLS = preset.SMTPTLS
	}
	// Permission to log in unencrypted was given for one server only.
	cfg.IMAPAllowUnencrypted = cfg.IMAPHost != "" && cfg.IMAPHost == am.unencryptedIMAPHost
	// Auth method is written explicitly. OAuth requires a provider that supports
	// it, the selector set to OAuth, AND a completed sign-in (refresh token) —
	// so a stray "OAuth mode" detour with no sign-in still saves as app-password
	// (the password from am.passInput is kept). ClientID/Secret are toml:"-" —
	// they only feed the live connect on save/test; fillSecrets re-fills them on
	// later loads from the app-level [oauth] config.
	if am.keepsPausedGoogleOAuth() {
		// Google OAuth is paused, but an existing OAuth account saved without
		// an app password keeps its sign-in rather than losing all credentials.
		cfg.AuthMethod = config.AuthOAuth2
		cfg.RefreshToken = am.oauthRefreshToken
		cfg.Password = ""
	} else if am.providerSupportsOAuth() && am.useOAuth && am.oauthRefreshToken != "" {
		cfg.AuthMethod = config.AuthOAuth2
		cfg.RefreshToken = am.oauthRefreshToken
		cfg.Password = ""
		if am.provider == "Outlook" {
			cfg.ClientID = am.oauthCfg.MSClientID // public client — no secret
		} else {
			cfg.ClientID = am.oauthCfg.GoogleClientID
			cfg.ClientSecret = am.oauthCfg.GoogleClientSecret
		}
	} else {
		cfg.AuthMethod = config.AuthPassword
		cfg.RefreshToken = ""
	}
	return cfg
}

// focusConfigID puts the highlight on the row owned by the given config block,
// so the cursor follows a moved account through both a successful write and a
// reverted one.
func (am *AccountManager) focusConfigID(id string) {
	if id == "" {
		return
	}
	for i, acc := range am.accounts {
		if acfg, ok := am.configForAccount(acc); ok && acfg.ID == id {
			am.cursor = i
			return
		}
	}
}

// orderedConfigIDs is the manager's current account order as stable IDs.
func (am AccountManager) orderedConfigIDs() []string {
	ids := make([]string, 0, len(am.configs))
	for _, c := range am.configs {
		ids = append(ids, c.ID)
	}
	return ids
}

// moveSelected reorders the highlighted account by delta and reports the new
// order upward. It mutates only the manager's own copy of the config list; the
// Model owns config.toml and writes it, and re-syncs this model either way.
func (am AccountManager) moveSelected(delta int) (AccountManager, tea.Cmd, bool) {
	target := am.cursor + delta
	if am.cursor < 0 || am.cursor >= len(am.accounts) || target < 0 || target >= len(am.accounts) {
		return am, nil, false
	}
	fromCfg, okFrom := am.configForAccount(am.accounts[am.cursor])
	toCfg, okTo := am.configForAccount(am.accounts[target])
	if !okFrom || !okTo {
		// An account row with no reachable [[account]] block has no position in
		// config order to swap, so there is nothing to persist.
		am.statusMsg = "no settings for this account — re-enter its server details"
		return am, nil, false
	}
	configs := append([]config.AccountConfig(nil), am.configs...)
	i, j := -1, -1
	for k, c := range configs {
		switch c.ID {
		case fromCfg.ID:
			i = k
		case toCfg.ID:
			j = k
		}
	}
	if i < 0 || j < 0 {
		return am, nil, false
	}
	configs[i], configs[j] = configs[j], configs[i]
	am.configs = configs
	am.accounts = sortAccountsByConfigOrder(am.accounts, am.configs)
	am.cursor = target
	am.statusMsg = ""
	ids := am.orderedConfigIDs()
	moved := fromCfg.ID
	return am, func() tea.Msg {
		return AccountOrderChangedMsg{OrderedIDs: ids, FocusConfigID: moved}
	}, false
}

// setSelectedDefault marks the highlighted account as the default sender.
// There is no toggle-off: a mail client always sends from some account, so
// clearing the default would only fall back to an implicit one.
func (am AccountManager) setSelectedDefault() (AccountManager, tea.Cmd, bool) {
	acc := am.selectedAccount()
	if acc == nil {
		return am, nil, false
	}
	acfg, ok := am.configForAccount(*acc)
	if !ok {
		am.statusMsg = "no settings for this account — re-enter its server details"
		return am, nil, false
	}
	if acfg.ID == am.defaultConfigID {
		return am, nil, false
	}
	am.defaultConfigID = acfg.ID
	name := acc.Name
	if name == "" {
		name = acfg.Name
	}
	am.statusMsg = "default sender: " + name
	return am, func() tea.Msg {
		return AccountDefaultChangedMsg{ConfigID: acfg.ID, Name: name}
	}, false
}

func (am AccountManager) selectedAccount() *db.Account {
	if am.cursor < 0 || am.cursor >= len(am.accounts) {
		return nil
	}
	return &am.accounts[am.cursor]
}

func colorIndexForHex(hex string) int {
	for i, c := range accountColorList {
		if c.Hex == hex {
			return i
		}
	}
	return 0
}

// configForAccount resolves the config block that owns an account row. It joins
// on the stable ID; the name fallback covers a row whose config_id the
// migration left blank because the name was ambiguous, and it only matches when
// exactly one config block claims that name.
func (am AccountManager) configForAccount(acc db.Account) (config.AccountConfig, bool) {
	if acc.ConfigID != "" {
		for _, acfg := range am.configs {
			if acfg.ID == acc.ConfigID {
				return acfg, true
			}
		}
		return config.AccountConfig{}, false
	}
	var found config.AccountConfig
	matches := 0
	for _, acfg := range am.configs {
		if acfg.Name == acc.Name {
			found = acfg
			matches++
		}
	}
	return found, matches == 1
}

func (am AccountManager) statusForeground(chrome managerChrome) lipgloss.Color {
	msg := strings.ToUpper(strings.TrimSpace(am.statusMsg))
	switch {
	case strings.HasPrefix(msg, "CONNECTED:"), strings.HasPrefix(msg, "SAVED:"), strings.HasPrefix(msg, "DELETED"),
		strings.HasPrefix(msg, "SIGNED IN"), strings.HasPrefix(msg, "SIGN-IN URL"),
		strings.HasPrefix(msg, "DEFAULT SENDER"), strings.HasPrefix(msg, "FOUND:"):
		return chrome.successFg
	case isDiscoveryRemark(msg):
		return chrome.muted
	default:
		return chrome.errorFg
	}
}

// isDiscoveryRemark matches server-lookup messages that only report on an
// optional helper: a lookup in progress, nothing published, or a lookup that
// doesn't apply. None of them stopped anything, so none is styled as a failure.
func isDiscoveryRemark(msg string) bool {
	for _, p := range []string{"LOOKING UP SERVERS", "NO SERVER SETTINGS PUBLISHED", "SERVER LOOKUP IS FOR CUSTOM", "ENTER AN EMAIL ADDRESS IN THE"} {
		if strings.HasPrefix(msg, p) {
			return true
		}
	}
	return false
}

// fieldLabelFg picks a row label's color: red when validation rejected that
// row, bright while it is focused, muted otherwise. Red outranks focus, since
// rejecting a row also focuses it and the point is to show which one.
func (am AccountManager) fieldLabelFg(field amField, chrome managerChrome) lipgloss.Color {
	switch {
	case am.hasInvalidField && am.invalidField == field:
		return chrome.errorFg
	case am.focusedField == field:
		return chrome.text
	default:
		return chrome.muted
	}
}

// statusIsFailure reports whether the status message is something that stopped
// the action, as opposed to a confirmation or a remark. A NOTE — the
// duplicate-name warning — is deliberately excluded: the save went through, so
// it should not be dressed as a failure.
func (am AccountManager) statusIsFailure(chrome managerChrome) bool {
	if am.statusForeground(chrome) != chrome.errorFg {
		return false
	}
	// A failed server lookup is worth noticing but blocked nothing either: the
	// form is still there to fill in by hand.
	msg := strings.ToUpper(strings.TrimSpace(am.statusMsg))
	return !strings.HasPrefix(msg, "NOTE:") && !strings.HasPrefix(msg, "SERVER LOOKUP FAILED")
}

// statusPill picks the pill a status message is drawn in, the same fills the
// main status bar uses: red for what stopped, green for what went through, and
// yellow for a note or a lookup still in progress.
func (am AccountManager) statusPill(chrome managerChrome) alertPill {
	switch {
	case am.statusIsFailure(chrome):
		return alertPillFor(chrome.theme, alertErr)
	case am.statusForeground(chrome) == chrome.successFg:
		return alertPillFor(chrome.theme, alertOK)
	default:
		return alertPillFor(chrome.theme, alertWarn)
	}
}

// renderStatusBar draws the message under the account manager as a round-ended
// pill, matching the main status bar. Plain themes use brackets instead.
func (am AccountManager) renderStatusBar(width int, chrome managerChrome) string {
	if am.statusMsg == "" {
		return ""
	}
	text := truncate(am.redactSensitive(am.statusMsg), max(1, width-4))
	if chrome.plainUI {
		return statusBand(width, chrome, am.statusForeground(chrome), "["+text+"]")
	}
	pill := am.statusPill(chrome)
	row := lipgloss.NewStyle().Background(chrome.statusBg)
	if pill.glyph != "" {
		text = pill.glyph + " " + text
	}
	chip := tagChip{text: text, filled: true, ends: config.TagEndsRound}
	rendered := renderChipsWith([]tagChip{chip}, func(string) tagColor { return tagColor{bg: pill.fill, fg: pill.text} }, chrome.statusBg, row)
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, rendered, lipgloss.WithWhitespaceBackground(chrome.statusBg))
}

// statusBand draws a status or progress message centered on the status line's
// gray band.
func statusBand(width int, chrome managerChrome, fg lipgloss.Color, text string) string {
	return lipgloss.NewStyle().
		Background(chrome.statusBg).
		Foreground(fg).
		Width(width).
		Padding(0, 1).
		Align(lipgloss.Center).
		Render(truncate(text, max(1, width-2)))
}

func (am AccountManager) redactSensitive(s string) string {
	return am.redactSensitiveWithAccounts(s, nil)
}

func (am AccountManager) redactSensitiveWithAccounts(s string, extraAccounts []config.AccountConfig) string {
	cfg := config.DefaultConfig()
	cfg.Accounts = append(cfg.Accounts, am.configs...)
	cfg.Accounts = append(cfg.Accounts, extraAccounts...)
	if pass := am.passInput.Value(); strings.TrimSpace(pass) != "" {
		cfg.Accounts = append(cfg.Accounts, config.AccountConfig{Password: pass})
	}
	if pass := am.smtpPassInput.Value(); strings.TrimSpace(pass) != "" {
		cfg.Accounts = append(cfg.Accounts, config.AccountConfig{SMTPPassword: pass})
	}
	if tok := strings.TrimSpace(am.oauthRefreshToken); tok != "" {
		cfg.Accounts = append(cfg.Accounts, config.AccountConfig{RefreshToken: tok})
	}
	return config.RedactSecrets(s, cfg)
}

func (am AccountManager) Update(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	switch am.mode {
	case amList:
		return am.updateList(msg, keys)
	case amAdd, amEdit:
		left := am.focusedField == amFieldUser
		am, cmd, done := am.updateForm(msg, keys)
		if left && am.focusedField != amFieldUser && (am.mode == amAdd || am.mode == amEdit) {
			var lookup tea.Cmd
			am, lookup, _ = am.startDiscovery(true)
			cmd = tea.Batch(cmd, lookup)
		}
		return am, cmd, done
	case amConfirmDelete:
		return am.updateConfirmDelete(msg, keys)
	case amPickSigHTML:
		return am.updateSigPicker(msg, keys)
	case amIdentities:
		return am.updateIdentities(msg, keys)
	case amIdentityEdit:
		return am.updateIdentityEdit(msg, keys)
	case amIdentityConfirmDelete:
		return am.updateIdentityConfirmDelete(msg, keys)
	}
	return am, nil, false
}

func (am AccountManager) updateList(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, nil, false
	}
	switch {
	case keyMatches(km, keys.Cancel), keyMatches(km, keys.Back):
		return am, nil, true
	case keyMatches(km, keys.Up):
		if am.cursor > 0 {
			am.cursor--
		}
	case keyMatches(km, keys.Down):
		if am.cursor < len(am.accounts)-1 {
			am.cursor++
		}
	case keyMatches(km, keys.MoveAccountUp):
		return am.moveSelected(-1)
	case keyMatches(km, keys.MoveAccountDown):
		return am.moveSelected(1)
	case keyMatches(km, keys.Space):
		return am.setSelectedDefault()
	case keyMatches(km, keys.Add):
		am.mode = amAdd
		am.editAccountID = 0
		am.resetForm()
		// A new account gets its identity here, not at save time, so the OAuth
		// sign-in that may happen mid-form already keys its token on it.
		am.editConfigID = config.NewAccountID()
		am.focusField(amFieldUser)
	case keyMatches(km, keys.Edit):
		if acc := am.selectedAccount(); acc != nil {
			am.mode = amEdit
			am.editAccountID = acc.ID
			am.resetForm()
			am.focusField(amFieldUser)
			if acfg, ok := am.configForAccount(*acc); ok {
				am.populateFormFrom(acfg)
			} else {
				// An account row with no reachable config block — the state that
				// produced "dial tcp :0". Editing it adopts it under a fresh
				// identity rather than re-attaching it by name.
				am.editConfigID = config.NewAccountID()
				am.nameInput.SetValue(acc.Name)
			}
			if am.editConfigID == "" {
				am.editConfigID = config.NewAccountID()
			}
			am.colorIdx = colorIndexForHex(acc.Color)
		}
	case keyMatches(km, keys.Delete):
		if am.selectedAccount() != nil {
			am.mode = amConfirmDelete
		}
	}
	return am, nil, false
}

func (am *AccountManager) updateFocusedInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	// Typing in the rejected row means it is being addressed; the next save
	// re-checks it, so the mark does not outlive the edit.
	if am.hasInvalidField && am.invalidField == am.focusedField {
		am.clearInvalidField()
	}
	switch am.focusedField {
	case amFieldName:
		am.nameInput, cmd = am.nameInput.Update(msg)
	case amFieldIMAPHost:
		am.imapHostInput, cmd = am.imapHostInput.Update(msg)
	case amFieldIMAPPort:
		am.imapPortInput, cmd = am.imapPortInput.Update(msg)
	case amFieldSMTPHost:
		am.smtpHostInput, cmd = am.smtpHostInput.Update(msg)
	case amFieldSMTPPort:
		am.smtpPortInput, cmd = am.smtpPortInput.Update(msg)
	case amFieldUser:
		before := am.userInput.Value()
		am.userInput, cmd = am.userInput.Update(msg)
		if am.userInput.Value() != before && strings.TrimSpace(am.userInput.Value()) != am.discoveredFor {
			am.clearDiscoveredSettings()
		}
	case amFieldSMTPUser:
		am.smtpUserInput, cmd = am.smtpUserInput.Update(msg)
	case amFieldSMTPPass:
		am.smtpPassInput, cmd = am.smtpPassInput.Update(msg)
	case amFieldPass:
		am.passInput, cmd = am.passInput.Update(msg)
	case amFieldPassCmd:
		am.passCmdInput, cmd = am.passCmdInput.Update(msg)
	case amFieldSMTPPassCmd:
		am.smtpPassCmdInput, cmd = am.smtpPassCmdInput.Update(msg)
	case amFieldOAuthCode:
		am.oauthCodeInput, cmd = am.oauthCodeInput.Update(msg)
	case amFieldFrom:
		am.fromInput, cmd = am.fromInput.Update(msg)
	case amFieldAliases:
		am.aliasesInput, cmd = am.aliasesInput.Update(msg)
	case amFieldSyncInterval:
		am.syncInput, cmd = am.syncInput.Update(msg)
	case amFieldSignature:
		am.sigArea, cmd = am.sigArea.Update(msg)
	case amFieldSignatureHTML:
		am.sigHTMLInput, cmd = am.sigHTMLInput.Update(msg)
	}
	return cmd
}

func (am AccountManager) updateForm(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	// Sign-in results arrive async while the form is busy — handle them before
	// the busy guard.
	switch dm := msg.(type) {
	case googleBrowserReadyMsg:
		return am.googleBrowserReady(dm)
	case googleSignInExpiredMsg:
		if am.oauthActive && dm.attempt == am.oauthCtx {
			am.cancelOAuth()
			am.statusMsg = "SIGN-IN TIMED OUT — PRESS CTRL+O TO TRY AGAIN"
			am.focusField(amFieldOAuthSignIn)
		}
		return am, nil, false
	case DeviceCodeMsg:
		if !am.oauthActive || dm.attempt != am.oauthCtx || am.provider != "Outlook" {
			return am, nil, false // stale result from a cancelled flow
		}
		if dm.Err != nil {
			// A Microsoft client may not support device authorization.
			return am.startAuthCodeFlow()
		}
		am.busyMsg = fmt.Sprintf("GO TO %s AND ENTER CODE %s (ESC CANCELS)", dm.VerificationURL, dm.UserCode)
		return am, am.pollDeviceTokenCmd(dm.da), false
	case OAuth2DoneMsg:
		if !am.oauthActive || dm.attempt != am.oauthCtx {
			return am, nil, false // stale result from a cancelled flow
		}
		if dm.Err != nil && am.oauthAwaitingCode && am.provider != "Gmail" {
			// A bad paste doesn't consume the PKCE verifier — keep the flow
			// alive so the user can paste again without restarting.
			am.busy = false
			am.busyMsg = ""
			am.statusMsg = fmt.Sprintf("SIGN-IN FAILED: %v", dm.Err)
			am.focusField(amFieldOAuthCode)
			return am, nil, false
		}
		provider := am.provider
		am.cancelOAuth()
		if dm.Err != nil {
			if provider == "Gmail" {
				am.statusMsg = googleSignInError(dm.Err)
			} else {
				am.statusMsg = fmt.Sprintf("SIGN-IN FAILED: %v", dm.Err)
			}
			am.focusField(amFieldOAuthSignIn)
			return am, nil, false
		}
		if dm.RefreshToken == "" {
			am.statusMsg = "SIGN-IN FAILED: NO REFRESH TOKEN RETURNED — PRESS CTRL+O TO APPROVE AGAIN"
			am.focusField(amFieldOAuthSignIn)
			return am, nil, false
		}
		am.oauthSignedIn = true
		am.oauthRefreshToken = dm.RefreshToken
		// Drop any cached tokens for this account so the next connect seeds
		// from the freshly issued refresh token.
		forgetOAuthToken(provider, am.buildCfg().SessionKey())
		am.statusMsg = "SIGNED IN: " + strings.ToUpper(oauthVendor(provider)) + " ACCOUNT LINKED"
		am.focusField(amFieldFrom)
		return am, nil, false
	}
	if am.busy {
		if km, ok := msg.(tea.KeyMsg); ok && am.oauthBrowserFlow != nil && km.Type == tea.KeyCtrlP {
			am.enableGoogleManualEntry()
			return am, nil, false
		}
		// Allow bailing out of a pending device-code approval (it can take
		// many minutes to expire on its own).
		if km, ok := msg.(tea.KeyMsg); ok && am.oauthActive && keyMatches(km, keys.Cancel) {
			am.cancelOAuth()
			am.statusMsg = "SIGN-IN CANCELLED"
			am.focusField(amFieldOAuthSignIn)
		}
		return am, nil, false
	}
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, am.updateFocusedInput(msg), false
	}
	switch {
	case keyMatches(km, keys.Cancel):
		if am.oauthAwaitingCode {
			// Esc during code entry abandons the sign-in, not the form.
			am.cancelOAuth()
			am.statusMsg = "SIGN-IN CANCELLED"
			am.focusField(amFieldOAuthSignIn)
			return am, nil, false
		}
		am.mode = amList
		am.statusMsg = ""
	case keyMatches(km, keys.AttachFile) && am.focusedField == amFieldSignatureHTML:
		return am.openSigPicker()
	case am.focusedField == amFieldIdentities && (keyMatches(km, keys.Confirm) || km.String() == " "):
		return am.openIdentities()
	case keyMatches(km, keys.TestAccount):
		return am.testForm()
	case keyMatches(km, keys.Save):
		return am.submitForm()
	case keyMatches(km, keys.OAuthSignIn):
		if am.providerSupportsOAuth() {
			return am.startOAuthSignIn()
		}
	case keyMatches(km, keys.Tab):
		am.advanceField(1)
	case am.formNavMatches(km, keys.Down):
		// The signature is the one field with lines of its own, so down walks
		// them first and only leaves from the last one. Tab always leaves.
		if am.signatureCursorCanMove(1) {
			return am, am.updateFocusedInput(msg), false
		}
		am.advanceField(1)
	case am.formNavMatches(km, keys.Up):
		if am.signatureCursorCanMove(-1) {
			return am, am.updateFocusedInput(msg), false
		}
		am.advanceField(-1)
	case am.focusedField == amFieldProvider && (keyMatches(km, keys.Left) || keyMatches(km, keys.Right)):
		for i, p := range providerList {
			if p == am.provider {
				if keyMatches(km, keys.Right) {
					am.setProvider(providerList[(i+1)%len(providerList)])
				} else {
					am.setProvider(providerList[(i-1+len(providerList))%len(providerList)])
				}
				break
			}
		}
	case keyMatches(km, keys.DiscoverServers):
		return am.startDiscovery(false)
	case keyMatches(km, keys.PasswordDialog):
		return am.startPasswordDialog()
	case am.focusedField == amFieldColor && (keyMatches(km, keys.Left) || keyMatches(km, keys.Right)):
		if keyMatches(km, keys.Right) {
			am.colorIdx = (am.colorIdx + 1) % len(accountColorList)
		} else {
			am.colorIdx = (am.colorIdx - 1 + len(accountColorList)) % len(accountColorList)
		}
	case am.focusedField == amFieldFormat && (keyMatches(km, keys.Left) || keyMatches(km, keys.Right) || km.String() == " "):
		step := 1
		if keyMatches(km, keys.Left) {
			step = len(mailFormats) - 1
		}
		am.formatIdx = (am.formatIdx + step) % len(mailFormats)
	case am.focusedField == amFieldAuthMethod && (keyMatches(km, keys.Left) || keyMatches(km, keys.Right)):
		am.useOAuth = !am.useOAuth
		if !am.useOAuth {
			am.cancelOAuth() // abandon any pending sign-in; a completed one is kept
		}
	case keyMatches(km, keys.Backspace):
		// let input handle it
		fallthrough
	default:
		// toggle TLS fields
		if km.String() == " " {
			switch am.focusedField {
			case amFieldIMAPTLS:
				am.imapTLS = !am.imapTLS
				return am, nil, false
			case amFieldSMTPTLS:
				am.smtpTLS = !am.smtpTLS
				return am, nil, false
			case amFieldOAuthSignIn:
				return am.startOAuthSignIn()
			}
		}
		if keyMatches(km, keys.Confirm) {
			if am.focusedField == amFieldSignature {
				// The whole point of the multi-line field: enter makes a line.
				return am, am.updateFocusedInput(msg), false
			}
			if am.focusedField == amFieldOAuthSignIn {
				return am.startOAuthSignIn()
			}
			if am.focusedField == amFieldOAuthCode {
				return am.submitOAuthCode()
			}
			if am.focusedField == amFieldSyncInterval || am.focusedField == amFieldSMTPPassCmd {
				// submit — SMTP Pass cmd is the last row; Sync kept its own submit-on-enter too.
				return am.submitForm()
			}
			am.advanceField(1)
			return am, nil, false
		}
		return am, am.updateFocusedInput(msg), false
	}
	return am, nil, false
}

// rejectField reports a validation failure: the reason goes to the status bar
// and the row itself turns red. Focus moves there too — on a short terminal
// the offending row is often scrolled out of sight, and the red label is no
// use to someone who cannot see it.
func (am AccountManager) rejectField(f formFailure) AccountManager {
	am.statusMsg = f.msg
	am.invalidField = f.field
	am.hasInvalidField = true
	am.focusField(f.field)
	return am
}

func (am *AccountManager) clearInvalidField() {
	am.hasInvalidField = false
}

func (am AccountManager) submitForm() (AccountManager, tea.Cmd, bool) {
	acfg := am.buildCfg()
	color := accountColorList[am.colorIdx].Hex
	if f := am.validateForm(acfg); !f.ok() {
		return am.rejectField(f), nil, false
	}
	am.clearInvalidField()
	am.busy = true
	am.busyMsg = "CONNECTING TO IMAP..."
	if acfg.PasswordCommand != "" || acfg.SMTPPasswordCommand != "" {
		am.busyMsg = "RUNNING PASSWORD COMMAND, THEN CONNECTING..."
	}
	am.statusMsg = am.duplicateNameWarning(acfg)
	return am, saveAccountCmd(acfg, am.editAccountID, color), false
}

func (am AccountManager) testForm() (AccountManager, tea.Cmd, bool) {
	acfg := am.buildCfg()
	if f := am.validateForm(acfg); !f.ok() {
		return am.rejectField(f), nil, false
	}
	am.clearInvalidField()
	am.busy = true
	am.busyMsg = "TESTING ACCOUNT..."
	if acfg.PasswordCommand != "" || acfg.SMTPPasswordCommand != "" {
		am.busyMsg = "RUNNING PASSWORD COMMAND, THEN TESTING..."
	}
	am.statusMsg = ""
	return am, testAccountCmd(acfg), false
}

// setProvider switches the form's provider, abandoning any in-flight sign-in.
// Returning to the account's original provider restores its loaded auth state,
// so a stray arrow keypress leaves nothing changed; any other provider drops
// the previous sign-in and takes the new provider's default auth method.
func (am *AccountManager) setProvider(p string) {
	am.provider = p
	am.cancelOAuth()
	if am.provider == am.origProvider {
		am.useOAuth = am.origAuthMethod == config.AuthOAuth2
		am.oauthRefreshToken = am.origRefreshToken
		am.oauthSignedIn = am.origRefreshToken != ""
	} else {
		am.oauthSignedIn = false
		am.oauthRefreshToken = ""
		am.useOAuth = am.defaultUseOAuth()
	}
}

// presetHost names the company behind each preset, for the discovery status.
var presetHost = map[string]string{"Gmail": "Google", "Outlook": "Microsoft", "Yahoo": "Yahoo", "iCloud": "Apple"}

// discoverServers is a seam so tests don't query real DNS.
var discoverServers = autodiscover.Discover

// startDiscovery looks up a Custom account's servers from its email domain.
// The lookup runs in the background and the form stays editable; the result
// only pre-fills rows for the user to check and is never saved or connected
// on its own, because DNS answers are unauthenticated. An auto lookup (from
// leaving the Email row) runs once per address and only while both host rows
// are empty; Ctrl+L always runs and may replace what is there.
func (am AccountManager) startDiscovery(auto bool) (AccountManager, tea.Cmd, bool) {
	email := strings.TrimSpace(am.userInput.Value())
	if am.provider != "Custom" {
		if !auto {
			am.statusMsg = "SERVER LOOKUP IS FOR CUSTOM ACCOUNTS — THIS PROVIDER'S SERVERS ARE BUILT IN"
		}
		return am, nil, false
	}
	if !isEmailAddress(email) {
		if !auto {
			am.statusMsg = "ENTER AN EMAIL ADDRESS IN THE EMAIL / LOGIN ROW TO LOOK UP ITS SERVERS"
		}
		return am, nil, false
	}
	if auto && (am.discoveredFor == email || !am.hostRowsEmpty()) {
		return am, nil, false
	}
	am.discoveredFor = email
	am.statusMsg = "LOOKING UP SERVERS FOR " + email + "…"
	return am, discoverServersCmd(email, auto), false
}

func (am AccountManager) hostRowsEmpty() bool {
	return strings.TrimSpace(am.imapHostInput.Value()) == "" && strings.TrimSpace(am.smtpHostInput.Value()) == ""
}

// clearDiscoveredSettings removes values still owned by the previous lookup.
// Rows edited by the user remain available for a manual lookup or save.
func (am *AccountManager) clearDiscoveredSettings() {
	if am.discoveredFor == "" {
		return
	}
	res := am.discoveredResult
	if res.Preset != "" && am.provider == res.Preset {
		am.setProvider("Custom")
	}
	if res.Preset == "" && res.IMAPHost != "" {
		if am.imapHostInput.Value() == res.IMAPHost {
			am.imapHostInput.Reset()
		}
		if am.imapPortInput.Value() == strconv.Itoa(res.IMAPPort) {
			am.imapPortInput.SetValue("993")
		}
		if am.imapTLS == res.IMAPTLS {
			am.imapTLS = true
		}
		if am.smtpHostInput.Value() == res.SMTPHost {
			am.smtpHostInput.Reset()
		}
		if am.smtpPortInput.Value() == strconv.Itoa(res.SMTPPort) {
			am.smtpPortInput.SetValue("587")
		}
		if am.smtpTLS == res.SMTPTLS {
			am.smtpTLS = true
		}
	}
	if am.discoveredFrom && am.fromInput.Value() == am.discoveredFor {
		am.fromInput.Reset()
	}
	am.discoveredFor = ""
	am.discoveredResult = autodiscover.Result{}
	am.discoveredFrom = false
	for _, prefix := range []string{"LOOKING UP SERVERS", "FOUND:", "NO SERVER SETTINGS PUBLISHED", "SERVER LOOKUP FAILED"} {
		if strings.HasPrefix(am.statusMsg, prefix) {
			am.statusMsg = ""
			break
		}
	}
}

// startPasswordDialog opens the native password dialog for the Password row.
// It is an addition to typing in the field, never a replacement: with no
// graphical session (SSH, headless) or no dialog program it says so and the
// terminal field keeps working.
func (am AccountManager) startPasswordDialog() (AccountManager, tea.Cmd, bool) {
	if am.focusedField != amFieldPass {
		return am, nil, false
	}
	if !passprompt.Available() {
		am.statusMsg = "NO GRAPHICAL PASSWORD DIALOG HERE — TYPE THE PASSWORD IN THE FIELD"
		return am, nil, false
	}
	login := strings.TrimSpace(am.userInput.Value())
	message := "Password for " + login
	if login == "" {
		message = "Account password"
	}
	am.statusMsg = "WAITING FOR THE PASSWORD DIALOG…"
	return am, func() tea.Msg {
		secret, err := passprompt.Ask("TideMail", message)
		return PasswordDialogMsg{Secret: secret, Err: err}
	}, false
}

// applyPasswordDialog puts the entered password in the Password row. It is saved
// with the account like a typed one, through the same keychain path. Cancelling
// leaves the field as it was.
func (am AccountManager) applyPasswordDialog(msg PasswordDialogMsg) AccountManager {
	if !am.inForm() {
		return am // the form closed while the dialog was open
	}
	switch {
	case errors.Is(msg.Err, passprompt.ErrCanceled):
		am.statusMsg = "PASSWORD ENTRY CANCELED — NOTHING CHANGED"
	case msg.Err != nil:
		am.statusMsg = "PASSWORD DIALOG FAILED — TYPE THE PASSWORD IN THE FIELD"
	default:
		am.passInput.SetValue(msg.Secret)
		am.statusMsg = "PASSWORD SET — PRESS CTRL+S TO SAVE THE ACCOUNT"
	}
	return am
}

func discoverServersCmd(email string, auto bool) tea.Cmd {
	return func() tea.Msg {
		// DNS plus up to two HTTPS autoconfig fetches.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := discoverServers(ctx, email)
		return ServersDiscoveredMsg{Email: email, Auto: auto, Result: res, Err: err}
	}
}

// applyDiscovery fills the form from a lookup. Results for a form that has
// closed, a different address, or (for auto lookups) a form the user has
// since started filling in by hand or moved off Custom are dropped.
func (am AccountManager) applyDiscovery(msg ServersDiscoveredMsg) AccountManager {
	if !am.inForm() || strings.TrimSpace(am.userInput.Value()) != msg.Email {
		return am
	}
	if msg.Auto && (am.provider != "Custom" || !am.hostRowsEmpty()) {
		if strings.HasPrefix(am.statusMsg, "LOOKING UP SERVERS") {
			am.statusMsg = ""
		}
		return am
	}
	domain := msg.Email[strings.LastIndex(msg.Email, "@")+1:]
	switch {
	case errors.Is(msg.Err, autodiscover.ErrNotFound):
		am.statusMsg = "NO SERVER SETTINGS PUBLISHED FOR " + domain + " — ENTER THEM BELOW"
		return am
	case msg.Err != nil:
		am.statusMsg = "SERVER LOOKUP FAILED: " + am.redactSensitive(msg.Err.Error())
		return am
	}
	if p := msg.Result.Preset; p != "" {
		am.discoveredResult = msg.Result
		am.setProvider(p)
		am.statusMsg = fmt.Sprintf("FOUND: %s IS HOSTED BY %s — USING %s SETTINGS", domain, strings.ToUpper(presetHost[p]), strings.ToUpper(p))
		return am
	}
	s := msg.Result.Servers
	am.discoveredResult = msg.Result
	am.discoveredFrom = false
	am.imapHostInput.SetValue(s.IMAPHost)
	am.imapPortInput.SetValue(strconv.Itoa(s.IMAPPort))
	am.imapTLS = s.IMAPTLS
	am.smtpHostInput.SetValue(s.SMTPHost)
	am.smtpPortInput.SetValue(strconv.Itoa(s.SMTPPort))
	am.smtpTLS = s.SMTPTLS
	am.statusMsg = fmt.Sprintf("FOUND: %s:%d / %s:%d", s.IMAPHost, s.IMAPPort, s.SMTPHost, s.SMTPPort)
	if login := msg.Result.Username; login != "" {
		// The host logs in with something other than the address. A login that
		// isn't an address makes From required, so keep the address there.
		am.userInput.SetValue(login)
		if strings.TrimSpace(am.fromInput.Value()) == "" {
			am.fromInput.SetValue(msg.Email)
			am.discoveredFrom = true
		}
		am.statusMsg = fmt.Sprintf("FOUND: %s:%d / %s:%d, LOGIN %s", s.IMAPHost, s.IMAPPort, s.SMTPHost, s.SMTPPort, login)
	}
	return am
}

// clipboardCopy is a seam so tests don't touch the real clipboard.
var clipboardCopy = clipboard.Copy

// authCodeExchanger is the common surface of the Google and Microsoft
// authorization-code (paste-back) flows.
type authCodeExchanger interface {
	Exchange(ctx context.Context, pasted string) (*oauth2.Token, error)
}

// providerSupportsOAuth reports whether the current provider has an OAuth path.
func (am AccountManager) providerSupportsOAuth() bool {
	return (am.provider == "Gmail" && !am.googleOAuthDisabled()) || am.provider == "Outlook"
}

// pausedGoogleOAuthAccount reports whether this form edits a Gmail account that
// signed in with OAuth before Google OAuth was paused.
func (am AccountManager) pausedGoogleOAuthAccount() bool {
	return am.googleOAuthDisabled() && am.origProvider == "Gmail" && am.origAuthMethod == config.AuthOAuth2 && am.oauthRefreshToken != ""
}

// keepsPausedGoogleOAuth reports whether saving keeps that account on OAuth:
// only until the user types an app password, which switches it over.
func (am AccountManager) keepsPausedGoogleOAuth() bool {
	return am.pausedGoogleOAuthAccount() && strings.TrimSpace(am.passInput.Value()) == ""
}

func (am AccountManager) googleOAuthDisabled() bool {
	return am.provider == "Gmail" && am.oauthCfg.GoogleDisabled
}

// oauthClientID returns the app-level client ID for the current provider, and
// whether one is configured (official builds bundle both providers' defaults).
func (am AccountManager) oauthClientID() (string, bool) {
	switch am.provider {
	case "Gmail":
		return am.oauthCfg.GoogleClientID, am.oauthCfg.GoogleClientID != ""
	case "Outlook":
		return am.oauthCfg.MSClientID, am.oauthCfg.MSClientID != ""
	default:
		return "", false
	}
}

// defaultUseOAuth picks the Auth-method default for a fresh account or a
// provider change. Existing accounts keep their explicitly saved auth method.
func (am AccountManager) defaultUseOAuth() bool {
	return am.provider == "Gmail" || (am.provider == "Outlook" && am.oauthCfg.MSClientID != "")
}

// oauthDeviceCapable reports whether the current provider+client can use the
// device-code flow. Microsoft forbids it for the bundled Thunderbird client, so
// that path goes straight to paste-back.
func (am AccountManager) oauthDeviceCapable() bool {
	if am.provider == "Outlook" {
		return am.oauthCfg.MSClientID != config.ThunderbirdMSClientID
	}
	return false
}

func oauthVendor(provider string) string {
	if provider == "Outlook" {
		return "Microsoft"
	}
	return "Google"
}

func forgetOAuthToken(provider, account string) {
	if provider == "Outlook" {
		auth.ForgetMSToken(account)
		return
	}
	auth.ForgetGoogleToken(account)
}

// startOAuthSignIn kicks off a sign-in for the current provider. Device-capable
// clients request a short code and poll; otherwise (or on a device-code
// rejection) updateForm falls back to startAuthCodeFlow.
func (am AccountManager) startOAuthSignIn() (AccountManager, tea.Cmd, bool) {
	clientID, ok := am.oauthClientID()
	if !ok || (am.provider == "Gmail" && am.oauthCfg.GoogleClientSecret == "") {
		am.statusMsg = "GOOGLE SIGN-IN UNAVAILABLE IN THIS BUILD — INSTALL A CONFIGURED RELEASE OR USE APP PASSWORD"
		return am, nil, false
	}
	if am.provider == "Gmail" {
		return am.startGoogleBrowserSignIn()
	}
	am.cancelOAuth() // drop any previous attempt
	am.statusMsg = ""
	if !am.oauthDeviceCapable() {
		return am.startAuthCodeFlow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	am.oauthCtx = ctx
	am.oauthCancel = cancel
	am.oauthActive = true
	am.busy = true
	am.busyMsg = "REQUESTING SIGN-IN CODE..."
	return am, func() tea.Msg {
		da, err := auth.StartMSDeviceFlow(ctx, clientID)
		if err != nil {
			return DeviceCodeMsg{attempt: ctx, Err: err}
		}
		return DeviceCodeMsg{attempt: ctx, VerificationURL: da.VerificationURI, UserCode: da.UserCode, da: da}
	}, false
}

// pollDeviceTokenCmd polls the current provider's token endpoint until the user
// approves the device code.
func (am AccountManager) pollDeviceTokenCmd(da *oauth2.DeviceAuthResponse) tea.Cmd {
	ctx := am.oauthCtx
	attempt := ctx
	clientID, _ := am.oauthClientID()
	return applyBackgroundPolicy(am.backgroundPolicy, func() tea.Msg {
		tok, err := auth.PollMSDeviceToken(ctx, clientID, da)
		if err != nil {
			return OAuth2DoneMsg{attempt: attempt, Err: err}
		}
		return OAuth2DoneMsg{attempt: attempt, RefreshToken: tok.RefreshToken}
	})
}

// startAuthCodeFlow is the paste-back path: build the consent URL (copied to the
// clipboard), the user approves and lands on an unreachable localhost page, then
// pastes that URL (or the bare code) into the Code field.
func (am AccountManager) startAuthCodeFlow() (AccountManager, tea.Cmd, bool) {
	am.cancelOAuth()
	am.oauthCtx, am.oauthCancel = context.WithCancel(context.Background())
	var expiry tea.Cmd
	if am.provider == "Gmail" {
		am.oauthCancel()
		am.oauthCtx, am.oauthCancel = context.WithTimeout(context.Background(), auth.GoogleSignInTimeout)
		attempt := am.oauthCtx
		expiry = func() tea.Msg {
			<-attempt.Done()
			return googleSignInExpiredMsg{attempt: attempt}
		}
	}
	clientID, _ := am.oauthClientID()
	if am.provider == "Outlook" {
		f := auth.NewMSAuthCodeFlow(clientID)
		am.oauthFlow, am.oauthFlowURL = f, f.AuthURL
	} else {
		f := auth.NewGoogleAuthCodeFlow(am.oauthCfg.GoogleClientID, am.oauthCfg.GoogleClientSecret)
		am.oauthFlow, am.oauthFlowURL = f, f.AuthURL
	}
	am.oauthActive = true
	am.oauthAwaitingCode = true
	am.busy = false
	am.busyMsg = ""
	am.oauthCodeInput.Reset()
	am.focusField(amFieldOAuthCode)
	am.oauthURLCopied = clipboardCopy(am.oauthFlowURL) == nil
	if am.oauthURLCopied {
		am.statusMsg = "SIGN-IN URL COPIED TO CLIPBOARD — SEE THE STEPS BELOW"
	} else {
		am.statusMsg = "SIGN-IN URL SHOWN BELOW — SEE THE STEPS"
	}
	return am, expiry, false
}

// submitOAuthCode exchanges the pasted authorization code (or redirect URL) for
// tokens.
func (am AccountManager) submitOAuthCode() (AccountManager, tea.Cmd, bool) {
	pasted := strings.TrimSpace(am.oauthCodeInput.Value())
	if pasted == "" {
		am.statusMsg = "PASTE THE CODE OR REDIRECT URL FROM THE BROWSER FIRST"
		return am, nil, false
	}
	if am.oauthBrowserFlow != nil {
		if err := am.oauthBrowserFlow.Submit(pasted); err != nil {
			am.statusMsg = "INVALID OR EXPIRED SIGN-IN CODE — PASTE THE CURRENT REDIRECT URL OR PRESS CTRL+O"
			return am, nil, false
		}
		am.busy = true
		am.busyMsg = "FINISHING GOOGLE SIGN-IN..."
		am.statusMsg = ""
		// The browser flow's existing Wait command owns the token exchange.
		return am, nil, false
	}
	if am.oauthFlow == nil {
		am.statusMsg = "SIGN-IN EXPIRED — PRESS CTRL+O TO START AGAIN"
		return am, nil, false
	}
	am.busy = true
	am.busyMsg = "EXCHANGING SIGN-IN CODE..."
	am.statusMsg = ""
	flow := am.oauthFlow
	attempt := am.oauthCtx
	return am, func() tea.Msg {
		ctx, cancel := context.WithTimeout(attempt, 30*time.Second)
		defer cancel()
		tok, err := flow.Exchange(ctx, pasted)
		if err != nil {
			return OAuth2DoneMsg{attempt: attempt, Err: err}
		}
		return OAuth2DoneMsg{attempt: attempt, RefreshToken: tok.RefreshToken}
	}, false
}

// cancelOAuth stops any in-flight sign-in (either flow) and clears its state;
// safe to call when no flow is active.
func (am *AccountManager) cancelOAuth() {
	if am.oauthBrowserFlow != nil {
		am.oauthBrowserFlow.Close()
		am.oauthBrowserFlow = nil
	}
	if am.oauthCancel != nil {
		am.oauthCancel()
	}
	am.oauthCtx = nil
	am.oauthCancel = nil
	am.oauthActive = false
	am.oauthAwaitingCode = false
	am.oauthFlow = nil
	am.oauthFlowURL = ""
	am.oauthURLCopied = false
	am.oauthCodeInput.Reset()
	am.busy = false
	am.busyMsg = ""
}

// formNavMatches treats the vim navigation runes (j/k on Up/Down) as navigation
// only while a non-text row is focused. While a text input is focused only the
// arrow keys navigate — typing "imap.gmail.com" must insert the runes, not jump
// fields.
func (am AccountManager) formNavMatches(km tea.KeyMsg, b key.Binding) bool {
	if km.Type == tea.KeyRunes && am.focusedIsTextInput() {
		return false
	}
	return keyMatches(km, b)
}

// focusedIsTextInput reports whether the focused form row is a free-text input
// (as opposed to a picker/toggle/button row).
// signatureCursorCanMove reports whether the signature box still has a line to
// move to in that direction, so up and down stay inside it until its edges.
func (am AccountManager) signatureCursorCanMove(delta int) bool {
	if am.focusedField != amFieldSignature {
		return false
	}
	if delta < 0 {
		return am.sigArea.Line() > 0
	}
	return am.sigArea.Line() < am.sigArea.LineCount()-1
}

func (am AccountManager) focusedIsTextInput() bool {
	switch am.focusedField {
	case amFieldProvider, amFieldColor, amFieldAuthMethod, amFieldIMAPTLS, amFieldSMTPTLS, amFieldOAuthSignIn, amFieldIdentities, amFieldFormat:
		return false
	}
	return true
}

// parseSyncMinutes reads the refresh field, reporting whether the text was a
// value the user could have meant. The port fields above can quietly fall back
// to a default because a bad port fails loudly on connect, but sync_minutes
// cannot: every out-of-range string parses to 0, which now means push rather
// than off, so a typo would silently opt an account into a persistent
// connection. An empty field is the exception — that is a new account taking
// the push default, not a mistake.
const (
	defaultIMAPPort = 993
	defaultSMTPPort = 587
)

// parsePort reads a port field. An empty field takes the standard port — a new
// account accepting the default — but text that is not a number has to fail
// instead of falling back to it, the way "abc" used to become 993: the form
// looked accepted and the account then connected somewhere nobody asked for.
// Range is checked separately, against the built config.
func parsePort(raw string, def int) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// portFieldValue renders a stored port back into its field. A zero means the
// config never set one, so the field shows empty and its placeholder offers
// the default, rather than a literal "0" that validation would then reject.
func portFieldValue(port int) string {
	if port == 0 {
		return ""
	}
	return strconv.Itoa(port)
}

// hostFormatError rejects what people paste into a host field instead of a
// hostname — a URL copied from webmail docs, a host:port pair, an address.
// Each one dials as an opaque connection failure, so the form names it.
func hostFormatError(label, host string) string {
	bracketedIPv6 := strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]")
	switch {
	case strings.Contains(host, "://"):
		return label + " IS A HOSTNAME, NOT A URL"
	case strings.ContainsAny(host, " \t"):
		return label + " CANNOT CONTAIN SPACES"
	case strings.ContainsAny(host, `/\`):
		return label + " IS A HOSTNAME, NOT A PATH"
	case strings.Contains(host, "@"):
		return label + " IS A HOSTNAME, NOT AN EMAIL ADDRESS"
	case strings.Contains(host, ":") && !bracketedIPv6:
		return label + " TAKES NO PORT — USE THE PORT FIELD"
	}
	return ""
}

// isEmailAddress reports whether s parses as one RFC 5322 address, with or
// without a display name. It is the single address test the form uses, so the
// From row, the preset providers' Email row, and the sender fallback all agree
// on what counts.
func isEmailAddress(s string) bool {
	_, err := mail.ParseAddress(s)
	return err == nil
}

// hashForAtError catches an address typed with "#" where "@" belongs —
// info#example.com. On a Nordic layout "@" is AltGr+2 and "#" is Shift+3, so
// it is an easy slip, and nothing downstream can recover from it: "#" is
// ordinary local-part text, so the value stays a syntactically fine string
// that no server can route. It fires only when there is no "@" anywhere and
// what follows the "#" is domain-shaped, which leaves logins that genuinely
// contain one (user#tag@host, or an internal "svc#prod") alone.
func hashForAtError(label, value string) string {
	if strings.Contains(value, "@") {
		return ""
	}
	hash := strings.LastIndex(value, "#")
	if hash < 0 || hash == 0 || hash == len(value)-1 {
		return ""
	}
	if !strings.Contains(value[hash+1:], ".") {
		return ""
	}
	return label + " HAS # WHERE @ BELONGS"
}

// userFieldLabel is what the form prints beside the login row, and what
// validation (uppercased) calls it, so a failure names the row the reader is
// looking at. A preset's login is the address; a Custom host may issue a bare
// login instead, but an address is what server discovery reads.
func userFieldLabel(provider string) string {
	if _, ok := providerPresets[provider]; ok {
		return "Email"
	}
	return "Email / login"
}

func parseSyncMinutes(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < -1 {
		return 0, false
	}
	return n, true
}

// formFailure is a rejected value and the row it came from, so the form can
// mark the field as well as print the reason. A zero msg means "no failure";
// the zero amField is a real row, so it cannot carry that meaning itself.
type formFailure struct {
	field amField
	msg   string
}

func fail(field amField, msg string) formFailure { return formFailure{field: field, msg: msg} }

func (f formFailure) ok() bool { return f.msg == "" }

// validateForm checks the raw form text that buildCfg has to collapse into
// typed fields, then defers to the connection-level checks.
func (am AccountManager) validateForm(acfg config.AccountConfig) formFailure {
	if path := strings.TrimSpace(am.sigHTMLInput.Value()); path != "" {
		if err := mailapp.CheckSignatureHTMLFile(path); err != nil {
			return fail(amFieldSignatureHTML, "HTML SIGNATURE: "+strings.ToUpper(mailapp.SignatureHTMLReason(err)))
		}
	}
	for _, entry := range []struct {
		raw   string
		field amField
		label string
	}{
		{am.aliasesInput.Value(), amFieldAliases, "EMAIL ALIAS"},
	} {
		if strings.TrimSpace(entry.raw) != "" {
			addresses, err := mail.ParseAddressList(entry.raw)
			if err != nil || len(addresses) == 0 {
				return fail(entry.field, entry.label+" MUST BE COMMA-SEPARATED EMAIL ADDRESSES")
			}
			for _, address := range addresses {
				if !strings.Contains(address.Address, "@") {
					return fail(entry.field, entry.label+" NEED A VALID EMAIL ADDRESS")
				}
			}
		}
	}
	// Identities are re-checked here as well as in their editor: the From or
	// the aliases may have changed since, and a hand-edited config can hold an
	// identity the editor never saw.
	for i, identity := range am.identities {
		if _, msg := am.identityProblem(identity, i, am.identities); msg != "" {
			return fail(amFieldIdentities, fmt.Sprintf("IDENTITY %d: %s", i+1, msg))
		}
	}
	if _, ok := parsePort(am.imapPortInput.Value(), defaultIMAPPort); !ok {
		return fail(amFieldIMAPPort, "IMAP PORT MUST BE A NUMBER")
	}
	if _, ok := parsePort(am.smtpPortInput.Value(), defaultSMTPPort); !ok {
		return fail(amFieldSMTPPort, "SMTP PORT MUST BE A NUMBER")
	}
	if _, ok := parseSyncMinutes(am.syncInput.Value()); !ok {
		return fail(amFieldSyncInterval, "REFRESH MUST BE -1 (MANUAL), 0 (PUSH), OR MINUTES")
	}
	f := validateAccountForConnect(acfg)
	if f.field == amFieldAuthMethod && am.googleOAuthDisabled() {
		// The Auth row and Ctrl+O are hidden while Google OAuth is paused.
		return fail(amFieldPass, "ENTER A GOOGLE APP PASSWORD")
	}
	return f
}

// duplicateNameWarning reports a display name another account already uses.
// It is a warning, not a validation failure: accounts are identified by their
// stable ID, so a shared name is now only confusing to read, never destructive.
func (am AccountManager) duplicateNameWarning(acfg config.AccountConfig) string {
	name := strings.TrimSpace(acfg.Name)
	if name == "" {
		return ""
	}
	for _, other := range am.configs {
		if other.ID != acfg.ID && strings.EqualFold(strings.TrimSpace(other.Name), name) {
			return "NOTE: ANOTHER ACCOUNT IS ALSO NAMED " + strings.ToUpper(name)
		}
	}
	return ""
}

func validateAccountForConnect(acfg config.AccountConfig) formFailure {
	if acfg.Name == "" {
		return fail(amFieldName, "NAME IS REQUIRED")
	}
	if acfg.IMAPHost == "" {
		return fail(amFieldIMAPHost, "IMAP HOST IS REQUIRED")
	}
	if status := hostFormatError("IMAP HOST", acfg.IMAPHost); status != "" {
		return fail(amFieldIMAPHost, status)
	}
	if acfg.IMAPLoginExposed() {
		return fail(amFieldIMAPTLS, "TURN ON IMAP TLS (USUALLY PORT 993): WITHOUT IT YOUR PASSWORD IS SENT UNENCRYPTED")
	}
	if acfg.SMTPHost == "" {
		return fail(amFieldSMTPHost, "SMTP HOST IS REQUIRED")
	}
	if status := hostFormatError("SMTP HOST", acfg.SMTPHost); status != "" {
		return fail(amFieldSMTPHost, status)
	}
	userLabel := strings.ToUpper(userFieldLabel(acfg.Provider))
	if acfg.User == "" {
		return fail(amFieldUser, userLabel+" IS REQUIRED")
	}
	// Checked for every provider: a Custom login is otherwise free-form, but
	// "#" for "@" is a typo under any of them.
	if status := hashForAtError(userLabel, acfg.User); status != "" {
		return fail(amFieldUser, status)
	}
	// The preset providers authenticate with the full address; a bare login is
	// rejected at sign-in, so catch it here. Custom stays free-form beyond the
	// typo check — plenty of hosts issue logins that are not addresses at all.
	if _, preset := providerPresets[acfg.Provider]; preset && !isEmailAddress(acfg.User) {
		return fail(amFieldUser, "EMAIL MUST BE A FULL ADDRESS, LIKE YOU@EXAMPLE.COM")
	}
	if acfg.IMAPPort < 1 || acfg.IMAPPort > 65535 {
		return fail(amFieldIMAPPort, "IMAP PORT MUST BE 1-65535")
	}
	if acfg.SMTPPort < 1 || acfg.SMTPPort > 65535 {
		return fail(amFieldSMTPPort, "SMTP PORT MUST BE 1-65535")
	}
	if (acfg.Provider == "Gmail" || acfg.Provider == "Outlook") && acfg.Password == "" && acfg.PasswordCommand == "" && acfg.RefreshToken == "" {
		// The Auth row, not one of the two credentials under it: either an app
		// password or a completed sign-in satisfies this.
		return fail(amFieldAuthMethod, "SIGN IN WITH "+strings.ToUpper(oauthVendor(acfg.Provider))+" (CTRL+O) OR ENTER AN APP PASSWORD")
	}
	// A display name with no address ("Alice") is not a From at all, and SMTP
	// only discovers that at send time, by which point the value is baked into
	// a queued message — so the form has to be where it fails. Blank is the
	// one way out, and only when the login can stand in for it.
	if from := strings.TrimSpace(acfg.From); from != "" {
		if status := hashForAtError("FROM", from); status != "" {
			return fail(amFieldFrom, status)
		}
		if !isEmailAddress(from) {
			return fail(amFieldFrom, "FROM NEEDS AN EMAIL ADDRESS, LIKE NAME <YOU@EXAMPLE.COM>")
		}
	} else if !isEmailAddress(acfg.User) {
		// A blank From sends as the login: smtp.senderAddress falls back to
		// cfg.User and cleanEmail passes a bare token straight through, so
		// nothing downstream rejects it — the server does, after the message
		// is queued. Logins that are not addresses are ordinary (cPanel's
		// "alice+example.com", an Exchange "DOMAIN\alice", a bare ISP login),
		// and those accounts have nothing sendable to fall back to.
		return fail(amFieldFrom, "FROM ADDRESS IS REQUIRED WHEN THE LOGIN IS NOT AN ADDRESS")
	}
	return formFailure{}
}

func (am AccountManager) updateConfirmDelete(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, nil, false
	}
	switch {
	case keyMatches(km, keys.Yes), keyMatches(km, keys.Confirm):
		if acc := am.selectedAccount(); acc != nil {
			am.busy = true
			am.busyMsg = "DELETING..."
			return am, deleteAccountCmd(acc.ID, acc.ConfigID, acc.Name), false
		}
		am.mode = amList
	case keyMatches(km, keys.No), keyMatches(km, keys.Cancel):
		am.mode = amList
	}
	return am, nil, false
}

func (am *AccountManager) advanceField(delta int) {
	next := int(am.focusedField) + delta
	if next < 0 || next >= int(amFieldCount) {
		return // don't wrap — stay on current field
	}
	// Skip hidden per-provider fields (IMAP/SMTP) when a preset is active.
	if am.provider != "Custom" {
		f := amField(next)
		for f >= amFieldIMAPHost && f <= amFieldSMTPTLS {
			next += delta
			if next < 0 || next >= int(amFieldCount) {
				return
			}
			f = amField(next)
		}
	}
	// The Auth-method selector and its OAuth sub-rows only exist for a provider
	// that supports OAuth (Gmail, Outlook); within that, the password row and
	// the OAuth rows are mutually exclusive per the selector, and the paste-back
	// Code row shows only while a sign-in awaits its code.
	oauthMode := am.providerSupportsOAuth() && am.useOAuth
	for {
		f := amField(next)
		skip := (f == amFieldAuthMethod && !am.providerSupportsOAuth()) ||
			(f == amFieldPass && oauthMode) ||
			(f == amFieldPassCmd && oauthMode) ||
			(f == amFieldOAuthSignIn && !oauthMode) ||
			(f == amFieldOAuthCode && (!oauthMode || !am.oauthAwaitingCode))
		if skip {
			next += delta
			if next < 0 || next >= int(amFieldCount) {
				return
			}
			continue
		}
		break
	}
	am.focusField(amField(next))
}

func (am *AccountManager) resetForm() {
	am.editConfigID = ""
	am.discoveredFor = ""
	am.discoveredResult = autodiscover.Result{}
	am.discoveredFrom = false
	am.provider = "Custom"
	am.colorIdx = 0
	am.formatIdx = 0
	am.nameInput.Reset()
	am.imapHostInput.Reset()
	am.imapPortInput.SetValue("993")
	am.imapTLS = true
	am.smtpHostInput.Reset()
	am.smtpPortInput.SetValue("587")
	am.smtpTLS = true
	am.userInput.Reset()
	am.smtpUserInput.Reset()
	am.smtpPassInput.Reset()
	am.passInput.Reset()
	am.passCmdInput.Reset()
	am.smtpPassCmdInput.Reset()
	am.fromInput.Reset()
	am.aliasesInput.Reset()
	am.identities = nil
	am.identityCursor = 0
	am.sigArea.Reset()
	am.sigHTMLInput.Reset()
	am.embedSignatureImages = false
	am.syncInput.SetValue("0")
	am.cancelOAuth()
	am.oauthSignedIn = false
	am.oauthRefreshToken = ""
	am.origProvider = ""
	am.origAuthMethod = ""
	am.origRefreshToken = ""
	am.unencryptedIMAPHost = ""
	// resetForm sets provider to Custom, which has no OAuth path; the provider
	// cycle and populateFormFrom set the real default afterwards.
	am.useOAuth = am.defaultUseOAuth()
	am.statusMsg = ""
	am.busy = false
	am.busyMsg = ""
	am.clearInvalidField()
}

func (am AccountManager) View(width, height int, styles Styles) string {
	chrome := newManagerChrome(width, styles.Theme, styles.PlainUI)
	switch am.mode {
	case amAdd, amEdit:
		return am.viewForm(width, height, chrome)
	case amConfirmDelete:
		return am.viewConfirmDelete(width, chrome)
	case amPickSigHTML:
		return am.sigPicker.view(width, height, chrome, am.renderStatusBar(width, chrome),
			"enter", "open/choose", "←", "parent", "esc", "back")
	case amIdentities:
		return am.viewIdentities(width, height, chrome)
	case amIdentityEdit:
		return am.viewIdentityEdit(width, height, chrome)
	case amIdentityConfirmDelete:
		return am.viewIdentityConfirmDelete(width, chrome)
	default:
		return am.viewList(width, height, chrome, styles)
	}
}

// softTitle names the account manager's current mode for the soft-panel border.
func (am AccountManager) softTitle() string {
	switch am.mode {
	case amAdd:
		return "add account"
	case amEdit:
		return "edit account"
	case amConfirmDelete:
		return "delete account?"
	case amPickSigHTML:
		return "html signature file"
	case amIdentities:
		return "sending identities"
	case amIdentityEdit:
		if am.identityEditIndex < 0 {
			return "add identity"
		}
		return "edit identity"
	case amIdentityConfirmDelete:
		return "delete identity?"
	default:
		return "accounts"
	}
}

func (am AccountManager) viewList(width, height int, chrome managerChrome, styles Styles) string {
	mailboxCounts := make(map[int64]int, len(am.accounts))
	for _, mb := range am.mailboxes {
		mailboxCounts[mb.AccountID]++
	}
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	rows := []string{blank}
	selectedLine := 0
	for i, acc := range am.accounts {
		selected := i == am.cursor
		if selected {
			selectedLine = viewLineCount(rows)
		}
		// Join on the stable config ID, never on the display name: two
		// accounts may share a name, and pairing by name showed each of them
		// the other's servers.
		acfg, _ := am.configForAccount(acc)
		isDefault := acfg.ID != "" && acfg.ID == am.defaultConfigID
		rows = append(rows, listRowHit(i, am.cursor, am.renderAccountCard(width, acc, selected, chrome, styles, mailboxCounts[acc.ID], acfg, isDefault)), blank)
	}

	if len(am.accounts) == 0 {
		rows = append(rows, lipgloss.NewStyle().
			Background(chrome.baseBg).
			Foreground(chrome.muted).
			Width(width).
			Padding(1, 2).
			Render("No accounts. Press a to add one."))
	}

	bodyH := max(1, height-2)
	// Scroll so the selected card stays on screen. Centre on its middle line
	// so all three of its lines show, not just the name.
	lines := strings.Split(strings.Join(rows, "\n"), "\n")
	offset := settingsScrollOffset(len(lines), selectedLine+1, bodyH)
	end := min(len(lines), offset+bodyH)
	body := clampView(
		lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(
			strings.Join(lines[offset:end], "\n"),
		),
		width, bodyH, chrome.baseBg,
	)

	statusLine := am.renderStatusBar(width, chrome)

	var actionPairs []string
	if len(am.accounts) > 0 {
		// renderSoftHints lowercases keys, so spell the shifted pair out rather
		// than passing "J/K", which would render as a misleading "j/k".
		actionPairs = []string{"a", "add", "e", "edit", "d", "delete", "shift+j/k", "move", "space", "default", "esc", "close"}
	} else {
		actionPairs = []string{"a", "add", "esc", "close"}
	}
	actions := renderSoftHints(width, chrome, actionPairs...)

	parts := []string{body}
	if statusLine != "" {
		parts = append(parts, statusLine)
	}
	parts = append(parts, actions)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (am AccountManager) renderAccountCard(width int, acc db.Account, selected bool, chrome managerChrome, styles Styles, mailboxCount int, acfg config.AccountConfig, isDefault bool) string {
	name := acc.Name
	if name == "" {
		name = fmt.Sprintf("Account %d", acc.ID)
	}
	email := acfg.User
	if email == "" {
		email = "not configured"
	}
	imapServer := compactServer(acfg.IMAPHost, acfg.IMAPPort, acfg.IMAPTLS, "TLS")
	smtpServer := compactServer(acfg.SMTPHost, acfg.SMTPPort, acfg.SMTPTLS, "STARTTLS")
	status := fmt.Sprintf("%d mailboxes", mailboxCount)
	if mailboxCount == 1 {
		status = "1 mailbox"
	}

	bg := chrome.baseBg
	nameFg := chrome.text
	serverFg := chrome.muted
	emailFg := chrome.muted
	if selected {
		bg = chrome.surfaceBg
		emailFg = chrome.text
	}
	gutter := lipgloss.NewStyle().Background(bg).Width(2).Render("")
	rail := func() string { return gutter + softRail(chrome, selected, bg) }

	dot := ""
	if acc.Color != "" {
		dotGlyph := "●"
		if chrome.plainUI {
			dotGlyph = "*"
		}
		dot = lipgloss.NewStyle().Background(bg).Render(" ") +
			lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(acc.Color)).Render(dotGlyph)
	}
	// The default sender is the one thing you scan this list for, so it gets a
	// bold accent star and the word spelled out, not a glyph you have to know.
	star := ""
	if isDefault {
		glyph := "★ [default]"
		if chrome.plainUI {
			glyph = "* [default]"
		}
		star = lipgloss.NewStyle().Background(bg).Render(" ") +
			lipgloss.NewStyle().Background(bg).Foreground(chrome.accent).Bold(true).Render(glyph)
	}
	nameCell := lipgloss.NewStyle().Background(bg).Foreground(nameFg).Bold(true).Render(name) + star + dot
	emailCell := lipgloss.NewStyle().Background(bg).Foreground(emailFg).Render(email)
	nameLine := rail() + nameCell
	gap := width - lipgloss.Width(nameLine) - lipgloss.Width(emailCell) - 2
	if gap >= 1 {
		nameLine += lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gap)) + emailCell
	}

	servers := imapServer
	if smtpServer != "" && smtpServer != "not configured" {
		sep := " · "
		if chrome.plainUI {
			sep = " | "
		}
		servers += sep + smtpServer
	}
	serverLine := rail() + lipgloss.NewStyle().Background(bg).Foreground(serverFg).Render(truncate(servers, max(1, width-6)))
	statusLine := rail() + lipgloss.NewStyle().Background(bg).Foreground(chrome.successFg).Render(status)

	rows := []string{
		padStyled(nameLine, width, bg),
		padStyled(serverLine, width, bg),
		padStyled(statusLine, width, bg),
	}
	return clampView(strings.Join(rows, "\n"), width, len(rows), bg)
}

func compactServer(host string, port int, tls bool, tlsLabel string) string {
	if host == "" {
		return "not configured"
	}
	if port > 0 {
		host = fmt.Sprintf("%s:%d", host, port)
	}
	if tls {
		host += "  " + tlsLabel + " on"
	}
	return host
}

// accountFormFieldWidth is the width of the input column in the account form
// and identity editor, for a manager of the given width.
func accountFormFieldWidth(width int) int {
	return max(12, width-20)
}

// SetWidth tells the single-line fields how wide they render. The bubbles
// input only scrolls its text window (keeping the cursor visible) while
// handling edits, using its own Width, so the stored inputs need it up front;
// the render-time copy alone cannot scroll.
func (am *AccountManager) SetWidth(width int) {
	textW := max(1, accountFormFieldWidth(width)-1) // the cursor cell at the end of the text
	for _, in := range []*textinput.Model{
		&am.nameInput, &am.imapHostInput, &am.imapPortInput, &am.smtpHostInput, &am.smtpPortInput,
		&am.userInput, &am.smtpUserInput, &am.smtpPassInput, &am.passInput,
		&am.passCmdInput, &am.smtpPassCmdInput, &am.fromInput, &am.aliasesInput, &am.syncInput,
		&am.sigHTMLInput, &am.idFromInput, &am.idSigHTMLInput,
	} {
		if in.Width == textW {
			continue
		}
		in.Width = textW
		in.SetCursor(in.Position())
	}
}

func (am AccountManager) viewForm(width, height int, chrome managerChrome) string {
	fieldW := accountFormFieldWidth(width)
	labelW := max(10, width-fieldW-2)
	rail := func(focused bool) string { return softRail(chrome, focused, chrome.baseBg) }
	row := func(label string, ti textinput.Model, field amField) string {
		return formInputRow(chrome, labelW, fieldW, label, ti, am.focusedField == field, am.fieldLabelFg(field, chrome))
	}
	labelCell := func(label string, field amField) string {
		focused := am.focusedField == field
		labelFg := am.fieldLabelFg(field, chrome)
		return rail(focused) + lipgloss.NewStyle().Background(chrome.baseBg).Foreground(labelFg).Width(max(1, labelW-2)).Padding(0, 1).Render(label)
	}
	tlsRow := func(label string, on bool, field amField) string {
		focused := am.focusedField == field
		right := lipgloss.NewStyle().Background(chrome.baseBg).Render(" ") + renderSoftToggle(on, focused, chrome)
		return padStyled(labelCell(label, field)+right, width, chrome.baseBg)
	}

	pickerVal := func(value, swatch string, focused bool) string {
		valueFg := chrome.muted
		chevronFg := chrome.muted
		if focused {
			valueFg = chrome.text
			chevronFg = chrome.accent
		}
		val := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(valueFg).Render(value) + swatch +
			lipgloss.NewStyle().Background(chrome.baseBg).Render("  ") +
			lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chevronFg).Bold(focused).Render(chrome.softChevrons())
		return val
	}

	providerRow := func(field amField) string {
		focused := am.focusedField == field
		idx := 0
		for i, p := range providerList {
			if p == am.provider {
				idx = i
				break
			}
		}
		return padStyled(labelCell("Provider", field)+pickerVal(providerList[idx], "", focused), width, chrome.baseBg)
	}

	colorRow := func(field amField) string {
		focused := am.focusedField == field
		c := accountColorList[am.colorIdx]
		swatch := ""
		if c.Hex != "" {
			dotGlyph := " ●"
			if chrome.plainUI {
				dotGlyph = " *"
			}
			swatch = lipgloss.NewStyle().
				Background(chrome.baseBg).
				Foreground(lipgloss.Color(c.Hex)).
				Render(dotGlyph)
		}
		return padStyled(labelCell("Color", field)+pickerVal(c.Name, swatch, focused), width, chrome.baseBg)
	}

	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	rows := []string{blank}
	anchors := make(map[amField]int)
	addLine := func(line string) {
		rows = append(rows, line)
	}
	addBlank := func() {
		addLine(blank)
	}
	addControl := func(field amField, line string) {
		anchors[field] = viewLineCount(rows)
		addLine(markHit(accountHitField+strconv.Itoa(int(field)), line))
	}
	addSection := func(title string) {
		if len(rows) > 1 {
			addBlank()
		}
		heading := rail(false) + lipgloss.NewStyle().
			Background(chrome.baseBg).
			Foreground(chrome.accent).
			Bold(true).
			Padding(0, 1).
			Render(title)
		addLine(padStyled(heading, width, chrome.baseBg))
	}

	addSection("Account")
	addControl(amFieldUser, row(userFieldLabel(am.provider), am.userInput, amFieldUser))
	addControl(amFieldProvider, providerRow(amFieldProvider))
	addBlank()
	addControl(amFieldName, row("Name", am.nameInput, amFieldName))
	addControl(amFieldColor, colorRow(amFieldColor))
	if am.provider == "Custom" {
		addSection("Incoming mail")
		addControl(amFieldIMAPHost, row("IMAP Host", am.imapHostInput, amFieldIMAPHost))
		addControl(amFieldIMAPPort, row("IMAP Port", am.imapPortInput, amFieldIMAPPort))
		addControl(amFieldIMAPTLS, tlsRow("IMAP TLS", am.imapTLS, amFieldIMAPTLS))
		addSection("Outgoing mail")
		addControl(amFieldSMTPHost, row("SMTP Host", am.smtpHostInput, amFieldSMTPHost))
		addControl(amFieldSMTPPort, row("SMTP Port", am.smtpPortInput, amFieldSMTPPort))
		addControl(amFieldSMTPTLS, tlsRow("SMTP TLS", am.smtpTLS, amFieldSMTPTLS))
	}
	passInput := am.passInput
	if preset, ok := providerPresets[am.provider]; ok {
		passInput.Placeholder = preset.PassHint
	}
	// A continuation line under a field, aligned to the field column. It stays
	// muted until its related field or control group receives focus.
	addHint := func(hint string, focused bool) {
		hintFg := chrome.muted
		if focused {
			hintFg = chrome.text
		}
		hintLeft := lipgloss.NewStyle().Background(chrome.baseBg).Width(max(1, labelW)).Render("")
		hintRight := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(hintFg).Faint(!focused).Width(max(1, fieldW-2)).Padding(0, 1).Render(hint)
		addLine(lipgloss.JoinHorizontal(lipgloss.Left, hintLeft, hintRight))
	}

	// The Password cmd row follows the Password row wherever it appears.
	passCmdRows := func() {
		cmdSet := strings.TrimSpace(am.passCmdInput.Value()) != ""
		if cmdSet {
			addHint("Not used: the command below supplies the password", am.focusedField == amFieldPass)
		}
		addControl(amFieldPassCmd, row("Password cmd", am.passCmdInput, amFieldPassCmd))
		if am.focusedField == amFieldPassCmd {
			addHint("Prints the password (e.g. from pass); never saved", true)
		}
	}

	addSection("Credentials")

	if !am.providerSupportsOAuth() {
		// Providers without an OAuth path: app password only.
		addControl(amFieldPass, row("Password", passInput, amFieldPass))
		passCmdRows()
		if am.pausedGoogleOAuthAccount() {
			addHint("This account uses Google sign-in, which is paused.", am.focusedField == amFieldPass)
			addHint("Enter a Google App Password to switch.", am.focusedField == amFieldPass)
		} else if am.googleOAuthDisabled() {
			addHint("Google OAuth is waiting for Google's approval.", am.focusedField == amFieldPass)
			addHint("Use a Google App Password instead.", am.focusedField == amFieldPass)
		}
	} else {
		vendor := oauthVendor(am.provider) // "Google" / "Microsoft"
		// A left/right selector chooses the auth method. The verbose guidance
		// only appears while the selector or its sub-controls are focused, so
		// the form stays quiet the rest of the time.
		methodVal := "App password"
		if am.useOAuth {
			methodVal = "OAuth · sign in with " + vendor
		}
		authRow := padStyled(
			labelCell("Auth", amFieldAuthMethod)+
				pickerVal(methodVal, "", am.focusedField == amFieldAuthMethod),
			width, chrome.baseBg)
		addControl(amFieldAuthMethod, authRow)
		addBlank()

		authFocused := am.focusedField == amFieldAuthMethod ||
			am.focusedField == amFieldPass ||
			am.focusedField == amFieldOAuthSignIn ||
			am.focusedField == amFieldOAuthCode

		if !am.useOAuth {
			addControl(amFieldPass, row("Password", passInput, amFieldPass))
			passCmdRows()
			if authFocused {
				if am.provider == "Outlook" {
					addHint("Outlook.com dropped password login.", true)
					addHint("Switch to OAuth with ‹ / ›.", true)
					addHint("A password works only for some M365 tenants.", true)
				} else {
					addHint("Gmail: use an App Password, not your login.", true)
					addHint("Create it under 2-Step Verification.", true)
					addHint("‹ / › switches to OAuth sign-in.", true)
				}
			}
		} else {
			signFg := chrome.text
			if am.focusedField == amFieldOAuthSignIn {
				signFg = chrome.accent
			}
			signVal := "[ Sign in with " + vendor + " ]  (ctrl+o)"
			switch {
			case am.oauthAwaitingCode:
				signVal = "… waiting for pasted code (esc cancels)"
			case am.oauthActive && am.provider == "Gmail":
				signVal = "… waiting for Google approval"
			case am.oauthSignedIn:
				signVal = "✓ signed in with " + vendor
				signFg = chrome.successFg
				if am.focusedField == amFieldOAuthSignIn {
					signVal += "  (enter re-links)"
				}
			}
			signRight := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(signFg).Width(max(1, fieldW-2)).Padding(0, 1).Render(signVal)
			addControl(amFieldOAuthSignIn, padStyled(labelCell("", amFieldOAuthSignIn)+signRight, width, chrome.baseBg))
			if am.oauthAwaitingCode {
				addControl(amFieldOAuthCode, row("Code", am.oauthCodeInput, amFieldOAuthCode))
			}
			if authFocused {
				switch {
				case am.oauthAwaitingCode:
					step1 := "1. Open the sign-in URL from your clipboard"
					if !am.oauthURLCopied {
						step1 = "1. Open the sign-in URL shown below"
					}
					addHint("Finish signing in from your browser:", true)
					addHint(step1, true)
					addHint("2. Sign in and approve access", true)
					addHint("3. Copy the URL it redirects you to", true)
					addHint("4. Paste that here and press enter", true)
					if am.provider == "Gmail" {
						addHint("A connection error on the redirect is OK for manual entry.", true)
					}
					if !am.oauthURLCopied || am.provider == "Gmail" {
						addHint("", true)
						addHint("Sign-in URL:", true)
						for _, ln := range hardWrapString(am.oauthFlowURL, max(8, fieldW-4)) {
							addHint(ln, true)
						}
					}
				case am.provider == "Outlook":
					addHint("Enter or ctrl+o starts browser sign-in.", true)
					addHint("You paste the result URL back.", true)
					addHint("Set TIDEMAIL_MS_CLIENT_ID for a device code.", true)
					addHint("‹ / › switches to an App Password.", true)
				default:
					addHint("Enter or ctrl+o opens Google in your browser.", true)
					addHint("Approve access, then return here and save with ctrl+s.", true)
					addHint("While signing in: ctrl+p for manual entry (SSH).", true)
					addHint("‹ / › switches to an App Password.", true)
				}
			}
		}
	}
	// sigRow is row()'s multi-line sibling: the label column repeats down the
	// left of the box so the field reads as one control rather than four rows.
	sigRow := func(label string, ta textarea.Model, field amField) string {
		return formTextareaRow(chrome, labelW, fieldW, label, ta, am.focusedField == field, am.fieldLabelFg(field, chrome))
	}

	addSection("Sending identity")
	addControl(amFieldFrom, row("From", am.fromInput, amFieldFrom))
	// The fallback the second hint describes only exists when the login is
	// itself an address; otherwise validation requires this field, so the hint
	// says that instead. An untouched login stays on the default wording.
	if user := strings.TrimSpace(am.userInput.Value()); user != "" && !isEmailAddress(user) {
		addHint("Required: the login is not an address", am.focusedField == amFieldFrom)
	} else {
		addHint("Blank sends as the username", am.focusedField == amFieldFrom)
	}
	addControl(amFieldAliases, row("Email Alias", am.aliasesInput, amFieldAliases))
	addHint("Comma-separated sending addresses", am.focusedField == amFieldAliases)
	identitiesFocused := am.focusedField == amFieldIdentities
	identitiesFg := chrome.text
	if identitiesFocused {
		identitiesFg = chrome.accent
	}
	identitiesVal := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(identitiesFg).Width(max(1, fieldW-2)).Padding(0, 1).Render(am.identitiesSummary())
	addControl(amFieldIdentities, padStyled(labelCell("Identities", amFieldIdentities)+identitiesVal, width, chrome.baseBg))
	addHint("From addresses with signatures of their own", identitiesFocused)
	format := mailFormats[am.formatIdx]
	addControl(amFieldFormat, padStyled(labelCell("Format", amFieldFormat)+pickerVal(format.Name, "", am.focusedField == amFieldFormat), width, chrome.baseBg))
	addHint(format.Hint, am.focusedField == amFieldFormat)
	addControl(amFieldSignature, sigRow("Signature", am.sigArea, amFieldSignature))
	for _, line := range strings.Split(ansi.Wrap("A ⁂ symbol will mark signature placement. The signature is inserted on send. Delete it to send without a signature.", max(8, fieldW-4), ""), "\n") {
		addHint(line, am.focusedField == amFieldSignature)
	}
	addControl(amFieldSignatureHTML, row("HTML Signature", am.sigHTMLInput, amFieldSignatureHTML))
	addHint("Optional .html file for the HTML part · alt+f browses", am.focusedField == amFieldSignatureHTML)
	addSection("Sync")
	addControl(amFieldSyncInterval, row("Refresh", am.syncInput, amFieldSyncInterval))
	addHint("0 = push (IMAP IDLE) · -1 = manual only", am.focusedField == amFieldSyncInterval)
	addHint("N = poll every N minutes", am.focusedField == amFieldSyncInterval)

	addSection("Advanced")
	addControl(amFieldSMTPUser, row("SMTP User", am.smtpUserInput, amFieldSMTPUser))
	addHint("Overrides the account's login for SMTP only; IMAP is unaffected", am.focusedField == amFieldSMTPUser)
	addHint("e.g. a delegated/shared mailbox where IMAP and SMTP logins differ", am.focusedField == amFieldSMTPUser)
	addControl(amFieldSMTPPass, row("SMTP Password", am.smtpPassInput, amFieldSMTPPass))
	addHint("Overrides the account's password for SMTP only; empty reuses it", am.focusedField == amFieldSMTPPass)
	addHint("A separate SMTP or app password · ignored with OAuth", am.focusedField == amFieldSMTPPass)
	if strings.TrimSpace(am.smtpPassCmdInput.Value()) != "" {
		addHint("Not used: the command below supplies the SMTP password", am.focusedField == amFieldSMTPPass)
	}
	addControl(amFieldSMTPPassCmd, row("SMTP Pass cmd", am.smtpPassCmdInput, amFieldSMTPPassCmd))
	if am.focusedField == amFieldSMTPPassCmd {
		addHint("Prints the SMTP password; never saved", true)
	}

	statusLine := am.renderStatusBar(width, chrome)
	if am.busyMsg != "" {
		statusLine = statusBand(width, chrome, chrome.pendingFg, am.redactSensitive(am.busyMsg))
	}

	bodyH := max(1, height-3)
	offset := 0
	if anchor, ok := anchors[am.focusedField]; ok {
		offset = settingsScrollOffset(viewLineCount(rows), anchor, bodyH)
	}
	end := min(len(rows), offset+bodyH)
	content := strings.Join(rows[offset:end], "\n")
	// A form shorter than the window keeps its spare rows below the status
	// line, so the message stays near the form and the keys stay at the bottom.
	contentH := min(bodyH, strings.Count(content, "\n")+1)
	body := clampView(
		lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(content),
		width, contentH, chrome.baseBg,
	)

	var actionPairs []string
	if !am.busy {
		actionPairs = []string{"↑↓", "move", "^s", "save", "^t", "test", "space", "toggle", "esc", "cancel"}
		if am.focusedField == amFieldPass && passprompt.Available() {
			actionPairs = append([]string{"alt+p", "dialog"}, actionPairs...)
		}
		if am.focusedField == amFieldIdentities {
			actionPairs = append([]string{"enter", "identities"}, actionPairs...)
		}
	}
	actions := renderSoftHints(width, chrome, actionPairs...)

	// Keep the spacer and status row even when there is no message. The
	// surrounding overlay is centered, so changing its height moves the form.
	statusSpacer := clampView("", width, 1, chrome.baseBg)
	parts := []string{body, statusSpacer}
	if statusLine == "" {
		statusLine = statusSpacer
	}
	parts = append(parts, statusLine)
	if spare := bodyH - contentH; spare > 0 {
		parts = append(parts, clampView("", width, spare, chrome.baseBg))
	}
	parts = append(parts, actions)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// formInputRow draws a labelled single-line field, as used by the account form
// and the identity editor.
func formInputRow(chrome managerChrome, labelW, fieldW int, label string, ti textinput.Model, focused bool, labelFg lipgloss.Color) string {
	bg := chrome.surfaceBg
	if focused {
		bg = chrome.fieldBg
	}
	ti.Prompt = ""
	ti.PromptStyle = lipgloss.NewStyle().Background(bg).Foreground(chrome.accent)
	ti.TextStyle = lipgloss.NewStyle().Background(bg).Foreground(chrome.text)
	ti.PlaceholderStyle = lipgloss.NewStyle().Background(bg).Foreground(chrome.muted)
	if focused {
		ti.Cursor.Style = lipgloss.NewStyle().Background(chrome.accent).Foreground(accentReadableOn(chrome.text, chrome.accent, 4.5))
	} else {
		_ = ti.Cursor.SetMode(cursor.CursorHide)
	}
	// Match SetWidth: the cursor cell after the text must fit inside the field.
	ti.Width = max(1, fieldW-1)
	left := softRail(chrome, focused, chrome.baseBg) + lipgloss.NewStyle().Background(chrome.baseBg).Foreground(labelFg).Width(max(1, labelW-2)).Padding(0, 1).Render(label)
	var fieldView string
	if focused {
		cursorTi := ti
		if cursorTi.Value() == "" {
			// bubbles' placeholderView pads to Width with unstyled spaces when
			// Width is set, leaking the terminal's default background. Leave
			// padding to our own Width(fieldW) wrap below, which styles it.
			cursorTi.Width = 0
		}
		fieldView = inputViewWithCursor(cursorTi, true)
	} else {
		val := ti.Value()
		if val == "" {
			fieldView = lipgloss.NewStyle().Background(bg).Foreground(chrome.muted).Render(ti.Placeholder)
		} else if ti.EchoMode == textinput.EchoPassword {
			fieldView = lipgloss.NewStyle().Background(bg).Foreground(chrome.text).Render(strings.Repeat("*", len([]rune(val))))
		} else {
			fieldView = lipgloss.NewStyle().Background(bg).Foreground(chrome.text).Render(val)
		}
	}
	right := lipgloss.NewStyle().Background(bg).Width(fieldW).Render(truncateStyled(fieldView, fieldW, bg))
	return lipgloss.JoinHorizontal(lipgloss.Left, left, right)
}

// formTextareaRow is formInputRow's multi-line sibling for signatures: the
// label column repeats down the left of the box so the field reads as one
// control rather than four rows.
func formTextareaRow(chrome managerChrome, labelW, fieldW int, label string, ta textarea.Model, focused bool, labelFg lipgloss.Color) string {
	bg := chrome.surfaceBg
	if focused {
		bg = chrome.fieldBg
	}
	style := func(base lipgloss.Style) lipgloss.Style { return base.Background(bg) }
	for _, st := range []*textarea.Style{&ta.FocusedStyle, &ta.BlurredStyle} {
		st.Base = style(lipgloss.NewStyle())
		st.Text = style(lipgloss.NewStyle()).Foreground(chrome.text)
		st.Placeholder = style(lipgloss.NewStyle()).Foreground(chrome.muted)
		st.CursorLine = style(lipgloss.NewStyle())
		st.EndOfBuffer = style(lipgloss.NewStyle()).Foreground(bg)
		st.Prompt = style(lipgloss.NewStyle())
	}
	// bubbles renders through a pointer to its own Focused/BlurredStyle, and
	// on this copy it still points at the original's unstyled fields;
	// Focus/Blur re-point it at the styles just set.
	if focused {
		_ = ta.Focus()
		ta.Cursor.Style = lipgloss.NewStyle().Background(chrome.accent).Foreground(accentReadableOn(chrome.text, chrome.accent, 4.5))
	} else {
		ta.Blur()
	}
	ta.SetWidth(fieldW)
	ta.SetHeight(signatureFieldHeight)

	labelCellStyle := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(labelFg).Width(max(1, labelW-2)).Padding(0, 1)
	leftLines := make([]string, 0, signatureFieldHeight)
	for i := 0; i < signatureFieldHeight; i++ {
		text := ""
		if i == 0 {
			text = label
		}
		leftLines = append(leftLines, softRail(chrome, focused, chrome.baseBg)+labelCellStyle.Render(text))
	}
	fieldLines := strings.Split(ta.View(), "\n")
	rightLines := make([]string, 0, signatureFieldHeight)
	for i := 0; i < signatureFieldHeight; i++ {
		line := ""
		if i < len(fieldLines) {
			line = fieldLines[i]
		}
		rightLines = append(rightLines, fillLineBg(line, fieldW, lipgloss.NewStyle().Background(bg).Foreground(chrome.text)))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.JoinVertical(lipgloss.Left, leftLines...),
		lipgloss.JoinVertical(lipgloss.Left, rightLines...),
	)
}

func (am AccountManager) viewConfirmDelete(width int, chrome managerChrome) string {
	acc := am.selectedAccount()
	name := "this account"
	if acc != nil {
		name = acc.Name
	}
	body := lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(chrome.text).
		Width(width).
		Padding(1, 2).
		Render(fmt.Sprintf("Delete %q? Cached mail, local drafts, attachments, and outbox items will be removed.", name))
	actions := renderSoftHints(width, chrome, "y", "delete", "esc", "cancel")
	return lipgloss.JoinVertical(lipgloss.Left, body, actions)
}

// ── Async commands ────────────────────────────────────────────────────────────

func saveAccountCmd(acfg config.AccountConfig, editID int64, color string) tea.Cmd {
	return withFormPasswordCommands(acfg, func(err error) tea.Msg {
		if err != nil {
			return AccountSavedMsg{AccountCfg: acfg, Err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		client := imap.New(acfg)
		if err := client.Connect(ctx); err != nil {
			return AccountSavedMsg{AccountCfg: acfg, Err: fmt.Errorf("IMAP connect failed: %w", err)}
		}
		defer client.Close()

		infos, err := client.ListMailboxes(ctx)
		if err != nil {
			return AccountSavedMsg{AccountCfg: acfg, Err: fmt.Errorf("list mailboxes: %w", err)}
		}
		return AccountSavedMsg{AccountCfg: acfg, EditID: editID, Color: color, MailboxInfo: infos}
	})
}

// withFormPasswordCommands runs the account's password commands afresh for a
// save or test from the form, then calls connect with their error: a person
// who just fixed the entry in their password manager must not get an earlier
// failure, or an old password, back from the cache. The commands run before
// the connection's timeout starts, so time spent at an unlock prompt does not
// count against the server.
//
// The commands run quietly first, behind the TUI and with no terminal: a
// password manager with an agent or a graphical prompt answers there, and the
// screen never flickers. A command that asks for a passphrase on the terminal
// ("openssl enc -d", gpg with a curses pinentry) fails at once without one, so
// after any failure the TUI steps aside, the way it does for an external
// editor, the commands run again with the terminal, and the TUI comes back.
func withFormPasswordCommands(acfg config.AccountConfig, connect func(error) tea.Msg) tea.Cmd {
	if acfg.AuthMethod == config.AuthOAuth2 || !acfg.HasPasswordCommand() {
		return func() tea.Msg { return connect(nil) }
	}
	return func() tea.Msg {
		acfg.ForgetCommandPasswords()
		_, err := acfg.IMAPPassword()
		if err == nil {
			_, err = acfg.SMTPAuthPassword()
		}
		if err == nil {
			return connect(nil)
		}
		// Bubble Tea calls connect back off the event loop, so it may block.
		return tea.Exec(formPasswordCommands{acfg: acfg}, afterTerminalHandoff(connect))()
	}
}

// formPasswordCommands is the tea.ExecCommand that runs an account's password
// commands while the TUI has let go of the terminal.
type formPasswordCommands struct{ acfg config.AccountConfig }

func (c formPasswordCommands) Run() error {
	name := strings.TrimSpace(c.acfg.Name)
	if name == "" {
		name = "this account"
	}
	fmt.Fprintf(os.Stderr, "Getting the password for %s from its password command…\n", name)
	return c.acfg.RunCommandPasswordsOnTerminal()
}

// The commands read the terminal itself: see config.CommandPasswordOnTerminal.
func (formPasswordCommands) SetStdin(io.Reader)  {}
func (formPasswordCommands) SetStdout(io.Writer) {}
func (formPasswordCommands) SetStderr(io.Writer) {}

func testAccountCmd(acfg config.AccountConfig) tea.Cmd {
	return withFormPasswordCommands(acfg, func(err error) tea.Msg {
		if err != nil {
			return AccountTestedMsg{Err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		client := imap.New(acfg)
		if err := client.Connect(ctx); err != nil {
			return AccountTestedMsg{Err: fmt.Errorf("IMAP connect failed: %w", err)}
		}
		defer client.Close()

		infos, err := client.ListMailboxes(ctx)
		if err != nil {
			return AccountTestedMsg{Err: fmt.Errorf("list mailboxes: %w", err)}
		}
		return AccountTestedMsg{MailboxCount: len(infos)}
	})
}

func deleteAccountCmd(accountID int64, configID, accountName string) tea.Cmd {
	return func() tea.Msg {
		return AccountDeletedMsg{AccountID: accountID, ConfigID: configID, AccountName: accountName}
	}
}

// openSigPicker browses for the HTML signature file, starting in the current
// path's folder or the home folder.
// The account form and the identity editor share it; the field it fills is
// the one belonging to the mode it was opened from.
func (am AccountManager) openSigPicker() (AccountManager, tea.Cmd, bool) {
	am.pickReturn = am.mode
	path := mailapp.ExpandHome(strings.TrimSpace(am.sigPickerInput().Value()))
	if err := am.sigPicker.openAt(path, homeDir()); err != nil {
		am.statusMsg = "CANNOT OPEN FOLDER: " + shortFileError(err)
		return am, nil, false
	}
	am.mode = amPickSigHTML
	am.statusMsg = ""
	return am, nil, false
}

func (am AccountManager) updateSigPicker(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, nil, false
	}
	var err error
	am.statusMsg = ""
	switch {
	case keyMatches(km, keys.Cancel), keyMatches(km, keys.Back):
		am.mode = am.pickReturn
		am.statusMsg = ""
	case keyMatches(km, keys.Up):
		am.sigPicker.move(-1)
	case keyMatches(km, keys.Down):
		am.sigPicker.move(1)
	case keyMatches(km, keys.Left):
		err = am.sigPicker.parent()
	case keyMatches(km, keys.Confirm):
		var path string
		var picked bool
		if path, picked, err = am.sigPicker.enter(); err == nil && picked {
			// A wrong pick (a key, a config file) must not reach an outgoing
			// message, so refuse it here and stay in the browser.
			if checkErr := mailapp.CheckSignatureHTMLFile(path); checkErr != nil {
				am.statusMsg = "CANNOT USE THAT FILE: " + strings.ToUpper(mailapp.SignatureHTMLReason(checkErr))
			} else {
				input := am.sigPickerInput()
				input.SetValue(path)
				input.CursorEnd()
				am.mode = am.pickReturn
			}
		}
	default:
		am.sigPicker.jump(km.String())
	}
	if err != nil {
		am.statusMsg = "CANNOT OPEN FOLDER: " + shortFileError(err)
	}
	return am, nil, false
}

// shortFileError drops the path from an os error, which the form already shows.
func shortFileError(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return strings.ToUpper(pe.Err.Error())
	}
	return strings.ToUpper(err.Error())
}
