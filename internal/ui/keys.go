package ui

import "github.com/charmbracelet/bubbles/key"

type KeyMap struct {
	Up                    key.Binding
	Down                  key.Binding
	Left                  key.Binding
	Right                 key.Binding
	NextPane              key.Binding
	PrevPane              key.Binding
	ResizeAccountsNarrow  key.Binding
	ResizeAccountsWide    key.Binding
	ResizeMessagesShorter key.Binding
	ResizeMessagesTaller  key.Binding
	Enter                 key.Binding
	Back                  key.Binding

	Sync            key.Binding
	SyncAll         key.Binding
	MarkRead        key.Binding
	NeedsYouDismiss key.Binding
	Snooze          key.Binding
	RunPlugin       key.Binding
	PGPDecode       key.Binding
	PGPSign         key.Binding
	ComposeFormat   key.Binding
	PGPEncrypt      key.Binding
	LookupContacts  key.Binding
	EditTags        key.Binding
	QuickTag        key.Binding
	MarkAllRead     key.Binding
	ToggleStar      key.Binding
	OpenBrowser     key.Binding
	Unsubscribe     key.Binding
	NextLink        key.Binding
	PrevLink        key.Binding
	Search          key.Binding
	ServerSearch    key.Binding
	UnreadOnly      key.Binding
	StarredFirst    key.Binding
	ToggleThreads   key.Binding
	Compose         key.Binding
	Reply           key.Binding
	ReplyAll        key.Binding
	NewFolder       key.Binding
	RenameFolder    key.Binding
	DeleteFolder    key.Binding
	HideFolder      key.Binding
	Forward         key.Binding
	Archive         key.Binding
	Move            key.Binding
	GoFolder        key.Binding
	Command         key.Binding

	// Jumps (jumps.go). Those without a default key are for the user to set.
	GoTop      key.Binding
	GoBottom   key.Binding
	GoFolders  key.Binding
	GoMessages key.Binding
	GoReader   key.Binding
	GoInbox    key.Binding
	GoUnified  key.Binding
	GoWaiting  key.Binding
	GoTrash    key.Binding

	AccountManager key.Binding
	ContactManager key.Binding
	ThemePicker    key.Binding
	Outbox         key.Binding
	Settings       key.Binding
	UpdateInstall  key.Binding
	UpdateIgnore   key.Binding
	Help           key.Binding
	Quit           key.Binding
	Undo           key.Binding

	Summary       key.Binding
	VisualSelect  key.Binding
	VisualLine    key.Binding
	CopyText      key.Binding
	PasteText     key.Binding
	SaveMD        key.Binding
	DiscardDraft  key.Binding
	ContentSearch key.Binding
	ToggleQuote   key.Binding
	ToggleHeaders key.Binding
	ViewSource    key.Binding
	OpenInBrowser key.Binding
	ToggleImages  key.Binding
	TrustImages   key.Binding
	SaveAttach    key.Binding
	OpenAttach    key.Binding

	// Account manager specific
	Add              key.Binding
	Edit             key.Binding
	Delete           key.Binding
	DeleteForever    key.Binding
	Save             key.Binding
	TestAccount      key.Binding
	DiscoverServers  key.Binding
	PasswordDialog   key.Binding
	OAuthSignIn      key.Binding
	PageUp           key.Binding
	PageDown         key.Binding
	ReaderScrollUp   key.Binding
	ReaderScrollDown key.Binding
	MoveAccountUp    key.Binding
	MoveAccountDown  key.Binding
	IndentFolder     key.Binding
	OutdentFolder    key.Binding
	MaximizeReader   key.Binding

	MaximizeCompose key.Binding
	ComposeSend     key.Binding
	AttachFile      key.Binding
	RemoveAttach    key.Binding
	CycleSender     key.Binding
	GrammarCheck    key.Binding
	SpellCheck      key.Binding
	Templates       key.Binding

	// Overlay / input
	Confirm   key.Binding
	Cancel    key.Binding
	Space     key.Binding
	SelectAll key.Binding
	Yes       key.Binding
	No        key.Binding
	Tab       key.Binding
	Backspace key.Binding
}

var DefaultKeys = KeyMap{
	Up:                    key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
	Down:                  key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
	Left:                  key.NewBinding(key.WithKeys("h", "left"), key.WithHelp("h/←", "move left")),
	Right:                 key.NewBinding(key.WithKeys("l", "right"), key.WithHelp("l/→", "move right")),
	NextPane:              key.NewBinding(key.WithKeys("tab", "]"), key.WithHelp("tab/]", "next pane")),
	PrevPane:              key.NewBinding(key.WithKeys("shift+tab", "["), key.WithHelp("shift+tab/[", "prev pane")),
	ResizeAccountsNarrow:  key.NewBinding(key.WithKeys("shift+left"), key.WithHelp("shift+←", "narrow accounts")),
	ResizeAccountsWide:    key.NewBinding(key.WithKeys("shift+right"), key.WithHelp("shift+→", "widen accounts")),
	ResizeMessagesShorter: key.NewBinding(key.WithKeys("shift+up"), key.WithHelp("shift+↑", "shorter messages")),
	ResizeMessagesTaller:  key.NewBinding(key.WithKeys("shift+down"), key.WithHelp("shift+↓", "taller messages")),
	Enter:                 key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
	Back:                  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),

	Sync:     key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sync mailbox")),
	SyncAll:  key.NewBinding(key.WithKeys("F", "ctrl+s"), key.WithHelp("F/ctrl+s", "sync all")),
	MarkRead: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "toggle read/unread")),
	// NeedsYouDismiss only acts in Needs You (dismiss) and Waiting on Them
	// (stop waiting).
	NeedsYouDismiss: key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "dismiss / stop waiting")),
	// Snooze hides messages or waiting conversations from the attention
	// views until later (in Snoozed it unsnoozes). z is quoted-text toggling.
	Snooze: key.NewBinding(key.WithKeys("Z"), key.WithHelp("Z", "snooze")),
	// RunPlugin picks a plugin to run on the current message or selection.
	RunPlugin: key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "run plugin")),
	// PGPDecode decrypts and verifies the current message through a plugin
	// that holds the message_raw permission.
	PGPDecode:     key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "decrypt / verify (PGP)")),
	EditTags:      key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit tags")),
	QuickTag:      key.NewBinding(key.WithKeys("#"), key.WithHelp("#", "tag")),
	MarkAllRead:   key.NewBinding(key.WithKeys("R", "ctrl+x"), key.WithHelp("R/ctrl+x", "mark all read")),
	ToggleStar:    key.NewBinding(key.WithKeys("*"), key.WithHelp("*", "star")),
	OpenBrowser:   key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open link")),
	Unsubscribe:   key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "unsubscribe")),
	NextLink:      key.NewBinding(key.WithKeys("ctrl+n", "alt+n"), key.WithHelp("ctrl+n", "next link")),
	PrevLink:      key.NewBinding(key.WithKeys("alt+p"), key.WithHelp("alt+p", "prev link")),
	Search:        key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
	ServerSearch:  key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("ctrl+g", "search servers")),
	UnreadOnly:    key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "toggle unread only")),
	StarredFirst:  key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "starred first")),
	ToggleThreads: key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "threads")),
	Compose:       key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "compose")),
	Reply:         key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reply")),
	ReplyAll:      key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reply all")),
	NewFolder:     key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new folder")),
	RenameFolder:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename folder")),
	HideFolder:    key.NewBinding(key.WithKeys("H"), key.WithHelp("H", "hide folder")),
	DeleteFolder:  key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete folder")),
	Forward:       key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "forward")),
	Archive:       key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "archive")),
	Move:          key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move")),
	GoFolder:      key.NewBinding(key.WithKeys("G"), key.WithHelp("G", "go to folder")),
	Command:       key.NewBinding(key.WithKeys(":", "ctrl+p"), key.WithHelp(":/ctrl+p", "command")),

	GoTop:      key.NewBinding(key.WithKeys("home"), key.WithHelp("home", "go to the top")),
	GoBottom:   key.NewBinding(key.WithKeys("end"), key.WithHelp("end", "go to the bottom")),
	GoFolders:  newBinding(nil, "go to the folder list"),
	GoMessages: newBinding(nil, "go to the message list"),
	GoReader:   newBinding(nil, "go to the open message"),
	GoInbox:    newBinding(nil, "go to Inbox"),
	GoUnified:  newBinding(nil, "go to Unified Inbox"),
	GoWaiting:  newBinding(nil, "go to Waiting on Them"),
	GoTrash:    newBinding(nil, "go to Trash"),

	AccountManager: key.NewBinding(key.WithKeys("M"), key.WithHelp("M", "accounts")),
	ContactManager: key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "contacts")),
	ThemePicker:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "theme picker")),
	Outbox:         key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "outbox")),
	Settings:       key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "settings")),
	UpdateInstall:  key.NewBinding(key.WithKeys("U"), key.WithHelp("U", "install update")),
	UpdateIgnore:   key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "ignore update")),
	Help:           key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	Quit:           key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
	Undo:           key.NewBinding(key.WithKeys("ctrl+z"), key.WithHelp("ctrl+z", "undo action")),

	Summary:       key.NewBinding(key.WithKeys("`"), key.WithHelp("`", "AI summary")),
	VisualSelect:  key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "visual select")),
	VisualLine:    key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "select message")),
	CopyText:      key.NewBinding(key.WithKeys("c", "C"), key.WithHelp("c", "copy")),
	PasteText:     key.NewBinding(key.WithKeys("ctrl+v"), key.WithHelp("ctrl+v", "paste")),
	SaveMD:        key.NewBinding(key.WithKeys("m", "M"), key.WithHelp("m", "save .md")),
	DiscardDraft:  key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "discard")),
	ContentSearch: key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f", "find")),
	ToggleQuote:   key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "toggle quoted text")),
	ToggleHeaders: key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "headers")),
	OpenInBrowser: key.NewBinding(key.WithKeys("ctrl+b"), key.WithHelp("ctrl+b", "view message in browser")),
	ViewSource:    key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "source")),
	ToggleImages:  key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "load images")),
	TrustImages:   key.NewBinding(key.WithKeys("I"), key.WithHelp("I", "always load images from sender")),

	Add:           key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add")),
	Edit:          key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
	Delete:        key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	DeleteForever: key.NewBinding(key.WithKeys("alt+d"), key.WithHelp("alt+d", "delete forever (skips Trash)")),
	Save:          key.NewBinding(key.WithKeys("ctrl+s", "f2"), key.WithHelp("ctrl+s", "save")),
	TestAccount:   key.NewBinding(key.WithKeys("ctrl+t", "f5"), key.WithHelp("ctrl+t", "test")),
	// Look up a Custom account's servers from its email domain's DNS records.
	DiscoverServers: key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "look up servers")),
	OAuthSignIn:     key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "sign in")),
	PasswordDialog:  key.NewBinding(key.WithKeys("alt+p"), key.WithHelp("alt+p", "password dialog")),
	// Shift-cased J/K: key.Matches compares msg.String() verbatim, so these
	// never shadow the lowercase Up/Down movement keys.
	PageUp:           key.NewBinding(key.WithKeys("pgup", "K"), key.WithHelp("pgup/shift+k", "page up")),
	PageDown:         key.NewBinding(key.WithKeys("pgdown", "J"), key.WithHelp("pgdn/shift+j", "page down")),
	ReaderScrollUp:   key.NewBinding(key.WithKeys("ctrl+k"), key.WithHelp("ctrl+k", "scroll the open message up")),
	ReaderScrollDown: key.NewBinding(key.WithKeys("ctrl+j"), key.WithHelp("ctrl+j", "scroll the open message down")),
	MoveAccountUp:    key.NewBinding(key.WithKeys("K"), key.WithHelp("shift+k", "move account up")),
	MoveAccountDown:  key.NewBinding(key.WithKeys("J"), key.WithHelp("shift+j", "move account down")),
	IndentFolder:     key.NewBinding(key.WithKeys(">"), key.WithHelp(">", "nest folder under the one above")),
	OutdentFolder:    key.NewBinding(key.WithKeys("<"), key.WithHelp("<", "move folder out of its parent")),
	MaximizeReader:   key.NewBinding(key.WithKeys("alt+m"), key.WithHelp("alt+m", "full-screen reading")),

	MaximizeCompose: key.NewBinding(key.WithKeys("alt+m"), key.WithHelp("alt+m", "maximize/restore compose")),
	ComposeSend:     key.NewBinding(key.WithKeys("ctrl+s", "ctrl+d"), key.WithHelp("ctrl+s/ctrl+d", "send message")),
	AttachFile:      key.NewBinding(key.WithKeys("alt+f"), key.WithHelp("alt+f", "attach file")),

	GrammarCheck:  key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("ctrl+g", "fix grammar")),
	SpellCheck:    key.NewBinding(key.WithKeys("f7"), key.WithHelp("f7", "spell check")),
	Templates:     key.NewBinding(key.WithKeys("f6"), key.WithHelp("f6", "templates")),
	ComposeFormat: key.NewBinding(key.WithKeys("alt+t"), key.WithHelp("alt+t", "plain text or HTML")),
	PGPSign:       key.NewBinding(key.WithKeys("alt+s", "f8"), key.WithHelp("alt+s", "sign (PGP)")),
	PGPEncrypt:    key.NewBinding(key.WithKeys("alt+e", "f9"), key.WithHelp("alt+e", "encrypt (PGP)")),

	LookupContacts: key.NewBinding(key.WithKeys("ctrl+t"), key.WithHelp("ctrl+t", "look up contact")),

	RemoveAttach: key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "remove attachment")),

	CycleSender: key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "change sender")),

	SaveAttach: key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "save attachments")),
	OpenAttach: key.NewBinding(key.WithKeys("alt+o"), key.WithHelp("alt+o", "open an attachment")),

	Confirm:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "confirm")),
	Cancel:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
	Space:     key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "toggle")),
	SelectAll: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "select all")),
	Yes:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes")),
	No:        key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "no")),
	Tab:       key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next field")),
	Backspace: key.NewBinding(key.WithKeys("backspace")),
}
