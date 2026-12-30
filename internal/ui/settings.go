package ui

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/appearance"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/termimage"
	"github.com/allisonhere/tidemail/internal/update"
)

// shellCommandKeywords are highlighted as commands inside the manual-install code block.
var shellCommandKeywords = map[string]bool{
	"sudo": true, "su": true, "doas": true, "install": true, "cp": true, "mv": true,
	"chmod": true, "chown": true, "rm": true, "cd": true, "export": true,
	"echo": true, "curl": true, "wget": true, "tar": true, "unzip": true,
	"dnf": true, "apt": true, "pacman": true, "brew": true, "nix-env": true,
	"sh": true, "bash": true, "fish": true, "zsh": true,
}

// ── Field index ───────────────────────────────────────────────────────────────

type settingsField int

const (
	sfIcons settingsField = iota
	sfShowPaneHeaders
	sfShowNeedsYou
	sfShowWaiting
	sfDateFormat
	sfMarkReadOnOpen
	sfMarkReadOnFocus
	sfFocusLine
	sfSupportReminder
	sfShowSender
	sfAccountColorHighlight
	sfThreadedConversations
	sfConversationNewestParent
	sfConversationsOpen
	sfDefaultUnreadOnly
	sfUnreadFirst
	sfStarredFirst
	sfActionableLinks
	sfFilterLinks
	sfHTMLLayout
	sfImages
	sfReadingWidth
	sfDisplayDensity
	sfPaneCorners
	sfShadow
	sfTransparent
	sfTagStyle // Appearance → Annotation Tags
	sfShowMessageTagsInHeader
	sfMailTags
	sfTagColors // opens the tag color editor
	sfBrowser
	sfDownloadDir
	sfFeedMaxBody
	sfUpdateCheckOnStartup
	sfUpdateCheckNow
	sfUpdateInstallNow
	sfUpdateDismissVersion
	sfUpdateRestartNow
	sfAboutHeart
	sfAboutSupport
	sfAboutRepo
	sfAboutIssues
	sfViewLogs
	sfProvider
	sfAPIKey    // visible when provider is openai/claude/gemini
	sfOllamaURL // visible when provider is ollama
	sfOllamaModel
	sfTestAIConnection
	sfOpenAIModel
	sfClaudeModel
	sfGeminiModel
	sfSavePath
	sfMarkReadOnSummarize
	sfUpdateManualCommand
	sfRetroBg
	sfRetroFg
	sfRetroAccent
	sfTheme
	sfThemeLight
	sfThemeDark
	sfConfirmQuit
	sfShowHeaders
	sfNotifications
	sfMouseSupport
	sfKeymap
	sfShortcuts      // opens the shortcut editor
	sfResetShortcuts // opens it on the restore box
	sfComposeVim
	sfComposeSearchRegex
	sfComposeWordWrap
	sfReplyFocusBody
	sfSyncDrafts
	sfComposeSpell
	sfSpellLang
	sfSpellDictionary
	sfSendDelay
	sfSendMaxAttempts
	sfCLIQuitAfterSend
	sfCLISkipReview
	sfCLISignature
	sfFiltersEnabled
	sfFiltersManage
	sfFiltersBuild
	sfFiltersDescribe
	sfRetentionEnabled
	sfRetentionManage
	sfRetentionNew
	// The OpenAI-compatible provider's rows (issue #188).
	sfCompatPreset
	sfCompatURL
	sfCompatKey
	sfCompatModel
	// sfBackToSections is the first focusable target in the detail pane.
	// Activating it restores focus to the sidebar so users never auto-land on a text input.
	sfBackToSections
	// Support action fields are allocated in open/copy pairs from this base.
	sfSupportActionBase
)

type settingsSection int

const (
	ssDisplay settingsSection = iota
	ssGeneral
	ssKeyboard
	ssEditor
	ssCLI
	ssUpdates
	ssChangelog
	ssAI
	ssFilters
	ssPlugins
	ssAdvanced
	ssSupport
	ssAbout
	settingsSectionCount
)

type settingsPaneFocus int

const (
	settingsPaneSidebar settingsPaneFocus = iota
	settingsPaneDetail
)

type settingsAction int

const (
	settingsActionNone settingsAction = iota
	settingsActionCheckUpdates
	settingsActionInstallUpdate
	settingsActionDismissVersion
	settingsActionRestartAfterUpdate
	settingsActionOpenRepo
	settingsActionOpenIssues
	settingsActionViewLogs
	settingsActionSpellDictionary
	settingsActionCopyManualInstall
	settingsActionTagColors
	settingsActionShortcuts
	settingsActionResetShortcuts
	settingsActionMailTags
	settingsActionOpenFilters
	settingsActionBuildFilter
	settingsActionDescribeFilter
	settingsActionOpenRetention
	settingsActionNewRetention
	settingsActionOpenSupport
	settingsActionCopySupport
	settingsActionSponsor
)

const (
	tideRepoURL                = "https://github.com/allisonhere/tidemail"
	tideIssuesURL              = tideRepoURL + "/issues"
	settingsAboutPulsePeriod   = 120 * time.Millisecond
	settingsSupportPulsePeriod = 240 * time.Millisecond
	supportPacmanYellow        = lipgloss.Color("#f2cf45")
	settingsAboutTwoColMinW    = 56
	settingsAboutCardGap       = 2
	settingsAboutFrameReset    = 4096
	settingsAboutRevealStart   = 8
	settingsAboutRevealEnd     = 28
	settingsAboutRevealTotal   = 40
)

type settingsAboutPulseMsg struct{}

type settingsSupportPulseMsg struct{}

type settingsUpdateState struct {
	currentVersion   string
	state            updateState
	managed          bool
	latestVersion    string
	latestIsFresh    bool
	publishedAt      time.Time
	summary          string
	lastChecked      time.Time
	err              string
	dismissed        bool
	manualCommand    string
	restartable      bool
	installedVersion string
}

type settingsSectionBody struct {
	lines   []string
	anchors map[settingsField]int
}

var (
	layoutDensityLabels   = []string{"Comfortable", "Compact"}
	paneCornersLabels     = []string{"Square", "Round"}
	tagStyleLabels        = []string{"Pills", "Compact", "Plain", "Glyph Pills (Round)", "Tag icons"}
	tagStyleValues        = []string{config.TagStylePills, config.TagStyleCompact, config.TagStylePlain, config.TagStyleGlyphPills, config.TagStyleIcons}
	tagEndsValues         = []string{config.TagEndsSquare, config.TagEndsRound, config.TagEndsNone}
	dateFormatLabels      = []string{"Relative", "Absolute", "None"}
	aiProviderLabels      = []string{"none", "OpenAI", "Claude", "Gemini", "Local server", "OpenAI-compatible"}
	aiProviderIDs         = []string{"", "openai", "claude", "gemini", "ollama", ai.ProviderCompatible}
	openaiModelLabels     = []string{"gpt-4o-mini", "gpt-4o", "gpt-4.1", "o3-mini", "o1"}
	claudeModelLabels     = []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5"}
	geminiModelLabels     = []string{"gemini-2.0-flash", "gemini-1.5-pro", "gemini-1.5-flash"}
	settingsSectionLabels = [settingsSectionCount]string{
		"DISPLAY",
		"GENERAL",
		"KEYBOARD",
		"EDITOR",
		"CLI",
		"UPDATES",
		"CHANGELOG",
		"AI",
		"FILTERS",
		"PLUGINS",
		"ADVANCED",
		"SUPPORT",
		"ABOUT",
	}
)

type tagAppearanceOption struct {
	label string
	style string
	ends  string
}

var tagAppearanceOptions = []tagAppearanceOption{
	{label: "Pills (Square)", style: config.TagStylePills, ends: config.TagEndsSquare},
	{label: "Pills (Round)", style: config.TagStylePills, ends: config.TagEndsRound},
	{label: "Pills (None)", style: config.TagStylePills, ends: config.TagEndsNone},
	{label: "Compact", style: config.TagStyleCompact, ends: config.TagEndsSquare},
	{label: "Plain", style: config.TagStylePlain, ends: config.TagEndsSquare},
	{label: "Glyph Pills (Round)", style: config.TagStyleGlyphPills, ends: config.TagEndsRound},
	{label: "Tag icons", style: config.TagStyleIcons, ends: config.TagEndsNone},
}

func tagAppearanceIndex(style, ends string) int {
	switch config.NormalizeTagStyle(style) {
	case config.TagStyleIcons:
		return 6
	case config.TagStyleGlyphPills:
		return 5
	case config.TagStyleCompact:
		return 3
	case config.TagStylePlain:
		return 4
	default:
		switch config.NormalizeTagEnds(ends) {
		case config.TagEndsRound:
			return 1
		case config.TagEndsNone:
			return 2
		default:
			return 0
		}
	}
}

func (s *Settings) applyTagAppearanceSelection() {
	option := tagAppearanceOptions[clamp(s.tagPickerIdx, 0, len(tagAppearanceOptions)-1)]
	s.tagStyleIdx = slices.Index(tagStyleValues, option.style)
	if option.style == config.TagStylePills || option.style == config.TagStyleGlyphPills {
		s.tagEndsIdx = slices.Index(tagEndsValues, option.ends)
	}
}

func dateFormatIndex(s string) int {
	for i, label := range dateFormatLabels {
		if strings.EqualFold(label, s) {
			return i
		}
	}
	return 0 // default to Relative
}

func spellLangIndex(id string) int {
	for i, l := range spellLangs {
		if l.id == id {
			return i
		}
	}
	return 0 // default to English
}

func providerIndex(id string) int {
	for i, p := range aiProviderIDs {
		if p == id {
			return i
		}
	}
	return 0
}

func openaiModelIndex(s string) int {
	for i, label := range openaiModelLabels {
		if strings.EqualFold(label, s) {
			return i
		}
	}
	return 0
}

func claudeModelIndex(s string) int {
	s = ai.ClaudeModel(s)
	for i, label := range claudeModelLabels {
		if strings.EqualFold(label, s) {
			return i
		}
	}
	return 0
}

func geminiModelIndex(s string) int {
	for i, label := range geminiModelLabels {
		if strings.EqualFold(label, s) {
			return i
		}
	}
	return 0
}

// ── Settings ──────────────────────────────────────────────────────────────────

type Settings struct {
	// backgroundPolicy wraps Settings' periodic animation ticks for the test
	// settle helper; nil in production.
	backgroundPolicy func(tea.Cmd) tea.Cmd

	// Plugin administration is rendered by Model inside the detail pane.
	pluginsAvailable bool
	pluginPaneLoaded bool
	pluginEditing    bool

	// Filters
	filtersEnabled   bool
	filterRules      []settingsFilterRule // read-only summary, loaded when Settings opens
	retentionEnabled bool
	retentionRules   []settingsFilterRule

	// Display
	icons                    bool
	showPaneHeaders          bool
	showMessageTagsInHeader  bool
	showNeedsYou             bool
	showWaiting              bool
	dateFormatIdx            int // 0=Relative, 1=Absolute, 2=None
	markReadOnOpen           bool
	markReadOnFocus          bool
	focusLine                bool
	supportReminder          bool
	shadow                   bool
	transparent              bool
	showSender               bool
	accountColorHighlight    bool
	threadedConversations    bool
	conversationNewestParent bool
	conversationsOpen        bool
	defaultUnreadOnly        bool
	unreadFirst              bool
	starredFirst             bool
	actionableLinks          bool
	imagesOff                bool
	imagesSupported          bool
	filterLinks              bool
	htmlLayout               bool
	confirmQuit              bool
	showHeaders              bool
	notifications            bool
	mouseSupport             bool
	composeVim               bool
	keymapIdx                int
	keymapTouched            bool                // an unknown keymap stays in config.toml until another is picked
	ownKeys                  config.KeyOverrides // the user's [keys]
	ownKeyCount              int                 // how many are in effect over the chosen keymap
	keysLeftOut              string              // keymap shortcuts they took a key from
	composeSearchRegex       bool
	composeWordWrap          bool
	replyFocusBody           bool
	syncDrafts               bool
	composeSpell             bool
	spellLangIdx             int
	cliQuitAfterSend         bool
	cliSkipReview            bool
	cliSignature             bool
	layoutDensityIdx         int // 0 = comfortable, 1 = compact
	paneCornersIdx           int // 0 = square, 1 = round
	tagStyleIdx              int // index into tagStyleValues
	tagEndsIdx               int // index into tagEndsValues
	tagPickerIdx             int // index into tagAppearanceOptions
	readingWidthInput        textinput.Model
	sendMaxAttemptsInput     textinput.Model
	sendDelayInput           textinput.Model
	browserInput             textinput.Model
	downloadDirInput         textinput.Model
	feedMaxBodyInput         textinput.Model
	updateCheckOnStartup     bool
	update                   settingsUpdateState
	action                   settingsAction
	supportLinkIndex         int

	// AI
	providerIdx      int
	openaiModelIdx   int
	claudeModelIdx   int
	geminiModelIdx   int
	openaiInput      textinput.Model
	openaiModelInput textinput.Model
	claudeInput      textinput.Model
	claudeModelInput textinput.Model
	geminiInput      textinput.Model
	geminiModelInput textinput.Model
	ollamaURLInput   textinput.Model
	ollamaModelInput textinput.Model
	// OpenAI-compatible: compatKeyFor is the address the key in
	// compatKeyInput belongs to, so it is never sent to another one.
	compatPresetIdx     int
	compatURLInput      textinput.Model
	compatKeyInput      textinput.Model
	compatModelInput    textinput.Model
	compatKeyFor        string
	savePathInput       textinput.Model
	markReadOnSummarize bool

	activeSection settingsSection
	focusedPane   settingsPaneFocus
	detailHeight  int // height of the detail pane, set during View
	sectionField  [settingsSectionCount]settingsField
	focusedField  settingsField
	// textEditing is true while the focused text row takes typing. A text
	// row only highlights until enter (or a click) opens it, so j and k move
	// past it like any other row; enter keeps the edit and esc puts the old
	// value back. textEditOrig is that old value.
	textEditing        bool
	textEditOrig       string
	aboutGradientFrame int
	changelogScroll    int // first visible line of Settings → Changelog
	changelogPage      int // visible lines, recorded when drawn, for paging
	aboutRevealFrame   int
	aboutRevealActive  bool
	aboutWaveFrame     int // animates the wave strip framing the About content
	supportPulseFrame  int
	aiValidatePending  bool

	// Local model server (see settings_local_models.go).
	localProbeKey string // server URL the last lookup was for
	localProbed   bool   // a lookup for localProbeKey has started
	localPending  bool   // ... and has not answered yet
	localServer   ai.LocalServer
	localFound    bool     // localServer is valid
	localErr      string   // why the last lookup failed
	localModels   []string // Model picker choices; empty means type a name
	localModelIdx int
	aiTestError   string
	aiTestOk      bool
	shouldSave    bool
	shouldExit    bool
	// openedCfg is the config Settings opened with and openedApplied is what
	// ApplyTo wrote over it before any edit; hasUnsavedChanges compares
	// against it. discardConfirm is true while "Discard unsaved changes?" is
	// asked.
	openedCfg      config.Config
	openedApplied  config.Config
	discardConfirm bool
	themeName      string // current picker selection (drives retro color fields)
	themeIdx       int    // index into PickableThemes
	// themeUnresolved: the configured theme is not in the registry (a custom
	// theme whose file is missing or invalid). themeTouched: the user changed
	// the theme in this screen. An unresolved, untouched theme is left alone on
	// save, so an unrelated settings change cannot erase the saved name.
	themeUnresolved bool
	themeTouched    bool
	// themeLight and themeDark are the saved theme_light and theme_dark
	// values, kept as typed until changed here (see systemSlotTheme).
	themeLight       string
	themeDark        string
	retroBgInput     textinput.Model
	retroFgInput     textinput.Model
	retroAccentInput textinput.Model
}

func newSettings(cfg config.Config, updateState settingsUpdateState) Settings {
	mkInput := func(value, placeholder string, masked bool) textinput.Model {
		t := textinput.New()
		t.Placeholder = placeholder
		t.CharLimit = 500
		t.SetValue(value)
		if masked {
			t.EchoMode = textinput.EchoPassword
			if ThemeUsesASCII(cfg.Theme) {
				t.EchoCharacter = '*'
			} else {
				t.EchoCharacter = '●'
			}
		}
		return t
	}

	layoutIdx := 0
	if config.NormalizeDisplayDensity(cfg.Display.Density) == "compact" {
		layoutIdx = 1
	}
	paneCornersIdx := 0
	if config.NormalizePaneCorners(cfg.Display.PaneCorners) == "round" {
		paneCornersIdx = 1
	}
	var retroTweak config.RetroTerminalTweak
	switch cfg.Theme {
	case ThemeNameVT52:
		retroTweak = cfg.Display.VT52
	case ThemeNameVT100:
		retroTweak = cfg.Display.VT100
	}
	_, themeIdx := ThemeByName(cfg.Theme)
	s := Settings{
		icons:                    cfg.Display.Icons,
		showPaneHeaders:          cfg.Display.ShowPaneHeaders,
		showMessageTagsInHeader:  cfg.Display.ShowMessageTagsInHeader,
		showNeedsYou:             cfg.Display.ShowNeedsYou,
		showWaiting:              cfg.Display.ShowWaiting,
		themeName:                cfg.Theme,
		themeIdx:                 themeIdx,
		themeUnresolved:          !themeKnown(cfg.Theme),
		themeLight:               cfg.ThemeLight,
		themeDark:                cfg.ThemeDark,
		retroBgInput:             mkInput(retroTweak.Bg, "optional #rrggbb", false),
		retroFgInput:             mkInput(retroTweak.Fg, "optional #rrggbb", false),
		retroAccentInput:         mkInput(retroTweak.Accent, "optional #rrggbb", false),
		dateFormatIdx:            dateFormatIndex(cfg.Display.DateFormat),
		markReadOnOpen:           cfg.Display.MarkReadOnOpen,
		markReadOnFocus:          cfg.Display.MarkReadOnFocus,
		focusLine:                cfg.Display.FocusLine,
		supportReminder:          cfg.Display.SupportReminder,
		shadow:                   cfg.Display.Shadow,
		transparent:              cfg.Display.Transparent,
		showSender:               cfg.Display.ShowSender,
		accountColorHighlight:    cfg.Display.AccountColorHighlight,
		threadedConversations:    cfg.Display.ThreadedConversations,
		conversationNewestParent: cfg.Display.ConversationNewestParent,
		conversationsOpen:        cfg.Display.ConversationsOpen,
		defaultUnreadOnly:        cfg.Display.DefaultUnreadOnly,
		unreadFirst:              cfg.Display.UnreadFirst,
		starredFirst:             cfg.Display.StarredFirst,
		actionableLinks:          cfg.Display.ActionableLinks,
		filterLinks:              cfg.Display.FilterLinks,
		htmlLayout:               cfg.Display.HTMLLayout,
		imagesOff:                strings.EqualFold(strings.TrimSpace(cfg.Display.Images), "off"),
		imagesSupported:          termimage.DetectFromEnv().GraphicsEnabled(),
		confirmQuit:              cfg.Display.ConfirmQuit,
		filtersEnabled:           cfg.Display.FiltersEnabled,
		retentionEnabled:         cfg.Display.RetentionEnabled,
		showHeaders:              cfg.Display.ShowHeaders,
		notifications:            cfg.Display.Notifications,
		mouseSupport:             cfg.Display.MouseSupport,
		composeVim:               cfg.Display.ComposeVim,
		composeSearchRegex:       cfg.Display.ComposeSearchRegex,
		composeWordWrap:          cfg.Display.ComposeWordWrap,
		replyFocusBody:           cfg.Display.ReplyFocusBody,
		syncDrafts:               cfg.Display.SyncDrafts,
		composeSpell:             cfg.Display.ComposeSpell,
		spellLangIdx:             spellLangIndex(cfg.Display.ComposeSpellLang),
		cliQuitAfterSend:         cfg.Display.CLIQuitAfterSend,
		cliSkipReview:            cfg.Display.CLISkipReview,
		cliSignature:             cfg.Display.CLISignature,
		layoutDensityIdx:         layoutIdx,
		paneCornersIdx:           paneCornersIdx,
		tagStyleIdx:              max(0, slices.Index(tagStyleValues, config.NormalizeTagStyle(cfg.Display.TagStyle))),
		tagEndsIdx:               max(0, slices.Index(tagEndsValues, config.NormalizeTagEnds(cfg.Display.TagEnds))),
		tagPickerIdx:             tagAppearanceIndex(cfg.Display.TagStyle, cfg.Display.TagEnds),
		readingWidthInput:        mkInput(strconv.Itoa(cfg.Display.ReadingWidth), "0 (no limit)", false),
		sendMaxAttemptsInput:     mkInput(strconv.Itoa(config.NormalizeSendMaxAttempts(cfg.Display.SendMaxAttempts)), "3 (1 = no retries)", false),
		sendDelayInput:           mkInput(strconv.Itoa(cfg.Display.SendDelaySeconds), "5 (0 = immediate)", false),
		browserInput:             mkInput(cfg.Display.Browser, "xdg-open", false),
		downloadDirInput:         mkInput(cfg.DownloadDir, config.ResolveDownloadDir(""), false),
		feedMaxBodyInput:         mkInput(strconv.Itoa(cfg.Feed.MaxBodyMiB), "10", false),
		updateCheckOnStartup:     cfg.Updates.CheckOnStartup,
		update:                   updateState,
		providerIdx:              providerIndex(cfg.AI.Provider),
		openaiModelIdx:           openaiModelIndex(cfg.AI.OpenAIModel),
		claudeModelIdx:           claudeModelIndex(cfg.AI.ClaudeModel),
		geminiModelIdx:           geminiModelIndex(cfg.AI.GeminiModel),
		openaiInput:              mkInput(cfg.AI.OpenAIKey, "sk-...", true),
		openaiModelInput:         mkInput(cfg.AI.OpenAIModel, "gpt-4o-mini", false),
		claudeInput:              mkInput(cfg.AI.ClaudeKey, "sk-ant-...", true),
		claudeModelInput:         mkInput(cfg.AI.ClaudeModel, "claude-haiku-5-5", false),
		geminiInput:              mkInput(cfg.AI.GeminiKey, "AIza...", true),
		geminiModelInput:         mkInput(cfg.AI.GeminiModel, "gemini-1.5-flash", false),
		ollamaURLInput:           mkInput(cfg.AI.OllamaURL, "http://localhost:11434", false),
		ollamaModelInput:         mkInput(cfg.AI.OllamaModel, "llama3.2", false),
		compatPresetIdx:          ai.CompatPresetIndex(cfg.AI.CompatURL),
		compatURLInput:           mkInput(cfg.AI.CompatURL, "https://openrouter.ai/api/v1", false),
		compatKeyInput:           mkInput(cfg.AI.CompatKey, "optional for local servers", true),
		compatModelInput:         mkInput(cfg.AI.CompatModel, "openai/gpt-4o-mini", false),
		compatKeyFor:             cfg.AI.CompatURL,
		savePathInput:            mkInput(cfg.AI.SavePath, "~/", false),
		markReadOnSummarize:      cfg.AI.MarkReadOnSummarize,
		activeSection:            ssDisplay,
		focusedPane:              settingsPaneSidebar,
		sectionField: [settingsSectionCount]settingsField{
			ssDisplay:   sfBackToSections,
			ssGeneral:   sfBackToSections,
			ssKeyboard:  sfBackToSections,
			ssEditor:    sfBackToSections,
			ssCLI:       sfBackToSections,
			ssUpdates:   sfBackToSections,
			ssChangelog: sfBackToSections,
			ssAI:        sfBackToSections,
			ssFilters:   sfBackToSections,
			ssPlugins:   sfBackToSections,
			ssAdvanced:  sfBackToSections,
			ssSupport:   supportOpenField(0),
			ssAbout:     sfBackToSections,
		},
		focusedField: sfBackToSections,
	}
	s.ownKeys = cfg.Keys
	s.keymapIdx, _ = keymapIndex(cfg.Keymap)
	s.countOwnKeys()
	s.syncMaskedEchoChars()
	s.applyFocus()
	s.openedCfg = cfg
	s.openedApplied = s.ApplyTo(cfg)
	return s
}

// countOwnKeys works out what the user's shortcuts come to over the chosen keymap.
func (s *Settings) countOwnKeys() {
	_, list, _ := buildShortcuts(s.ownKeys, keymaps[s.keymapIdx].id)
	s.ownKeyCount, s.keysLeftOut = len(overridesOf(list)), leftOut(list)
}

func (s Settings) ownKeysText(none string) string {
	switch s.ownKeyCount {
	case 0:
		return none
	case 1:
		return "1 of your own"
	}
	return fmt.Sprintf("%d of your own", s.ownKeyCount)
}

// chosenKeymap is the keymap picked here, or the one in config.toml.
func (s Settings) chosenKeymap(saved string) string {
	if s.keymapTouched {
		return keymaps[s.keymapIdx].id
	}
	return saved
}

// keysSaved takes over what the shortcut editor saved while Settings was open, so
// that it doesn't count as a change to save or discard here.
func (s *Settings) keysSaved(cfg config.Config) {
	s.ownKeys = cfg.Keys
	s.openedCfg.Keys, s.openedCfg.Keymap = cfg.Keys, cfg.Keymap
	s.openedApplied.Keys, s.openedApplied.Keymap = cfg.Keys, cfg.Keymap
	s.countOwnKeys()
}

// hasUnsavedChanges reports whether saving now would write a config other than
// the one Settings opened with.
func (s Settings) hasUnsavedChanges() bool {
	return !reflect.DeepEqual(s.ApplyTo(s.openedCfg), s.openedApplied)
}

// closeOrConfirm closes Settings without saving, or asks first when there are
// unsaved changes.
func (s Settings) closeOrConfirm() (Settings, tea.Cmd, bool) {
	if s.hasUnsavedChanges() {
		s.discardConfirm = true
		return s, nil, false
	}
	return s.discardAndExit()
}

const settingsDiscardQuestion = "Discard unsaved changes?"

func (s Settings) discardAndExit() (Settings, tea.Cmd, bool) {
	s.discardConfirm = false
	s.shouldSave = false
	s.shouldExit = true
	return s, nil, true
}

func (s *Settings) syncMaskedEchoChars() {
	ch := '●'
	if ThemeUsesASCII(s.themeName) {
		ch = '*'
	}
	s.openaiInput.EchoCharacter = ch
	s.claudeInput.EchoCharacter = ch
	s.geminiInput.EchoCharacter = ch
	s.compatKeyInput.EchoCharacter = ch
}

// ApplyTo merges the settings screen state back into a Config.
func (s Settings) ApplyTo(cfg config.Config) config.Config {
	if pt := PickableThemes(); s.themeIdx >= 0 && s.themeIdx < len(pt) && (!s.themeUnresolved || s.themeTouched) {
		cfg.Theme = pt[s.themeIdx].Name
	}
	cfg.ThemeLight = s.themeLight
	cfg.ThemeDark = s.themeDark
	cfg.Display.Icons = s.icons
	cfg.Display.ShowPaneHeaders = s.showPaneHeaders
	cfg.Display.ShowMessageTagsInHeader = s.showMessageTagsInHeader
	cfg.Display.ShowNeedsYou = s.showNeedsYou
	cfg.Display.ShowWaiting = s.showWaiting
	cfg.Display.DateFormat = strings.ToLower(dateFormatLabels[s.dateFormatIdx])
	cfg.Display.MarkReadOnOpen = s.markReadOnOpen
	cfg.Display.MarkReadOnFocus = s.markReadOnFocus
	cfg.Display.FocusLine = s.focusLine
	cfg.Display.SupportReminder = s.supportReminder
	cfg.Display.Shadow = s.shadow
	cfg.Display.Transparent = s.transparent
	cfg.Display.ShowSender = s.showSender
	cfg.Display.AccountColorHighlight = s.accountColorHighlight
	cfg.Display.ThreadedConversations = s.threadedConversations
	cfg.Display.ConversationNewestParent = s.conversationNewestParent
	cfg.Display.ConversationsOpen = s.conversationsOpen
	cfg.Display.DefaultUnreadOnly = s.defaultUnreadOnly
	cfg.Display.UnreadFirst = s.unreadFirst
	cfg.Display.StarredFirst = s.starredFirst
	cfg.Display.ActionableLinks = s.actionableLinks
	cfg.Display.Images = "auto"
	if s.imagesOff {
		cfg.Display.Images = "off"
	}
	cfg.Display.FilterLinks = s.filterLinks
	cfg.Display.HTMLLayout = s.htmlLayout
	cfg.Display.ConfirmQuit = s.confirmQuit
	cfg.Display.FiltersEnabled = s.filtersEnabled
	cfg.Display.RetentionEnabled = s.retentionEnabled
	cfg.Display.ShowHeaders = s.showHeaders
	cfg.Display.Notifications = s.notifications
	cfg.Display.MouseSupport = s.mouseSupport
	cfg.Display.ComposeVim = s.composeVim
	cfg.Keymap = s.chosenKeymap(cfg.Keymap)
	cfg.Display.ComposeSearchRegex = s.composeSearchRegex
	cfg.Display.ComposeWordWrap = s.composeWordWrap
	cfg.Display.ReplyFocusBody = s.replyFocusBody
	cfg.Display.SyncDrafts = s.syncDrafts
	cfg.Display.ComposeSpell = s.composeSpell
	cfg.Display.ComposeSpellLang = spellLangs[s.spellLangIdx].id
	cfg.Display.CLIQuitAfterSend = s.cliQuitAfterSend
	cfg.Display.CLISkipReview = s.cliSkipReview
	cfg.Display.CLISignature = s.cliSignature
	if w, err := strconv.Atoi(strings.TrimSpace(s.readingWidthInput.Value())); err == nil {
		cfg.Display.ReadingWidth = max(0, w)
	}
	if n, err := strconv.Atoi(strings.TrimSpace(s.sendDelayInput.Value())); err == nil {
		cfg.Display.SendDelaySeconds = max(0, n)
	}
	if n, err := strconv.Atoi(strings.TrimSpace(s.sendMaxAttemptsInput.Value())); err == nil {
		cfg.Display.SendMaxAttempts = config.NormalizeSendMaxAttempts(n)
	}
	if s.layoutDensityIdx == 1 {
		cfg.Display.Density = "compact"
	} else {
		cfg.Display.Density = "comfortable"
	}
	cfg.Display.TagStyle = tagStyleValues[clamp(s.tagStyleIdx, 0, len(tagStyleValues)-1)]
	cfg.Display.TagEnds = tagEndsValues[clamp(s.tagEndsIdx, 0, len(tagEndsValues)-1)]
	if s.paneCornersIdx == 1 {
		cfg.Display.PaneCorners = "round"
	} else {
		cfg.Display.PaneCorners = "square"
	}
	cfg.Display.Browser = strings.TrimSpace(s.browserInput.Value())
	cfg.DownloadDir = strings.TrimSpace(s.downloadDirInput.Value())
	bg := strings.TrimSpace(s.retroBgInput.Value())
	fg := strings.TrimSpace(s.retroFgInput.Value())
	ac := strings.TrimSpace(s.retroAccentInput.Value())
	switch strings.ToLower(strings.TrimSpace(s.themeName)) {
	case ThemeNameVT52:
		cfg.Display.VT52 = config.RetroTerminalTweak{Bg: bg, Fg: fg, Accent: ac}
	case ThemeNameVT100:
		cfg.Display.VT100 = config.RetroTerminalTweak{Bg: bg, Fg: fg, Accent: ac}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(s.feedMaxBodyInput.Value())); err == nil && n > 0 {
		cfg.Feed.MaxBodyMiB = n
	}
	cfg.Updates.CheckOnStartup = s.updateCheckOnStartup

	cfg.AI.Provider = aiProviderIDs[s.providerIdx]
	if value := strings.TrimSpace(s.openaiInput.Value()); value != "" {
		cfg.AI.OpenAIKey = value
	}
	cfg.AI.OpenAIModel = openaiModelLabels[s.openaiModelIdx]
	if value := strings.TrimSpace(s.claudeInput.Value()); value != "" {
		cfg.AI.ClaudeKey = value
	}
	cfg.AI.ClaudeModel = claudeModelLabels[s.claudeModelIdx]
	if value := strings.TrimSpace(s.geminiInput.Value()); value != "" {
		cfg.AI.GeminiKey = value
	}
	cfg.AI.GeminiModel = geminiModelLabels[s.geminiModelIdx]
	cfg.AI.OllamaURL = strings.TrimSpace(s.ollamaURLInput.Value())
	cfg.AI.OllamaModel = strings.TrimSpace(s.ollamaModelInput.Value())
	cfg.AI.CompatURL = strings.TrimSpace(s.compatURLInput.Value())
	cfg.AI.CompatKey = s.compatKeyValue()
	cfg.AI.CompatModel = strings.TrimSpace(s.compatModelInput.Value())
	cfg.AI.SavePath = strings.TrimSpace(s.savePathInput.Value())
	cfg.AI.MarkReadOnSummarize = s.markReadOnSummarize
	return cfg
}

func (s *Settings) setUpdateState(v settingsUpdateState) {
	s.update = v
	s.ensureSectionFieldVisible(ssUpdates)
}

func (s *Settings) takeAction() settingsAction {
	action := s.action
	s.action = settingsActionNone
	return action
}

func (s *Settings) setFocusedField(field settingsField) {
	if field != s.focusedField {
		s.endTextEdit(true)
	}
	s.focusedField = field
	s.sectionField[s.activeSection] = field
	s.applyFocus()
}

func (s *Settings) clearAITestFeedback() {
	s.aiTestError = ""
	s.aiTestOk = false
}

// draftAIConfig returns the AI section as it would be written by ApplyTo, for
// network validation before save.
func (s Settings) draftAIConfig() config.AIConfig {
	return config.AIConfig{
		Provider:            aiProviderIDs[s.providerIdx],
		OpenAIKey:           strings.TrimSpace(s.openaiInput.Value()),
		OpenAIModel:         strings.TrimSpace(s.openaiModelInput.Value()),
		ClaudeKey:           strings.TrimSpace(s.claudeInput.Value()),
		ClaudeModel:         claudeModelLabels[s.claudeModelIdx],
		GeminiKey:           strings.TrimSpace(s.geminiInput.Value()),
		GeminiModel:         strings.TrimSpace(s.geminiModelInput.Value()),
		OllamaURL:           strings.TrimSpace(s.ollamaURLInput.Value()),
		OllamaModel:         strings.TrimSpace(s.ollamaModelInput.Value()),
		CompatURL:           strings.TrimSpace(s.compatURLInput.Value()),
		CompatKey:           s.compatKeyValue(),
		CompatModel:         strings.TrimSpace(s.compatModelInput.Value()),
		SavePath:            strings.TrimSpace(s.savePathInput.Value()),
		MarkReadOnSummarize: s.markReadOnSummarize,
	}
}

func (s *Settings) setFocusedPane(pane settingsPaneFocus) {
	prev := s.focusedPane
	if pane != settingsPaneDetail || prev != pane {
		s.endTextEdit(true)
	}
	s.focusedPane = pane
	if pane == settingsPaneDetail && prev != settingsPaneDetail {
		field := sfBackToSections
		if s.activeSection == ssAI && s.providerIdx >= 1 && s.providerIdx <= 3 {
			field = sfAPIKey
		} else if s.activeSection == ssSupport && len(supportLinks) > 0 {
			field = supportOpenField(0)
		}
		s.focusedField = field
		s.sectionField[s.activeSection] = field
	}
	s.applyFocus()
}

func (s *Settings) setActiveSection(section settingsSection) {
	if section < 0 || section >= settingsSectionCount {
		return
	}
	s.activeSection = section
	if section != ssAbout {
		s.aboutGradientFrame = 0
		s.aboutRevealFrame = 0
		s.aboutRevealActive = false
		s.aboutWaveFrame = 0 // replay the intro next time About opens
	}
	if section != ssSupport {
		s.supportPulseFrame = 0
	}
	s.changelogScroll = 0
	s.ensureSectionFieldVisible(section)
	s.focusedField = s.sectionField[section]
	s.applyFocus()
}

// sectionListed reports whether a section is in the list on the left.
func sectionListed(section settingsSection) bool {
	return section != ssSupport || showSupportPage
}

func (s *Settings) nextSection() settingsSection {
	next := (s.activeSection + 1) % settingsSectionCount
	if !sectionListed(next) {
		next++ // About always follows
	}
	return next
}

func (s *Settings) prevSection() settingsSection {
	if s.activeSection == 0 {
		return settingsSectionCount - 1
	}
	prev := s.activeSection - 1
	if !sectionListed(prev) {
		prev--
	}
	return prev
}

func (s *Settings) ensureSectionFieldVisible(section settingsSection) {
	fields := s.sectionFields(section)
	if len(fields) == 0 {
		return
	}
	current := s.sectionField[section]
	for _, f := range fields {
		if f == current {
			return
		}
	}
	s.sectionField[section] = fields[0]
	if s.activeSection == section {
		s.focusedField = fields[0]
		s.applyFocus()
	}
}

// ── Focus management ──────────────────────────────────────────────────────────

func (s *Settings) applyFocus() {
	s.browserInput.Blur()
	s.downloadDirInput.Blur()
	s.retroBgInput.Blur()
	s.retroFgInput.Blur()
	s.retroAccentInput.Blur()
	s.readingWidthInput.Blur()
	s.sendDelayInput.Blur()
	s.sendMaxAttemptsInput.Blur()
	s.feedMaxBodyInput.Blur()
	s.openaiInput.Blur()
	s.openaiModelInput.Blur()
	s.claudeInput.Blur()
	s.claudeModelInput.Blur()
	s.geminiInput.Blur()
	s.geminiModelInput.Blur()
	s.ollamaURLInput.Blur()
	s.ollamaModelInput.Blur()
	s.savePathInput.Blur()

	if s.focusedPane != settingsPaneDetail || !s.textEditing {
		return
	}

	switch s.focusedField {
	case sfBrowser:
		s.browserInput.Focus()
	case sfDownloadDir:
		s.downloadDirInput.Focus()
	case sfReadingWidth:
		s.readingWidthInput.Focus()
	case sfSendMaxAttempts:
		s.sendMaxAttemptsInput.Focus()
	case sfSendDelay:
		s.sendDelayInput.Focus()
	case sfFeedMaxBody:
		s.feedMaxBodyInput.Focus()
	case sfAPIKey:
		switch s.providerIdx {
		case 1:
			s.openaiInput.Focus()
		case 2:
			s.claudeInput.Focus()
		case 3:
			s.geminiInput.Focus()
		}
	case sfOllamaURL:
		s.ollamaURLInput.Focus()
	case sfOllamaModel:
		s.ollamaModelInput.Focus()
	case sfCompatURL:
		s.compatURLInput.Focus()
	case sfCompatKey:
		s.compatKeyInput.Focus()
	case sfCompatModel:
		s.compatModelInput.Focus()
	case sfSavePath:
		s.savePathInput.Focus()
	case sfRetroBg:
		s.retroBgInput.Focus()
	case sfRetroFg:
		s.retroFgInput.Focus()
	case sfRetroAccent:
		s.retroAccentInput.Focus()
	}
}

func (s Settings) visibleFields() []settingsField {
	return s.sectionFields(s.activeSection)
}

// updateInstallActionsVisible is true when a release exists on the network that is newer than the running app.
func (s Settings) updateInstallActionsVisible() bool {
	u := s.update
	if u.latestVersion == "" {
		return false
	}
	return update.IsNewerVersion(u.latestVersion, u.currentVersion)
}

// updateNowActionVisible is true when an update can be installed from the app (not when a manual shell command is required).
func (s Settings) updateNowActionVisible() bool {
	return s.updateInstallActionsVisible() && s.update.manualCommand == ""
}

func (s Settings) sectionFields(section settingsSection) []settingsField {
	switch section {
	case ssDisplay:
		// Keep this order in lockstep with the ssDisplay case in viewSectionBody:
		// 2.0 rendering, Appearance, Terminal colors (retro themes), Message list,
		// Reading.
		fields := []settingsField{sfBackToSections, sfHTMLLayout, sfTheme}
		if isMatchSystem(s.themeName) {
			fields = append(fields, sfThemeLight, sfThemeDark)
		}
		fields = append(fields, sfDisplayDensity, sfPaneCorners, sfIcons, sfShowPaneHeaders, sfShowNeedsYou, sfShowWaiting, sfDateFormat, sfFocusLine, sfShadow, sfTransparent, sfSupportReminder, sfTagStyle, sfShowMessageTagsInHeader, sfTagColors, sfMailTags)
		if config.IsRetroTerminalTheme(s.themeName) {
			fields = append(fields, sfRetroBg, sfRetroFg, sfRetroAccent)
		}
		fields = append(fields, sfShowSender, sfAccountColorHighlight, sfThreadedConversations, sfConversationsOpen, sfConversationNewestParent, sfDefaultUnreadOnly, sfUnreadFirst, sfStarredFirst)
		fields = append(fields, sfReadingWidth, sfShowHeaders, sfMarkReadOnOpen, sfMarkReadOnFocus, sfActionableLinks, sfFilterLinks, sfImages)
		return fields
	case ssGeneral:
		// Keep this order in lockstep with the ssGeneral case in viewSectionBody.
		return []settingsField{sfBackToSections, sfBrowser, sfDownloadDir, sfConfirmQuit, sfNotifications, sfMouseSupport}
	case ssKeyboard:
		// Keep this order in lockstep with the ssKeyboard case in viewSectionBody.
		return []settingsField{sfBackToSections, sfKeymap, sfComposeVim, sfShortcuts, sfResetShortcuts}
	case ssEditor:
		return []settingsField{sfBackToSections, sfComposeWordWrap, sfReplyFocusBody, sfSyncDrafts, sfComposeSearchRegex, sfComposeSpell, sfSpellLang, sfSpellDictionary, sfSendDelay, sfSendMaxAttempts}
	case ssCLI:
		return []settingsField{sfBackToSections, sfCLIQuitAfterSend, sfCLISkipReview, sfCLISignature}
	case ssUpdates:
		if s.update.managed {
			fields := []settingsField{sfBackToSections}
			if s.update.manualCommand != "" {
				fields = append(fields, sfUpdateManualCommand)
			}
			return fields
		}
		fields := []settingsField{sfBackToSections, sfUpdateCheckOnStartup, sfUpdateCheckNow}
		if s.updateNowActionVisible() {
			fields = append(fields, sfUpdateInstallNow)
		}
		if s.updateInstallActionsVisible() {
			fields = append(fields, sfUpdateDismissVersion)
		}
		if s.update.manualCommand != "" {
			fields = append(fields, sfUpdateManualCommand)
		}
		if s.update.restartable {
			fields = append(fields, sfUpdateRestartNow)
		}
		return fields
	case ssAI:
		fields := []settingsField{sfBackToSections, sfProvider}
		switch s.providerIdx {
		case 1:
			fields = append(fields, sfAPIKey, sfOpenAIModel)
		case 2:
			fields = append(fields, sfAPIKey, sfClaudeModel)
		case 3:
			fields = append(fields, sfAPIKey, sfGeminiModel)
		case 4:
			fields = append(fields, sfOllamaURL, sfOllamaModel)
		case compatProviderIdx:
			fields = append(fields, sfCompatPreset, sfCompatURL, sfCompatKey, sfCompatModel)
		}
		fields = append(fields, sfTestAIConnection, sfSavePath, sfMarkReadOnSummarize)
		return fields
	case ssFilters:
		return []settingsField{sfBackToSections, sfFiltersEnabled, sfFiltersManage, sfFiltersBuild, sfFiltersDescribe, sfRetentionEnabled, sfRetentionManage, sfRetentionNew}
	case ssChangelog, ssPlugins:
		return []settingsField{sfBackToSections}
	case ssAdvanced:
		return []settingsField{sfBackToSections, sfViewLogs, sfFeedMaxBody}
	case ssSupport:
		fields := make([]settingsField, 0, len(supportLinks)*2)
		for i, link := range supportLinks {
			fields = append(fields, supportOpenField(i))
			if !link.NoCopy {
				fields = append(fields, supportCopyField(i))
			}
		}
		return fields

	case ssAbout:
		return []settingsField{sfBackToSections, sfAboutHeart, sfAboutSupport, sfAboutRepo, sfAboutIssues}
	default:
		return nil
	}
}

func supportOpenField(index int) settingsField {
	return sfSupportActionBase + settingsField(index*2)
}

func supportCopyField(index int) settingsField {
	return supportOpenField(index) + 1
}

func supportField(field settingsField) (index int, copyLink bool, ok bool) {
	offset := int(field - sfSupportActionBase)
	if offset < 0 || offset >= len(supportLinks)*2 {
		return 0, false, false
	}
	return offset / 2, offset%2 == 1, true
}

func settingsActionURL(action settingsAction) string {
	switch action {
	case settingsActionOpenRepo:
		return tideRepoURL
	case settingsActionOpenIssues:
		return tideIssuesURL
	case settingsActionSponsor:
		return sponsorOnceURL
	default:
		return ""
	}
}

func settingsAboutPulseCmd() tea.Cmd {
	return tea.Tick(settingsAboutPulsePeriod, func(time.Time) tea.Msg {
		return settingsAboutPulseMsg{}
	})
}

func (s Settings) backgroundBuilder(build func() tea.Cmd) tea.Cmd {
	return applyBackgroundBuilder(s.backgroundPolicy, build)
}

func (s Settings) aboutPulseCmd() tea.Cmd {
	if s.activeSection != ssAbout {
		return nil
	}
	return s.backgroundBuilder(settingsAboutPulseCmd)
}

func settingsSupportPulseCmd(period time.Duration) tea.Cmd {
	return tea.Tick(period, func(time.Time) tea.Msg {
		return settingsSupportPulseMsg{}
	})
}

func (s Settings) supportPulseCmd() tea.Cmd {
	if s.activeSection != ssSupport {
		return nil
	}
	return s.backgroundBuilder(func() tea.Cmd { return settingsSupportPulseCmd(s.supportPulsePeriod()) })
}

func (s Settings) decorativePulseCmd() tea.Cmd {
	if s.activeSection == ssAbout {
		return tea.Batch(s.aboutPulseCmd(), s.aboutWavePulseCmd())
	}
	return s.supportPulseCmd()
}

func (s Settings) aboutWavePulseCmd() tea.Cmd {
	if s.activeSection != ssAbout {
		return nil
	}
	return s.backgroundBuilder(settingsAboutWaveCmd)
}

func (s Settings) nextField() settingsField {
	fields := s.visibleFields()
	if len(fields) == 0 {
		return s.focusedField
	}
	for i, f := range fields {
		if f == s.focusedField {
			if i < len(fields)-1 {
				return fields[i+1]
			}
			return s.focusedField
		}
	}
	return fields[0]
}

func (s Settings) prevField() settingsField {
	fields := s.visibleFields()
	if len(fields) == 0 {
		return s.focusedField
	}
	for i, f := range fields {
		if f == s.focusedField {
			if i > 0 {
				return fields[i-1]
			}
			return s.focusedField
		}
	}
	return fields[len(fields)-1]
}

// isTextInput reports whether the focused text row is open for typing.
func (s Settings) isTextInput() bool {
	return s.focusedPane == settingsPaneDetail && s.textEditing && s.isTextField(s.focusedField)
}

// isTextField reports whether field is a typed row (text or number). The
// local server's Model row is one when there is no model list to pick from.
func (s Settings) isTextField(field settingsField) bool {
	switch field {
	case sfOllamaModel:
		return !s.localPicker()
	case sfBrowser, sfDownloadDir, sfFeedMaxBody, sfReadingWidth, sfSendDelay, sfSendMaxAttempts, sfOllamaURL, sfSavePath,
		sfRetroBg, sfRetroFg, sfRetroAccent, sfCompatURL, sfCompatKey, sfCompatModel:
		return true
	case sfAPIKey:
		return s.providerIdx >= 1 && s.providerIdx <= 3
	}
	return false
}

// focusedTextRow reports whether the highlighted row is a text row that is
// not open yet: enter opens it.
func (s Settings) focusedTextRow() bool {
	return s.focusedPane == settingsPaneDetail && !s.textEditing && s.isTextField(s.focusedField)
}

// inputFor is the text input behind a text row.
func (s *Settings) inputFor(field settingsField) *textinput.Model {
	switch field {
	case sfBrowser:
		return &s.browserInput
	case sfDownloadDir:
		return &s.downloadDirInput
	case sfReadingWidth:
		return &s.readingWidthInput
	case sfSendMaxAttempts:
		return &s.sendMaxAttemptsInput
	case sfSendDelay:
		return &s.sendDelayInput
	case sfFeedMaxBody:
		return &s.feedMaxBodyInput
	case sfAPIKey:
		switch s.providerIdx {
		case 1:
			return &s.openaiInput
		case 2:
			return &s.claudeInput
		case 3:
			return &s.geminiInput
		}
	case sfOllamaURL:
		return &s.ollamaURLInput
	case sfOllamaModel:
		if !s.localPicker() {
			return &s.ollamaModelInput
		}
	case sfCompatURL:
		return &s.compatURLInput
	case sfCompatKey:
		return &s.compatKeyInput
	case sfCompatModel:
		return &s.compatModelInput
	case sfSavePath:
		return &s.savePathInput
	case sfRetroBg:
		return &s.retroBgInput
	case sfRetroFg:
		return &s.retroFgInput
	case sfRetroAccent:
		return &s.retroAccentInput
	}
	return nil
}

// startTextEdit opens the focused text row for typing.
func (s *Settings) startTextEdit() {
	in := s.inputFor(s.focusedField)
	if in == nil || s.focusedPane != settingsPaneDetail {
		return
	}
	s.textEditing = true
	s.textEditOrig = in.Value()
	in.CursorEnd()
	s.applyFocus()
}

// endTextEdit closes the open text row. keep=false puts back the value it
// had when it was opened.
func (s *Settings) endTextEdit(keep bool) {
	if !s.textEditing {
		return
	}
	if !keep {
		if in := s.inputFor(s.focusedField); in != nil {
			in.SetValue(s.textEditOrig)
		}
	}
	s.textEditing = false
	s.textEditOrig = ""
	if s.focusedField == sfCompatURL {
		s.compatAddressChanged()
	}
	s.applyFocus()
}

func (s Settings) updateFocusedTextInput(msg tea.Msg) (Settings, tea.Cmd, bool) {
	s.clearAITestFeedback()
	var cmd tea.Cmd
	switch s.focusedField {
	case sfBrowser:
		s.browserInput, cmd = s.browserInput.Update(msg)
	case sfDownloadDir:
		s.downloadDirInput, cmd = s.downloadDirInput.Update(msg)
	case sfReadingWidth:
		s.readingWidthInput, cmd = s.readingWidthInput.Update(msg)
	case sfSendMaxAttempts:
		s.sendMaxAttemptsInput, cmd = s.sendMaxAttemptsInput.Update(msg)
	case sfSendDelay:
		s.sendDelayInput, cmd = s.sendDelayInput.Update(msg)
	case sfFeedMaxBody:
		s.feedMaxBodyInput, cmd = s.feedMaxBodyInput.Update(msg)
	case sfAPIKey:
		switch s.providerIdx {
		case 1:
			s.openaiInput, cmd = s.openaiInput.Update(msg)
		case 2:
			s.claudeInput, cmd = s.claudeInput.Update(msg)
		case 3:
			s.geminiInput, cmd = s.geminiInput.Update(msg)
		}
	case sfOllamaURL:
		s.ollamaURLInput, cmd = s.ollamaURLInput.Update(msg)
	case sfOllamaModel:
		s.ollamaModelInput, cmd = s.ollamaModelInput.Update(msg)
	case sfCompatURL:
		s.compatURLInput, cmd = s.compatURLInput.Update(msg)
	case sfCompatKey:
		s.compatKeyInput, cmd = s.compatKeyInput.Update(msg)
		s.compatKeyFor = s.compatURLInput.Value() // a key typed now is for this address
	case sfCompatModel:
		s.compatModelInput, cmd = s.compatModelInput.Update(msg)
	case sfSavePath:
		s.savePathInput, cmd = s.savePathInput.Update(msg)
	case sfRetroBg:
		s.retroBgInput, cmd = s.retroBgInput.Update(msg)
	case sfRetroFg:
		s.retroFgInput, cmd = s.retroFgInput.Update(msg)
	case sfRetroAccent:
		s.retroAccentInput, cmd = s.retroAccentInput.Update(msg)
	}
	return s, cmd, false
}

func selectedAIKeyFormat(value string) string {
	value = strings.TrimSpace(value)
	switch {
	case strings.HasPrefix(value, "sk-ant-"):
		return "Claude"
	case strings.HasPrefix(value, "AIza"):
		return "Gemini"
	case strings.HasPrefix(value, "sk-"):
		return "OpenAI"
	default:
		return ""
	}
}

func selectedAIKeyExpectation(providerIdx int) (providerName, expectedPrefix string) {
	switch providerIdx {
	case 1:
		return "OpenAI", "sk-"
	case 2:
		return "Claude", "sk-ant-"
	case 3:
		return "Gemini", "AIza"
	default:
		return "", ""
	}
}

func (s Settings) selectedAIKeyValue() string {
	switch s.providerIdx {
	case 1:
		return strings.TrimSpace(s.openaiInput.Value())
	case 2:
		return strings.TrimSpace(s.claudeInput.Value())
	case 3:
		return strings.TrimSpace(s.geminiInput.Value())
	default:
		return ""
	}
}

func (s Settings) selectedAIKeyValidation() (string, bool) {
	providerName, expectedPrefix := selectedAIKeyExpectation(s.providerIdx)
	if providerName == "" {
		return "", true
	}

	value := s.selectedAIKeyValue()
	if value == "" {
		return fmt.Sprintf("%s key is empty; expected %s", providerName, expectedPrefix), false
	}

	format := selectedAIKeyFormat(value)
	if format == "" {
		return fmt.Sprintf("%s keys usually start with %s", providerName, expectedPrefix), false
	}
	if format != providerName {
		return fmt.Sprintf("Looks like %s, but %s is selected.", format, providerName), false
	}
	return fmt.Sprintf("Format looks like %s", providerName), true
}

func (s Settings) focusedTextInputCursorPosition() int {
	switch s.focusedField {
	case sfBrowser:
		return s.browserInput.Position()
	case sfDownloadDir:
		return s.downloadDirInput.Position()
	case sfReadingWidth:
		return s.readingWidthInput.Position()
	case sfSendMaxAttempts:
		return s.sendMaxAttemptsInput.Position()
	case sfSendDelay:
		return s.sendDelayInput.Position()
	case sfFeedMaxBody:
		return s.feedMaxBodyInput.Position()
	case sfAPIKey:
		switch s.providerIdx {
		case 1:
			return s.openaiInput.Position()
		case 2:
			return s.claudeInput.Position()
		case 3:
			return s.geminiInput.Position()
		}
	case sfOllamaURL:
		return s.ollamaURLInput.Position()
	case sfOllamaModel:
		return s.ollamaModelInput.Position()
	case sfCompatURL:
		return s.compatURLInput.Position()
	case sfCompatKey:
		return s.compatKeyInput.Position()
	case sfCompatModel:
		return s.compatModelInput.Position()
	case sfSavePath:
		return s.savePathInput.Position()
	case sfRetroBg:
		return s.retroBgInput.Position()
	case sfRetroFg:
		return s.retroFgInput.Position()
	case sfRetroAccent:
		return s.retroAccentInput.Position()
	}
	return -1
}

func (s Settings) isPickerField() bool {
	switch s.focusedField {
	case sfProvider, sfDisplayDensity, sfPaneCorners, sfTagStyle, sfImages, sfTheme, sfThemeLight, sfThemeDark, sfDateFormat, sfKeymap, sfSpellLang,
		sfOpenAIModel, sfClaudeModel, sfGeminiModel, sfCompatPreset:
		return true
	case sfOllamaModel:
		return s.localPicker()
	}
	return false
}

// ── Update ────────────────────────────────────────────────────────────────────

func (s Settings) Update(msg tea.Msg, keys KeyMap) (Settings, tea.Cmd, bool) {
	s, cmd, done := s.updateInner(msg, keys)
	if !done {
		if lookup := s.startLocalLookupIfNeeded(); lookup != nil {
			cmd = tea.Batch(cmd, lookup)
		}
	}
	return s, cmd, done
}

func (s Settings) updateInner(msg tea.Msg, keys KeyMap) (Settings, tea.Cmd, bool) {
	if res, ok := msg.(LocalModelsMsg); ok {
		s.applyLocalModels(res)
		return s, nil, false
	}
	if _, ok := msg.(settingsSupportPulseMsg); ok {
		if s.activeSection != ssSupport {
			return s, nil, false
		}
		s.supportPulseFrame++
		return s, s.backgroundBuilder(func() tea.Cmd { return settingsSupportPulseCmd(s.supportPulsePeriod()) }), false
	}
	if _, ok := msg.(settingsAboutPulseMsg); ok {
		if s.activeSection != ssAbout {
			s.aboutGradientFrame = 0
			return s, nil, false
		}
		s.aboutGradientFrame++
		if s.aboutGradientFrame >= settingsAboutFrameReset {
			s.aboutGradientFrame = 0
		}
		if s.aboutRevealActive {
			s.aboutRevealFrame++
			if s.aboutRevealFrame >= settingsAboutRevealTotal {
				s.aboutRevealFrame = 0
				s.aboutRevealActive = false
			}
		}
		return s, s.backgroundBuilder(settingsAboutPulseCmd), false
	}
	if _, ok := msg.(settingsAboutWaveMsg); ok {
		if s.activeSection != ssAbout {
			s.aboutWaveFrame = 0
			return s, nil, false
		}
		s.aboutWaveFrame++
		if s.aboutWaveFrame >= settingsAboutWaveSettleFrame {
			// Settled: stop ticking until a keypress (handled below, via
			// setActiveSection's Up/Down cases) resumes it with a fresh
			// decorativePulseCmd.
			return s, nil, false
		}
		return s, s.backgroundBuilder(settingsAboutWaveCmd), false
	}

	if res, ok := msg.(AIValidateDoneMsg); ok {
		s.aiValidatePending = false
		if res.Err != nil {
			s.aiTestError = res.Err.Error()
			s.aiTestOk = false
		} else {
			s.aiTestError = ""
			s.aiTestOk = true
		}
		return s, nil, false
	}

	// Route cursor-blink ticks to the active text input.
	if _, ok := msg.(tea.KeyMsg); !ok {
		if s.isTextInput() {
			return s.updateFocusedTextInput(msg)
		}
		return s, nil, false
	}

	key := msg.(tea.KeyMsg)
	if s.discardConfirm {
		switch {
		case keyMatches(key, keys.Yes), keyMatches(key, keys.Confirm):
			return s.discardAndExit()
		case keyMatches(key, keys.Save):
			s.discardConfirm = false
			return s.saveAndExit()
		case keyMatches(key, keys.No), keyMatches(key, keys.Cancel):
			s.discardConfirm = false
		}
		return s, nil, false
	}
	// An open text row: enter keeps the edit, esc puts the old value back,
	// and typing goes into it. Arrows, tab and ctrl+s keep the edit and go
	// on as usual.
	if s.isTextInput() {
		switch key.Type {
		case tea.KeyEnter:
			s.endTextEdit(true)
			return s, nil, false
		case tea.KeyEsc:
			s.endTextEdit(false)
			return s, nil, false
		case tea.KeyRunes, tea.KeySpace, tea.KeyBackspace, tea.KeyDelete:
			return s.updateFocusedTextInput(msg)
		}
	}
	// A highlighted text row opens with enter.
	if s.focusedTextRow() && key.Type == tea.KeyEnter {
		s.startTextEdit()
		return s, nil, false
	}

	// Global: Save (ctrl+s, f2) saves immediately. Esc from detail keeps
	// edits in the settings model and moves back to categories; esc or q from
	// categories closes, asking first when there are unsaved changes.
	if keyMatches(key, keys.Save) {
		return s.saveAndExit()
	}
	switch key.String() {
	case "esc":
		if s.focusedPane == settingsPaneDetail {
			s.setFocusedPane(settingsPaneSidebar)
			return s, nil, false
		}
		return s.closeOrConfirm()
	case "q":
		if s.focusedPane != settingsPaneSidebar {
			break
		}
		return s.closeOrConfirm()
	}

	if s.focusedPane == settingsPaneSidebar {
		switch {
		case keyMatches(key, keys.Up):
			s.setActiveSection(s.prevSection())
			return s, s.decorativePulseCmd(), false
		case keyMatches(key, keys.Down):
			s.setActiveSection(s.nextSection())
			return s, s.decorativePulseCmd(), false
		case keyMatches(key, keys.Right), keyMatches(key, keys.Enter), keyMatches(key, keys.Tab):
			s.setFocusedPane(settingsPaneDetail)
			return s, nil, false
		default:
			return s, nil, false
		}
	}

	if s.isTextInput() && key.Type == tea.KeyLeft {
		if s.focusedTextInputCursorPosition() == 0 {
			s.setFocusedPane(settingsPaneSidebar)
			return s, nil, false
		}
		return s.updateFocusedTextInput(msg)
	}

	if !s.isTextInput() && !s.isPickerField() && keyMatches(key, keys.Left) {
		s.setFocusedPane(settingsPaneSidebar)
		return s, nil, false
	}

	// Tab / shift+tab navigate within the active section.
	switch {
	case keyMatches(key, keys.Tab):
		s.setFocusedField(s.nextField())
		return s, nil, false

	case key.String() == "shift+tab":
		s.setFocusedField(s.prevField())
		return s, nil, false
	}

	// Field-specific handling.
	if linkIndex, copyLink, ok := supportField(s.focusedField); ok {
		switch {
		case key.String() == "ctrl+c":
			s.supportLinkIndex = linkIndex
			s.action = settingsActionCopySupport
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.supportLinkIndex = linkIndex
			if copyLink {
				s.action = settingsActionCopySupport
			} else {
				s.action = settingsActionOpenSupport
			}
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false
	}

	if s.activeSection == ssChangelog && s.handleChangelogKey(key.String()) {
		return s, nil, false
	}

	if s.focusedField == sfOllamaModel && s.localPicker() {
		n := len(s.localModels)
		switch {
		case keyMatches(key, keys.Left):
			s.selectLocalModel((s.localModelIdx + n - 1) % n)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.selectLocalModel((s.localModelIdx + 1) % n)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false
	}

	switch s.focusedField {
	case sfBackToSections:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter), keyMatches(key, keys.Left):
			s.setFocusedPane(settingsPaneSidebar)
			return s, nil, false
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
			return s, nil, false
		case keyMatches(key, keys.Up):
			// Up from the back link stays put; it's the first focusable row.
			return s, nil, false
		}
		return s, nil, false

	case sfIcons:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.icons = !s.icons
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowPaneHeaders:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showPaneHeaders = !s.showPaneHeaders
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowMessageTagsInHeader:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showMessageTagsInHeader = !s.showMessageTagsInHeader
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowNeedsYou:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showNeedsYou = !s.showNeedsYou
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowWaiting:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showWaiting = !s.showWaiting
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfSpellLang:
		if keyMatches(key, keys.Left) {
			s.spellLangIdx = (s.spellLangIdx + len(spellLangs) - 1) % len(spellLangs)
			s.setFocusedField(sfSpellLang)
		} else if keyMatches(key, keys.Right) || keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.spellLangIdx = (s.spellLangIdx + 1) % len(spellLangs)
			s.setFocusedField(sfSpellLang)
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfDateFormat:
		if keyMatches(key, keys.Left) {
			s.dateFormatIdx = (s.dateFormatIdx + len(dateFormatLabels) - 1) % len(dateFormatLabels)
			s.setFocusedField(sfDateFormat)
		} else if keyMatches(key, keys.Right) || keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.dateFormatIdx = (s.dateFormatIdx + 1) % len(dateFormatLabels)
			s.setFocusedField(sfDateFormat)
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfDisplayDensity:
		switch {
		case keyMatches(key, keys.Left):
			s.layoutDensityIdx = (s.layoutDensityIdx + len(layoutDensityLabels) - 1) % len(layoutDensityLabels)
			s.setFocusedField(sfDisplayDensity)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.layoutDensityIdx = (s.layoutDensityIdx + 1) % len(layoutDensityLabels)
			s.setFocusedField(sfDisplayDensity)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfTagStyle:
		switch {
		case keyMatches(key, keys.Left):
			s.tagPickerIdx = (s.tagPickerIdx + len(tagAppearanceOptions) - 1) % len(tagAppearanceOptions)
			s.applyTagAppearanceSelection()
			s.setFocusedField(sfTagStyle)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.tagPickerIdx = (s.tagPickerIdx + 1) % len(tagAppearanceOptions)
			s.applyTagAppearanceSelection()
			s.setFocusedField(sfTagStyle)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfFiltersEnabled:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.filtersEnabled = !s.filtersEnabled
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfRetentionEnabled:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.retentionEnabled = !s.retentionEnabled
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfFiltersManage, sfFiltersBuild, sfFiltersDescribe, sfRetentionManage, sfRetentionNew:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = map[settingsField]settingsAction{
				sfFiltersManage:   settingsActionOpenFilters,
				sfFiltersBuild:    settingsActionBuildFilter,
				sfFiltersDescribe: settingsActionDescribeFilter,
				sfRetentionManage: settingsActionOpenRetention,
				sfRetentionNew:    settingsActionNewRetention,
			}[s.focusedField]
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfMailTags:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionMailTags
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
	case sfKeymap:
		step := 0
		switch {
		case keyMatches(key, keys.Left):
			step = len(keymaps) - 1
		case keyMatches(key, keys.Right) || keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			step = 1
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		if step != 0 {
			s.keymapIdx = (s.keymapIdx + step) % len(keymaps)
			s.keymapTouched = true
			s.countOwnKeys()
			s.setFocusedField(sfKeymap)
		}

	case sfTagColors, sfShortcuts, sfResetShortcuts:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionTagColors
			switch {
			case s.focusedField == sfShortcuts:
				s.action = settingsActionShortcuts
			case s.focusedField == sfResetShortcuts && s.ownKeyCount == 0:
				s.action = settingsActionNone
			case s.focusedField == sfResetShortcuts:
				s.action = settingsActionResetShortcuts
			}
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfPaneCorners:
		switch {
		case keyMatches(key, keys.Left):
			s.paneCornersIdx = (s.paneCornersIdx + len(paneCornersLabels) - 1) % len(paneCornersLabels)
			s.setFocusedField(sfPaneCorners)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.paneCornersIdx = (s.paneCornersIdx + 1) % len(paneCornersLabels)
			s.setFocusedField(sfPaneCorners)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfTheme:
		pt := PickableThemes()
		switch {
		case keyMatches(key, keys.Left):
			s.themeIdx = (s.themeIdx + len(pt) - 1) % len(pt)
			s.themeName = pt[s.themeIdx].Name
			s.themeTouched = true
			s.syncMaskedEchoChars()
			s.ensureSectionFieldVisible(ssDisplay)
			s.setFocusedField(sfTheme)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.themeIdx = (s.themeIdx + 1) % len(pt)
			s.themeName = pt[s.themeIdx].Name
			s.themeTouched = true
			s.syncMaskedEchoChars()
			s.ensureSectionFieldVisible(ssDisplay)
			s.setFocusedField(sfTheme)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfThemeLight, sfThemeDark:
		switch {
		case keyMatches(key, keys.Left):
			s.stepSystemSlot(s.focusedField, -1)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.stepSystemSlot(s.focusedField, 1)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfMarkReadOnOpen:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.markReadOnOpen = !s.markReadOnOpen
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfMarkReadOnFocus:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.markReadOnFocus = !s.markReadOnFocus
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfSupportReminder:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.supportReminder = !s.supportReminder
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfFocusLine:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.focusLine = !s.focusLine
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShadow:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.shadow = !s.shadow
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfTransparent:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.transparent = !s.transparent
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfAccountColorHighlight:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.accountColorHighlight = !s.accountColorHighlight
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowSender:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showSender = !s.showSender
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfThreadedConversations:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.threadedConversations = !s.threadedConversations
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfConversationsOpen:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.conversationsOpen = !s.conversationsOpen
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfConversationNewestParent:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.conversationNewestParent = !s.conversationNewestParent
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfDefaultUnreadOnly:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.defaultUnreadOnly = !s.defaultUnreadOnly
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfUnreadFirst:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.unreadFirst = !s.unreadFirst
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfStarredFirst:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.starredFirst = !s.starredFirst
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfActionableLinks:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.actionableLinks = !s.actionableLinks
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfImages:
		switch {
		case keyMatches(key, keys.Left), keyMatches(key, keys.Right), keyMatches(key, keys.Space), keyMatches(key, keys.Enter):
			s.imagesOff = !s.imagesOff
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfFilterLinks:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.filterLinks = !s.filterLinks
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfHTMLLayout:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.htmlLayout = !s.htmlLayout
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfConfirmQuit:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.confirmQuit = !s.confirmQuit
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfComposeVim:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.composeVim = !s.composeVim
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfComposeWordWrap:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.composeWordWrap = !s.composeWordWrap
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfReplyFocusBody:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.replyFocusBody = !s.replyFocusBody
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfSyncDrafts:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.syncDrafts = !s.syncDrafts
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfComposeSearchRegex:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.composeSearchRegex = !s.composeSearchRegex
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}
	case sfComposeSpell:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.composeSpell = !s.composeSpell
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfCLIQuitAfterSend:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.cliQuitAfterSend = !s.cliQuitAfterSend
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfCLISkipReview:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.cliSkipReview = !s.cliSkipReview
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfCLISignature:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.cliSignature = !s.cliSignature
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfShowHeaders:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.showHeaders = !s.showHeaders
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfNotifications:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.notifications = !s.notifications
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfMouseSupport:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.mouseSupport = !s.mouseSupport
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfMarkReadOnSummarize:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.markReadOnSummarize = !s.markReadOnSummarize
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfUpdateCheckOnStartup:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			s.updateCheckOnStartup = !s.updateCheckOnStartup
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfUpdateCheckNow:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionCheckUpdates
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfUpdateInstallNow:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionInstallUpdate
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfUpdateDismissVersion:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionDismissVersion
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfUpdateManualCommand:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.CopyText) || key.String() == "c":
			s.action = settingsActionCopyManualInstall
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfUpdateRestartNow:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionRestartAfterUpdate
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfAboutRepo:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionOpenRepo
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfAboutSupport:
		if keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) {
			if !showSupportPage {
				s.action = settingsActionSponsor
				break
			}
			s.setActiveSection(ssSupport)
			s.setFocusedPane(settingsPaneDetail)
			if len(supportLinks) > 0 {
				s.setFocusedField(supportOpenField(0))
			}
			return s, s.supportPulseCmd(), false
		} else if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
		} else if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
		}

	case sfAboutHeart:
		switch {
		case key.Type == tea.KeySpace || key.Type == tea.KeyEnter || keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.aboutRevealActive = true
			s.aboutRevealFrame = 0
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfSpellDictionary:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionSpellDictionary
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfViewLogs:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionViewLogs
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfAboutIssues:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			s.action = settingsActionOpenIssues
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfTestAIConnection:
		switch {
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter):
			if s.aiValidatePending {
				return s, nil, false
			}
			if s.providerIdx == 0 {
				s.aiTestError = "choose an AI provider first"
				s.aiTestOk = false
				return s, nil, false
			}
			if msg, ok := s.selectedAIKeyValidation(); !ok {
				s.aiTestError = msg
				s.aiTestOk = false
				return s, nil, false
			}
			s.aiValidatePending = true
			s.aiTestError = ""
			s.aiTestOk = false
			s.localProbed = false // look at the server's models again
			cfg := s.draftAIConfig()
			return s, validateAICredentialsCmd(cfg), false
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false

	case sfProvider:
		switch {
		case keyMatches(key, keys.Left):
			s.clearAITestFeedback()
			s.providerIdx = (s.providerIdx + len(aiProviderLabels) - 1) % len(aiProviderLabels)
			s.ensureSectionFieldVisible(ssAI)
			s.setFocusedField(sfProvider)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.clearAITestFeedback()
			s.providerIdx = (s.providerIdx + 1) % len(aiProviderLabels)
			s.ensureSectionFieldVisible(ssAI)
			s.setFocusedField(sfProvider)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}

	case sfCompatPreset:
		n := len(ai.CompatPresets)
		switch {
		case keyMatches(key, keys.Left):
			s.selectCompatPreset((s.compatPresetIdx + n - 1) % n)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.selectCompatPreset((s.compatPresetIdx + 1) % n)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false

	case sfOpenAIModel:
		switch {
		case keyMatches(key, keys.Left):
			s.openaiModelIdx = (s.openaiModelIdx + len(openaiModelLabels) - 1) % len(openaiModelLabels)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.openaiModelIdx = (s.openaiModelIdx + 1) % len(openaiModelLabels)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false

	case sfClaudeModel:
		switch {
		case keyMatches(key, keys.Left):
			s.claudeModelIdx = (s.claudeModelIdx + len(claudeModelLabels) - 1) % len(claudeModelLabels)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.claudeModelIdx = (s.claudeModelIdx + 1) % len(claudeModelLabels)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false

	case sfGeminiModel:
		switch {
		case keyMatches(key, keys.Left):
			s.geminiModelIdx = (s.geminiModelIdx + len(geminiModelLabels) - 1) % len(geminiModelLabels)
		case keyMatches(key, keys.Space) || keyMatches(key, keys.Enter) || keyMatches(key, keys.Right):
			s.geminiModelIdx = (s.geminiModelIdx + 1) % len(geminiModelLabels)
		case keyMatches(key, keys.Down):
			s.setFocusedField(s.nextField())
		case keyMatches(key, keys.Up):
			s.setFocusedField(s.prevField())
		}
		return s, nil, false

	case sfBrowser, sfDownloadDir, sfFeedMaxBody, sfReadingWidth, sfSendDelay, sfSendMaxAttempts, sfAPIKey, sfOllamaURL, sfOllamaModel, sfSavePath,
		sfRetroBg, sfRetroFg, sfRetroAccent, sfCompatURL, sfCompatKey, sfCompatModel:
		// Enter advances to next field; everything else goes to the text input.
		if keyMatches(key, keys.Enter) {
			s.setFocusedField(s.nextField())
			return s, nil, false
		}
		if keyMatches(key, keys.Up) {
			s.setFocusedField(s.prevField())
			return s, nil, false
		}
		if keyMatches(key, keys.Down) {
			s.setFocusedField(s.nextField())
			return s, nil, false
		}
		return s.updateFocusedTextInput(msg)
	}

	return s, nil, false
}

func (s Settings) saveAndExit() (Settings, tea.Cmd, bool) {
	s.shouldSave = true
	s.shouldExit = true
	return s, nil, true
}

// ── View ──────────────────────────────────────────────────────────────────────

func (s *Settings) View(width, height int, chrome managerChrome) string {
	return s.viewWithDetail(width, height, chrome, nil)
}

func (s *Settings) viewWithDetail(width, height int, chrome managerChrome, detail func(int, int) string) string {
	gap := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	hints := s.viewHints(width, chrome)
	bodyH := max(1, height-lipgloss.Height(gap)-lipgloss.Height(hints))
	body := s.viewSplit(width, bodyH, chrome, detail)

	return lipgloss.JoinVertical(lipgloss.Left, gap, body, hints)
}

func settingsSplitWidths(width int) (int, int) {
	leftW := clamp(width/4, 14, 18)
	if width-leftW-1 < 32 {
		leftW = max(14, width-33)
	}
	return leftW, max(18, width-leftW-1)
}

func (s *Settings) viewSplit(width, height int, chrome managerChrome, detail func(int, int) string) string {
	leftW, rightW := settingsSplitWidths(width)
	left := s.viewSectionsPane(leftW, height, chrome)
	var right string
	if detail != nil {
		right = detail(rightW, height)
	} else {
		right = s.viewSectionPane(rightW, height, chrome)
	}
	sepGlyph := "│"
	if chrome.plainUI {
		sepGlyph = "|"
	}
	sepLines := make([]string, height)
	for i := range sepLines {
		sepLines[i] = sepGlyph
	}
	separator := lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(chrome.border).
		Render(strings.Join(sepLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, separator, right)
}

func (s Settings) viewSectionsPane(width, height int, chrome managerChrome) string {
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	rows := make([]string, 0, settingsSectionCount*2)
	for i, label := range settingsSectionLabels {
		if !sectionListed(settingsSection(i)) {
			continue
		}
		selected := settingsSection(i) == s.activeSection
		subtitle := ""
		if settingsSection(i) == ssAI && s.providerIdx > 0 {
			subtitle = strings.ToLower(aiProviderLabels[s.providerIdx])
		}
		if i > 0 {
			rows = append(rows, blank)
		}
		rows = append(rows, markHit(settingsHitSection+strconv.Itoa(i), s.renderSectionNavRow(width, label, subtitle, selected, s.focusedPane == settingsPaneSidebar, chrome)))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, rows...)
	section := clampView(body, width, height, chrome.baseBg)
	return lipgloss.NewStyle().Width(width).Height(height).Background(chrome.baseBg).Render(section)
}

func (s *Settings) viewSectionPane(width, height int, chrome managerChrome) string {
	if s.activeSection == ssSupport || s.activeSection == ssAbout {
		s.detailHeight = height
		body := s.viewSectionBody(width, chrome)
		paneBg := s.sectionDetailBg(chrome)
		return lipgloss.NewStyle().Width(width).Height(height).Background(paneBg).
			Render(s.scrollSectionBody(body, width, height, paneBg))
	}
	s.detailHeight = height - 2 // title row + gap
	title := titleCaseSectionLabel(settingsSectionLabels[s.activeSection])
	body := s.viewSectionBody(width, chrome)
	titleBg := chrome.baseBg
	titleFg := chrome.accent
	if s.activeSection == ssAbout {
		titleBg = lipgloss.Color("#000000")
		titleFg = lipgloss.Color("#ffffff")
	}
	titleRow := softRail(chrome, s.focusedPane == settingsPaneDetail, titleBg) +
		lipgloss.NewStyle().Background(titleBg).Foreground(titleFg).Bold(true).Render(title)
	titleRow = padStyled(titleRow, width, titleBg)
	paneBg := s.sectionDetailBg(chrome)
	if s.activeSection == ssChangelog {
		s.changelogPage = max(1, height-2)
		s.changelogScroll = clamp(s.changelogScroll, 0, max(0, len(body.lines)-s.changelogPage))
	}
	headingGap := lipgloss.NewStyle().Background(paneBg).Width(width).Render("")
	bodyHeight := max(1, height-2)
	section := lipgloss.JoinVertical(lipgloss.Left, titleRow, headingGap, s.scrollSectionBody(body, width, bodyHeight, paneBg))
	return lipgloss.NewStyle().Width(width).Height(height).Background(paneBg).Render(section)
}

func (s Settings) sectionDetailBg(chrome managerChrome) lipgloss.Color {
	if s.activeSection == ssAbout {
		return lipgloss.Color("#000000")
	}
	return chrome.baseBg
}

func (s Settings) scrollSectionBody(body settingsSectionBody, width, height int, bg lipgloss.Color) string {
	if len(body.lines) == 0 {
		return clampView("", width, height, bg)
	}
	offset := 0
	if s.activeSection == ssChangelog {
		offset = clamp(s.changelogScroll, 0, max(0, len(body.lines)-height))
	} else if anchor, ok := body.anchors[s.focusedField]; ok {
		offset = settingsScrollOffset(len(body.lines), anchor, height)
	}
	end := min(len(body.lines), offset+height)
	return clampView(strings.Join(body.lines[offset:end], "\n"), width, height, bg)
}

func settingsScrollOffset(totalLines, anchorLine, height int) int {
	if totalLines <= height || height <= 0 {
		return 0
	}
	anchorLine = clamp(anchorLine, 0, totalLines-1)
	offset := anchorLine - height/2
	return clamp(offset, 0, totalLines-height)
}

func (s Settings) viewSectionBody(width int, chrome managerChrome) settingsSectionBody {
	// The About and Support pages are illustrations with fixed palettes; a
	// monochrome theme draws them in gray.
	mono := isMonochromeTheme(chrome.theme)
	if s.activeSection == ssAbout {
		var body settingsSectionBody
		if chrome.plainUI {
			body = s.renderAboutSection(width, chrome)
		} else {
			body = s.renderAboutOceanSection(width, chrome)
		}
		body = s.prependBackLink(body, width, chrome)
		if mono {
			body = body.grayscale()
		}
		return body
	}
	if s.activeSection == ssSupport {
		body := s.renderSupportSection(width, chrome)
		if mono {
			body = body.grayscale()
		}
		return body
	}
	if s.activeSection == ssChangelog {
		return s.renderChangelogSection(width, chrome)
	}

	b := newSettingsFormBuilder(s, width, chrome)
	b.addBackLink()
	switch s.activeSection {
	case ssDisplay:
		// Keep this order in lockstep with the ssDisplay case in sectionFields.
		b.addGroup("TideMail 2.0 rendering (testing)")
		b.addHint("Help test how TideMail 2.0 will draw email: with its columns, centering, buttons and readable colors. Report anything that looks wrong at github.com/allisonhere/tidemail/issues")
		b.addBlank()
		b.addToggle("New email layout (preview)", s.htmlLayout, sfHTMLLayout)
		b.addGroup("Appearance")
		b.addThemeSelector()
		b.addDensitySelector()
		b.addPaneCornersSelector()
		b.addToggle("Icons", s.icons, sfIcons)
		b.addToggle("Pane header bars", s.showPaneHeaders, sfShowPaneHeaders)
		b.addToggle("Needs You in sidebar", s.showNeedsYou, sfShowNeedsYou)
		b.addToggle("Waiting on Them in sidebar", s.showWaiting, sfShowWaiting)
		b.addDateFormatSelector()
		b.addToggle("Focus line", s.focusLine, sfFocusLine)
		b.addToggle("Modal drop shadow", s.shadow, sfShadow)
		b.addToggle("Transparent background", s.transparent, sfTransparent)
		b.addToggle("Support reminder", s.supportReminder, sfSupportReminder)
		b.addGroup("Message tags")
		b.addTagStyleSelector()
		b.addToggle("Show tags in message header", s.showMessageTagsInHeader, sfShowMessageTagsInHeader)
		b.addAction("Tag colors", "unset colors follow the theme", sfTagColors)
		b.addAction("Tag names and colors", "rename discovered tags and choose their colors by account", sfMailTags)
		if config.IsRetroTerminalTheme(s.themeName) {
			b.addGroup("Terminal colors")
			b.addInput("VT background (#rrggbb)", s.retroBgInput, sfRetroBg)
			b.addInput("VT foreground (#rrggbb)", s.retroFgInput, sfRetroFg)
			b.addInput("VT accent (#rrggbb)", s.retroAccentInput, sfRetroAccent)
		}
		b.addGroup("Message list")
		b.addToggle("Show sender", s.showSender, sfShowSender)
		b.addToggle("Highlight in account color", s.accountColorHighlight, sfAccountColorHighlight)
		b.addToggle("Threaded conversations", s.threadedConversations, sfThreadedConversations)
		b.addToggle("Conversations start open", s.conversationsOpen, sfConversationsOpen)
		b.addFieldHint(sfConversationsOpen, "Show every message of a conversation in the list. Enter on its first row closes or opens one.")
		b.addToggle("Newest message is the parent", s.conversationNewestParent, sfConversationNewestParent)
		b.addFieldHint(sfConversationNewestParent, "With conversations grouped, the conversation row shows its newest message and children run newest to oldest. Off: the row shows the oldest message and children run oldest to newest. The list order of conversations does not change.")
		b.addToggle("Default to unread only", s.defaultUnreadOnly, sfDefaultUnreadOnly)
		b.addToggle("Unread first", s.unreadFirst, sfUnreadFirst)
		b.addToggle("Starred first", s.starredFirst, sfStarredFirst)
		b.addGroup("Reading")
		b.addInput("Reading width (columns)", s.readingWidthInput, sfReadingWidth)
		b.addToggle("Show email headers", s.showHeaders, sfShowHeaders)
		b.addToggle("Mark read on open", s.markReadOnOpen, sfMarkReadOnOpen)
		b.addToggle("Mark read on focus", s.markReadOnFocus, sfMarkReadOnFocus)
		b.addToggle("Actionable article links", s.actionableLinks, sfActionableLinks)
		b.addToggle("Filter links from articles", s.filterLinks, sfFilterLinks)
		b.markAnchor(sfImages)
		b.addLine(s.renderImagesSelector(b.width, b.chrome))
		b.addFieldHint(sfImages, s.fieldHint(sfImages))
		if !s.imagesSupported {
			b.addFieldHintMarked(sfImages, "Terminal: inline images unsupported; using text placeholders.",
				imageSupportMarker(b.chrome.plainUI, aiConnectionError), b.chrome.errorFg)
		} else if ThemeUsesASCII(s.themeName) {
			b.addFieldHintMarked(sfImages, "Plain theme: using text placeholders.",
				imageSupportMarker(b.chrome.plainUI, aiConnectionIdle), b.chrome.pendingFg)
		} else {
			b.addFieldHintMarked(sfImages, "Terminal: inline images supported.",
				imageSupportMarker(b.chrome.plainUI, aiConnectionSuccess), b.chrome.successFg)
		}

	case ssGeneral:
		// Keep this order in lockstep with the ssGeneral case in sectionFields.
		b.addGroup("Files and links")
		b.addInput("Browser command", s.browserInput, sfBrowser)
		b.addInput("Downloads folder", s.downloadDirInput, sfDownloadDir)
		b.addBlank()
		b.addGroup("Behavior")
		b.addToggle("Confirm before quitting", s.confirmQuit, sfConfirmQuit)
		b.addToggle("Desktop notifications", s.notifications, sfNotifications)
		b.addToggle("Mouse support", s.mouseSupport, sfMouseSupport)

	case ssKeyboard:
		// Keep this order in lockstep with the ssKeyboard case in sectionFields.
		b.addControl("Keymap", sfKeymap, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 18), keymaps[s.keymapIdx].label, s.focusedField == sfKeymap, b.chrome))
		b.addFieldHint(sfKeymap, keymaps[s.keymapIdx].hint)
		if s.keysLeftOut != "" {
			b.addFieldHint(sfKeymap, "Without a key, because you use it yourself: "+s.keysLeftOut+".")
		}
		b.addBlank()
		b.addToggle("Vim keys in compose", s.composeVim, sfComposeVim)
		b.addFieldHint(sfComposeVim, "Vim editing while you write, with either keymap.")
		b.addBlank()
		b.addGroup("Your own shortcuts")
		b.addAction("Change shortcuts", s.ownKeysText("change any key, and see which are free"), sfShortcuts)
		restore := "you haven't changed any"
		if s.ownKeyCount > 0 {
			restore = "go back to the keymap's own"
		}
		b.addAction("Restore defaults", restore, sfResetShortcuts)

	case ssEditor:
		b.addGroup("Compose")
		b.addToggle("Wrap at word boundaries", s.composeWordWrap, sfComposeWordWrap)
		b.addFieldHint(sfComposeWordWrap, "Wraps compose text between words instead of mid-word. Display only; your message text is not changed.")
		b.addToggle("Reply opens in the body", s.replyFocusBody, sfReplyFocusBody)
		b.addFieldHint(sfReplyFocusBody, "Reply and Reply All start with the caret in the message body, above the quote, instead of on the first header field. Forward still starts at To.")
		b.addToggle("Sync drafts to the server", s.syncDrafts, sfSyncDrafts)
		b.addFieldHint(sfSyncDrafts, "Saves your drafts to the account's Drafts folder, so Gmail and your other devices show them. Drafts set to PGP sign or encrypt are never uploaded.")
		b.addToggle("Advanced regex search", s.composeSearchRegex, sfComposeSearchRegex)
		b.addFieldHint(sfComposeSearchRegex, "Shows an optional Regex toggle in compose Find. Searches stay literal until you enable it in the search bar.")
		b.addToggle("Spell check in compose"+strings.ToUpper(inParens(" ", shownKeys.SpellCheck)), s.composeSpell, sfComposeSpell)
		b.addControl("Spell check language", sfSpellLang, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 18), spellLangs[s.spellLangIdx].label, s.focusedField == sfSpellLang, b.chrome))
		b.addAction("Personal dictionary", "view, add, or remove words you taught spell check", sfSpellDictionary)
		b.addInput("Send delay (seconds)", s.sendDelayInput, sfSendDelay)
		b.addInput("Maximum send attempts", s.sendMaxAttemptsInput, sfSendMaxAttempts)

	case ssCLI:
		b.addGroup("Interactive CLI")
		b.addToggle("Quit after send or draft", s.cliQuitAfterSend, sfCLIQuitAfterSend)
		b.addToggle("Skip review step", s.cliSkipReview, sfCLISkipReview)
		b.addToggle("Include signature by default", s.cliSignature, sfCLISignature)
		b.addBlank()
		b.addHint("Applies to the interactive tidemail cli menu and wizard only. Scripted commands, --json, and agent runs ignore these.")

	case ssUpdates:
		b.addGroup("Updates")
		b.addValue("Current version", s.update.currentVersion, false)
		if s.update.managed {
			b.addValue("Status", s.update.statusLabel(), false)
			b.addHint("Your package manager delivers TideMail updates. Update with:")
			if s.update.manualCommand != "" {
				focused := s.focusedField == sfUpdateManualCommand
				b.markAnchor(sfUpdateManualCommand)
				for _, line := range s.manualInstallCommandLines(b.width, s.update.manualCommand, focused, chrome) {
					b.addLine(line)
				}
				if hint := s.fieldHint(sfUpdateManualCommand); hint != "" {
					b.addFieldHint(sfUpdateManualCommand, hint)
				}
				b.addBlank()
			}
			break
		}
		b.addToggle("Check on startup", s.updateCheckOnStartup, sfUpdateCheckOnStartup)
		if !s.update.lastChecked.IsZero() {
			b.addValue("Last checked", relativeTime(s.update.lastChecked), false)
		}
		b.addAction("Check now", "", sfUpdateCheckNow)
		if s.update.latestVersion != "" {
			b.addValue("Latest version", s.update.latestVersion, false)
		}
		if !s.update.publishedAt.IsZero() {
			b.addValue("Published", s.update.publishedAt.Format("Jan 2, 2006"), false)
		}
		b.addValue("Status", s.update.statusLabel(), false)
		if s.update.summary != "" {
			summaryIndent := "  "
			sumW := max(1, b.contentW-lipgloss.Width(summaryIndent))
			sumLines := wrapShellCommand(s.update.summary, sumW)
			hintStyle := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted)
			for _, sl := range sumLines {
				b.addLine(hintStyle.Width(b.contentW).Render(summaryIndent + sl))
			}
			b.addBlank()
		}
		if s.updateNowActionVisible() {
			b.addAction("Update now", "Update now", sfUpdateInstallNow)
		}
		if s.updateInstallActionsVisible() {
			b.addAction("Ignore", "", sfUpdateDismissVersion)
		}
		if s.update.manualCommand != "" {
			focused := s.focusedField == sfUpdateManualCommand
			b.markAnchor(sfUpdateManualCommand)
			for _, line := range s.manualInstallCommandLines(b.width, s.update.manualCommand, focused, chrome) {
				b.addLine(line)
			}
			if hint := s.fieldHint(sfUpdateManualCommand); hint != "" {
				b.addFieldHint(sfUpdateManualCommand, hint)
			}
			b.addBlank()
		}
		if s.update.restartable {
			b.addAction("Restart now", "launch updated TideMail", sfUpdateRestartNow)
		}

	case ssAI:
		b.addAISection()

	case ssFilters:
		b.addFiltersSection()

	case ssPlugins:
		if !s.pluginsAvailable {
			b.addHint("No plugins installed.")
		}

	case ssAdvanced:
		b.addAdvancedSection()

	}

	if len(b.body.lines) == 0 {
		b.body.lines = append(b.body.lines, b.blank)
	}

	return b.body
}

// renderSupportSection stretches the dotted frame through the detail pane and
// carries the existing form anchors through the added spacing for keyboard focus.
func (s Settings) renderSupportSection(width int, chrome managerChrome) settingsSectionBody {
	plain := chrome.plainUI || ThemeUsesASCII(s.themeName)
	if !plain {
		return s.renderSupportCafeSection(width)
	}
	dot := "·"
	if plain {
		dot = "."
	}
	coffee := "☕"
	if plain {
		coffee = "[_]"
	}
	sideW := max(2, lipgloss.Width(coffee))
	if width < sideW*2+8 {
		b := newSettingsFormBuilder(s, width, chrome)
		b.addSupportSection()
		return b.body
	}

	innerW := width - sideW*2
	b := newSettingsFormBuilder(s, innerW, chrome)
	gaps := b.addSupportSection()
	available := max(0, s.detailHeight)
	extra := max(0, available-len(b.body.lines)-2) // top and bottom border
	spacers := make(map[int]int, len(gaps))
	for i, row := range gaps {
		spacers[row] = extra / len(gaps)
		if i < extra%len(gaps) {
			spacers[row]++
		}
	}
	content := make([]string, 0, len(b.body.lines)+extra)
	for row, line := range b.body.lines {
		content = append(content, line)
		for range spacers[row] {
			content = append(content, b.blank)
		}
	}
	frame := make([]string, 0, len(content)+2)
	for row := 0; row < len(content)+2; row++ {
		inner := ""
		if row > 0 && row <= len(content) {
			inner = content[row-1]
		}
		frame = append(frame, s.renderSupportFrameRow(width, len(content)+2, sideW, row, inner, dot, plain, chrome))
	}

	anchors := make(map[settingsField]int, len(b.body.anchors))
	for field, row := range b.body.anchors {
		shift := 0
		for gapRow, count := range spacers {
			if gapRow < row {
				shift += count
			}
		}
		anchors[field] = 1 + row + shift // top border and added spacing
	}
	return settingsSectionBody{lines: frame, anchors: anchors}
}

type supportBorderPoint struct {
	row, col, direction int
}

// supportBorderPointAt walks clockwise around the frame. Each position has
// enough horizontal room for the coffee cup, including on the vertical sides.
func supportBorderPointAt(step, width, height, sideW int) supportBorderPoint {
	topLen := width - sideW + 1
	sideLen := height - 2
	period := 2 * (topLen + sideLen)
	step %= period
	switch {
	case step < topLen:
		return supportBorderPoint{0, step, 0} // right
	case step < topLen+sideLen:
		return supportBorderPoint{1 + step - topLen, width - sideW, 1} // down
	case step < topLen*2+sideLen:
		return supportBorderPoint{height - 1, width - sideW - (step - topLen - sideLen), 2} // left
	default:
		return supportBorderPoint{height - 2 - (step - topLen*2 - sideLen), 0, 3} // up
	}
}

func (s Settings) renderSupportFrameRow(width, height, sideW, row int, inner, dot string, plain bool, chrome managerChrome) string {
	bg := chrome.baseBg
	dotStyle := lipgloss.NewStyle().Background(bg).Foreground(readableText(lipgloss.Color("#ffffff"), bg, 3))
	pacStyle := lipgloss.NewStyle().Background(bg).Foreground(accentReadableOn(supportPacmanYellow, bg, 3))
	coffeeStyle := lipgloss.NewStyle().Background(bg)
	period := 2 * (width - sideW + 1 + height - 2)
	pacStep := s.supportPulseFrame % period
	gap := min(8, period/3)
	pac := supportBorderPointAt(pacStep, width, height, sideW)
	cup := supportBorderPointAt((pacStep+gap)%period, width, height, sideW)
	pacGlyphs := [...]string{"𜱭", "𜱮", "𜱫", "𜱬"}
	pacGlyph, cupGlyph := pacGlyphs[pac.direction], "☕"
	if plain {
		pacGlyph, cupGlyph = "C", "[_]"
	}
	type sprite struct {
		col   int
		glyph string
		style lipgloss.Style
	}
	sprites := make([]sprite, 0, 2)
	if pac.row == row {
		sprites = append(sprites, sprite{pac.col, pacGlyph, pacStyle})
	}
	if cup.row == row {
		sprites = append(sprites, sprite{cup.col, cupGlyph, coffeeStyle})
	}
	if row == 0 || row == height-1 {
		if len(sprites) == 2 && sprites[0].col > sprites[1].col {
			sprites[0], sprites[1] = sprites[1], sprites[0]
		}
		var out strings.Builder
		col := 0
		for _, sp := range sprites {
			if sp.col < col {
				continue
			}
			out.WriteString(dotStyle.Render(strings.Repeat(dot, sp.col-col)))
			out.WriteString(sp.style.Render(sp.glyph))
			col = sp.col + lipgloss.Width(sp.glyph)
		}
		out.WriteString(dotStyle.Render(strings.Repeat(dot, width-col)))
		return out.String()
	}
	left := dotStyle.Render(dot) + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", sideW-1))
	right := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", sideW-1)) + dotStyle.Render(dot)
	for _, sp := range sprites {
		if sp.col == 0 {
			left = padStyled(sp.style.Render(sp.glyph), sideW, bg)
		} else {
			right = padStyled(sp.style.Render(sp.glyph), sideW, bg)
		}
	}
	return left + padStyled(inner, width-sideW*2, bg) + right
}

func (b *settingsFormBuilder) addSupportSection() []int {
	gaps := make([]int, 0, 8)
	markGap := func() { gaps = append(gaps, len(b.body.lines)-1) }
	b.addSupportCentered("Support Tidemail", b.chrome.accent, true)
	markGap()
	b.addSupportCentered("Tidemail is free and open source.", b.chrome.text, false)
	markGap()
	b.addSupportCentered("If it makes email a little better for you,", b.chrome.muted, false)
	b.addSupportCentered("you can support continued development.", b.chrome.muted, false)
	markGap()
	for i, link := range supportLinks {
		if link.Pitch != "" {
			b.addSupportCentered(link.Pitch, b.chrome.muted, false)
			markGap()
		}
		label := link.Name
		if link.Icon != "" && !ThemeUsesASCII(b.s.themeName) {
			label = link.Icon + " " + label
		}
		b.addSupportCentered(label, b.chrome.accent, true)
		markGap()
		b.markAnchor(supportOpenField(i))
		buttons, copyRow := b.s.renderSupportButtons(link, i, b.width, b.chrome)
		if !link.NoCopy {
			b.body.anchors[supportCopyField(i)] = len(b.body.lines) + copyRow
		}
		for _, line := range strings.Split(buttons, "\n") {
			b.addLine(line)
		}
		markGap()
		b.addSupportCentered(link.URL, b.chrome.muted, false)
		markGap()
	}
	b.addLine(b.s.renderSupportThanks(b.contentW, b.chrome))
	markGap()
	b.addLine(b.s.renderSupportHeart(b.contentW, b.chrome))
	b.addBlank() // keep one quiet row below the heart and above the border
	return gaps
}

func (b *settingsFormBuilder) addSupportCentered(label string, fg lipgloss.Color, bold bool) {
	style := lipgloss.NewStyle().Background(b.chrome.baseBg).Foreground(fg).Bold(bold).
		Width(b.contentW).Align(lipgloss.Center)
	for _, line := range wrapShellCommand(label, b.contentW) {
		b.addLine(style.Render(line))
	}
}

func (s Settings) renderSupportButtons(link SupportLink, index, width int, chrome managerChrome) (string, int) {
	if width < 4 {
		return truncate("Open / Copy", width), 0
	}
	openW := min(18, width-2)
	copyW := min(11, width-2)
	label := link.Button
	if label == "" {
		label = cafeBuyLabel
	}
	openBtn := renderSettingsLinkButton(label, openW, s.focusedField == supportOpenField(index), chrome.baseBg, chrome)
	openBtn = markHitLines(settingsHitButton+strconv.Itoa(int(supportOpenField(index))), openBtn)
	if link.NoCopy {
		return lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Align(lipgloss.Center).Render(openBtn), 0
	}
	copyBtn := renderSettingsLinkButton("Copy link", copyW, s.focusedField == supportCopyField(index), chrome.baseBg, chrome)
	copyBtn = markHitLines(settingsHitButton+strconv.Itoa(int(supportCopyField(index))), copyBtn)
	gap := lipgloss.NewStyle().Background(chrome.baseBg).Width(2).Height(lipgloss.Height(openBtn)).Render("")
	line := lipgloss.JoinHorizontal(lipgloss.Center, openBtn, gap, copyBtn)
	if lipgloss.Width(line) <= width {
		return lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Align(lipgloss.Center).Render(line), 0
	}
	openLine := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Align(lipgloss.Center).Render(openBtn)
	copyLine := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Align(lipgloss.Center).Render(copyBtn)
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	return lipgloss.JoinVertical(lipgloss.Left, openLine, blank, copyLine), lipgloss.Height(openBtn) + 1
}

func (s Settings) renderSupportHeart(width int, chrome managerChrome) string {
	if chrome.plainUI || ThemeUsesASCII(s.themeName) {
		return lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.errorFg).
			Width(width).Align(lipgloss.Center).Render("<3")
	}
	frames := [...]string{"  ♥  ", " · ♥ · ", "✦  ♥  ✦", " · ♥ · ", "  ♥  ", "  ♥  ", "  ♥  ", "  ♥  "}
	frame := s.supportPulseFrame % len(frames)
	color := chrome.errorFg
	if frame >= 4 {
		color = accentReadableOn(mixColors(chrome.errorFg, chrome.baseBg, 0.35), chrome.baseBg, 3)
	}
	return lipgloss.NewStyle().Background(chrome.baseBg).Foreground(color).Bold(frame == 2).
		Width(width).Align(lipgloss.Center).Render(frames[frame])
}

func (s Settings) renderSupportThanks(width int, chrome managerChrome) string {
	label := "Thank you for supporting Tidemail -allie"
	if lipgloss.Width(label) > width {
		label = "Thanks -allie"
	}
	return lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).
		Width(width).Align(lipgloss.Center).Render(truncate(label, width))
}

type settingsFormBuilder struct {
	s          Settings
	width      int
	contentW   int
	labelW     int
	hintIndent string
	chrome     managerChrome
	ind        lipgloss.Style
	blank      string
	body       settingsSectionBody
	// nextHit marks the next line added (the anchored field's row) for
	// mouse clicks; see markAnchor.
	nextHit string
}

func newSettingsFormBuilder(s Settings, width int, chrome managerChrome) settingsFormBuilder {
	contentW := max(1, width)
	labelW := formLabelWidth(contentW)
	return settingsFormBuilder{
		s:          s,
		width:      width,
		contentW:   contentW,
		labelW:     labelW,
		hintIndent: "",
		chrome:     chrome,
		ind:        lipgloss.NewStyle().Background(chrome.baseBg).Width(width),
		blank:      lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(""),
		body:       settingsSectionBody{anchors: make(map[settingsField]int)},
	}
}

func (b *settingsFormBuilder) addLine(line string) {
	line = b.ind.Render(line)
	if b.nextHit != "" {
		line = markHit(b.nextHit, line)
		b.nextHit = ""
	}
	b.body.lines = append(b.body.lines, line)
}

func (b *settingsFormBuilder) addHint(text string) {
	for _, line := range renderFormHintLines(b.hintIndent+text, b.contentW, b.chrome, false) {
		b.addLine(line)
	}
}

func (b *settingsFormBuilder) addFieldHint(field settingsField, text string) {
	for _, line := range renderFormHintLines(b.hintIndent+text, b.contentW, b.chrome, b.s.focusedField == field) {
		b.addLine(line)
	}
}

// addFieldHintMarked renders a field hint whose leading marker carries a
// semantic color. Focus brightens the body without changing the marker.
func (b *settingsFormBuilder) addFieldHintMarked(field settingsField, text, marker string, markerFg lipgloss.Color) {
	for _, line := range renderFormHintLinesColored(b.hintIndent+text, b.contentW, b.chrome, marker, markerFg, b.s.focusedField == field) {
		b.addLine(line)
	}
}

func (b *settingsFormBuilder) addBlank() {
	b.nextHit = ""
	b.body.lines = append(b.body.lines, b.blank)
}

// markAnchor records where field's row starts and marks that row so a click
// focuses the field.
func (b *settingsFormBuilder) markAnchor(field settingsField) {
	b.markAnchorKind(field, settingsHitField)
}

// markAnchorKind is markAnchor for a row whose click also acts: a toggle row
// flips on the first click.
func (b *settingsFormBuilder) markAnchorKind(field settingsField, kind string) {
	b.body.anchors[field] = len(b.body.lines)
	b.nextHit = kind + strconv.Itoa(int(field))
}

func (b *settingsFormBuilder) addBackLink() {
	b.markAnchor(sfBackToSections)
	b.addLine(b.s.renderBackLinkRow(b.s.focusedField == sfBackToSections, b.width, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addGroup(label string) {
	b.addLine(renderSoftGroupTitle(label, b.contentW, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addControl(label string, field settingsField, control string) {
	b.markAnchor(field)
	b.addLine(renderSoftRow(label, b.s.focusedField == field, control, b.contentW, b.labelW, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addToggle(label string, on bool, field settingsField) {
	focused := b.s.focusedField == field
	b.markAnchorKind(field, settingsHitToggle)
	b.addLine(b.s.renderToggle(label, on, focused, b.width, b.chrome))
	if hint := b.s.fieldHint(field); hint != "" {
		b.addFieldHint(field, hint)
	}
	b.addBlank()
}

func (b *settingsFormBuilder) addInput(label string, input textinput.Model, field settingsField) {
	focused := b.s.focusedField == field
	rowFieldW := max(1, b.contentW-b.labelW)
	fieldW := b.s.textRowWidth(field, b.contentW)
	control := renderInsetControl(renderTextInput(input, fieldW, focused, false, b.chrome), rowFieldW, 2, b.chrome)
	b.markAnchor(field)
	b.addLine(renderSoftRow(label, focused, control, b.contentW, b.labelW, b.chrome))
	if hint := b.s.fieldHint(field); hint != "" {
		b.addFieldHint(field, hint)
	}
	b.addBlank()
}

func (b *settingsFormBuilder) addBareInput(input textinput.Model, field settingsField) {
	focused := b.s.focusedField == field
	inputW := b.s.textRowWidth(field, b.contentW)
	b.markAnchor(field)
	b.addLine(renderInsetControl(renderTextInput(input, inputW, focused, false, b.chrome), b.contentW, 2, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addValue(label, value string, focused bool) {
	if value == "" {
		return
	}
	b.addLine(b.s.renderValueRow(label, value, focused, b.width, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addAction(label, hint string, field settingsField) {
	focused := b.s.focusedField == field
	b.markAnchor(field)
	b.addLine(b.s.renderActionRow(label, hint, focused, b.width, b.chrome))
	b.addBlank()
}

func (b *settingsFormBuilder) addThemeSelector() {
	b.markAnchor(sfTheme)
	b.addLine(b.s.renderThemeSelector(b.width, b.chrome))
	switch name := pickableThemeNameAt(b.s.themeIdx); {
	case isMatchOmarchy(name):
		if name := currentOmarchyThemeName(); name != "" {
			b.addFieldHint(sfTheme, "following Omarchy: "+name+" (updates live, contrast-corrected)")
		} else {
			b.addFieldHint(sfTheme, "Omarchy theme not found — using "+config.DefaultConfig().Theme)
		}
	case isMatchSystem(name):
		b.addFieldHint(sfTheme, systemThemeHint())
		for _, field := range []settingsField{sfThemeLight, sfThemeDark} {
			b.markAnchor(field)
			b.addLine(b.s.renderSystemSlotSelector(field, b.width, b.chrome))
		}
	}
	b.addBlank()
}

// systemThemeHint describes what match-system is following right now.
func systemThemeHint() string {
	switch scheme := currentSystemScheme(); scheme {
	case appearance.Unknown:
		return "desktop light/dark preference unavailable — using the dark theme"
	default:
		mode := "dark"
		if scheme.PrefersLight() {
			mode = "light"
		}
		return "following the desktop light/dark setting (now " + mode + "); switches live"
	}
}

func (b *settingsFormBuilder) addDensitySelector() {
	b.markAnchor(sfDisplayDensity)
	b.addLine(b.s.renderDensitySelector(b.width, b.chrome))
	if hint := b.s.fieldHint(sfDisplayDensity); hint != "" {
		b.addFieldHint(sfDisplayDensity, hint)
	}
	b.addBlank()
}

func (b *settingsFormBuilder) addPaneCornersSelector() {
	b.markAnchor(sfPaneCorners)
	b.addLine(b.s.renderPaneCornersSelector(b.width, b.chrome))
	if hint := b.s.fieldHint(sfPaneCorners); hint != "" {
		b.addFieldHint(sfPaneCorners, hint)
	}
	b.addBlank()
}

func (b *settingsFormBuilder) addTagStyleSelector() {
	b.markAnchor(sfTagStyle)
	b.addLine(b.s.renderTagStyleSelector(b.width, b.chrome))
	if hint := b.s.fieldHint(sfTagStyle); hint != "" {
		b.addFieldHint(sfTagStyle, hint)
	}
	b.addBlank()
}

// renderTagPicker shows the option name and a live preview so cycling left or
// right makes every style and pill shape explicit.
func renderTagPicker(width int, label, style, ends string, icons, focused bool, chrome managerChrome) string {
	chevrons := chrome.softChevrons()
	chevronW := lipgloss.Width(chevrons) + 1
	valueBg, chevronFg := chrome.baseBg, chrome.muted
	if focused {
		valueBg, chevronFg = chrome.fieldBg, chrome.accent
	}
	base := lipgloss.NewStyle().Background(valueBg)
	room := max(1, width-chevronW-1)
	value := base.Render(" ") + base.Foreground(chrome.text).Bold(focused).Render(label) + base.Render("  ") + renderTagExample(style, ends, icons, valueBg)
	value = truncateStyled(value, room, valueBg)
	gap := max(1, width-lipgloss.Width(value)-chevronW)
	return value +
		lipgloss.NewStyle().Background(chrome.baseBg).Render(strings.Repeat(" ", gap)) +
		lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chevronFg).Bold(focused).Render(chevrons) +
		lipgloss.NewStyle().Background(chrome.baseBg).Render(" ")
}

func (b *settingsFormBuilder) addDateFormatSelector() {
	b.markAnchor(sfDateFormat)
	b.addLine(b.s.renderDateFormatSelector(b.width, b.chrome))
	if hint := b.s.fieldHint(sfDateFormat); hint != "" {
		b.addFieldHint(sfDateFormat, hint)
	}
	b.addBlank()
}

func (b *settingsFormBuilder) addAISection() {
	b.addGroup("Provider credentials")
	b.addControl("Provider", sfProvider, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 18), aiProviderLabels[b.s.providerIdx], b.s.focusedField == sfProvider, b.chrome))

	switch b.s.providerIdx {
	case 1:
		b.addBareInput(b.s.openaiInput, sfAPIKey)
		b.addControl("Model", sfOpenAIModel, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 24), openaiModelLabels[b.s.openaiModelIdx], b.s.focusedField == sfOpenAIModel, b.chrome))
	case 2:
		b.addBareInput(b.s.claudeInput, sfAPIKey)
		b.addControl("Model", sfClaudeModel, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 24), claudeModelLabels[b.s.claudeModelIdx], b.s.focusedField == sfClaudeModel, b.chrome))
	case 3:
		b.addBareInput(b.s.geminiInput, sfAPIKey)
		b.addControl("Model", sfGeminiModel, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 24), geminiModelLabels[b.s.geminiModelIdx], b.s.focusedField == sfGeminiModel, b.chrome))
	case 4:
		b.addInput("Server URL", b.s.ollamaURLInput, sfOllamaURL)
		if b.s.localPicker() {
			b.markAnchor(sfOllamaModel)
			b.addLine(renderSoftRow("Model", b.s.focusedField == sfOllamaModel, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 40), b.s.localModels[b.s.localModelIdx], b.s.focusedField == sfOllamaModel, b.chrome), b.contentW, b.labelW, b.chrome))
			b.addFieldHint(sfOllamaModel, b.s.fieldHint(sfOllamaModel))
			b.addBlank()
		} else {
			b.addInput("Model", b.s.ollamaModelInput, sfOllamaModel)
		}
	case compatProviderIdx:
		b.addControl("Preset", sfCompatPreset, renderSettingsPicker(min(max(12, b.contentW-b.labelW-2), 18), ai.CompatPresets[b.s.compatPresetIdx].Name, b.s.focusedField == sfCompatPreset, b.chrome))
		b.addInput("Base URL", b.s.compatURLInput, sfCompatURL)
		b.addInput("API key", b.s.compatKeyInput, sfCompatKey)
		b.addInput("Model", b.s.compatModelInput, sfCompatModel)
	}

	b.addAITestConnection()
	b.addGroup("Summary output")
	b.addBareInput(b.s.savePathInput, sfSavePath)

	b.addControl("Mark read on summarize", sfMarkReadOnSummarize,
		renderSoftToggle(b.s.markReadOnSummarize, b.s.focusedField == sfMarkReadOnSummarize, b.chrome))
}

func (b *settingsFormBuilder) addAITestConnection() {
	focused := b.s.focusedField == sfTestAIConnection
	b.markAnchor(sfTestAIConnection)
	badge := b.s.renderAITestBadge(focused, b.chrome)
	status := b.s.renderAIConnectionStatus(max(1, b.contentW-b.labelW-lipgloss.Width(badge)-1), focused, b.chrome)
	gap := lipgloss.NewStyle().Background(b.chrome.baseBg).Render(" ")
	b.addLine(renderFormControlRow(badge+gap+status, b.contentW, b.chrome, focused))
	b.addBlank()
}

func (b *settingsFormBuilder) addAdvancedSection() {
	b.addGroup("Logs")
	b.addAction("View Logs", "review errors and status messages", sfViewLogs)
	b.addGroup("Storage")
	b.addInput("Max body size (MiB)", b.s.feedMaxBodyInput, sfFeedMaxBody)
}

type aiConnectionState int

const (
	aiConnectionIdle aiConnectionState = iota
	aiConnectionPending
	aiConnectionSuccess
	aiConnectionError
)

func (s Settings) aiConnectionState() aiConnectionState {
	switch {
	case s.aiValidatePending:
		return aiConnectionPending
	case s.aiTestError != "":
		return aiConnectionError
	case s.aiTestOk:
		return aiConnectionSuccess
	default:
		return aiConnectionIdle
	}
}

func (s Settings) aiConnectionStatusLabel() string {
	switch s.aiConnectionState() {
	case aiConnectionPending:
		return "checking"
	case aiConnectionError:
		return "failed"
	case aiConnectionSuccess:
		return "ok"
	default:
		return "ready"
	}
}

// textRowWidth is the rendered width of a text row's input in a section body
// contentW wide. The API key and summary path rows span the body (see
// addBareInput); the rest sit beside their label (see addInput).
func (s Settings) textRowWidth(field settingsField, contentW int) int {
	switch field {
	case sfAPIKey, sfSavePath:
		return max(1, contentW-4)
	}
	controlW := max(1, contentW-formLabelWidth(contentW)-4)
	return min(controlW, s.inputWidth(field, controlW))
}

// SetWidth tells the text rows how wide they render in an overlay of the
// given width. The bubbles input only scrolls its text window (keeping the
// cursor visible) while handling edits, using its own Width, so the stored
// inputs need it up front; the render-time copy alone cannot scroll.
func (s *Settings) SetWidth(overlayWidth int) {
	_, contentW := settingsSplitWidths(overlayWidth)
	for _, row := range []struct {
		field settingsField
		in    *textinput.Model
	}{
		{sfBrowser, &s.browserInput}, {sfDownloadDir, &s.downloadDirInput},
		{sfReadingWidth, &s.readingWidthInput}, {sfSendMaxAttempts, &s.sendMaxAttemptsInput},
		{sfSendDelay, &s.sendDelayInput}, {sfFeedMaxBody, &s.feedMaxBodyInput},
		{sfAPIKey, &s.openaiInput}, {sfAPIKey, &s.claudeInput}, {sfAPIKey, &s.geminiInput},
		{sfOllamaURL, &s.ollamaURLInput}, {sfOllamaModel, &s.ollamaModelInput},
		{sfCompatURL, &s.compatURLInput}, {sfCompatKey, &s.compatKeyInput}, {sfCompatModel, &s.compatModelInput},
		{sfSavePath, &s.savePathInput},
		{sfRetroBg, &s.retroBgInput}, {sfRetroFg, &s.retroFgInput}, {sfRetroAccent, &s.retroAccentInput},
	} {
		textW := textInputWidth(*row.in, s.textRowWidth(row.field, contentW))
		if row.in.Width == textW {
			continue
		}
		row.in.Width = textW
		row.in.SetCursor(row.in.Position())
	}
}

func (s Settings) inputWidth(field settingsField, maxWidth int) int {
	switch field {
	case sfFeedMaxBody, sfReadingWidth, sfSendDelay, sfSendMaxAttempts:
		return min(maxWidth, 12)
	case sfRetroBg, sfRetroFg, sfRetroAccent:
		return min(maxWidth, 44)
	case sfBrowser, sfSavePath:
		return min(maxWidth, 36)
	case sfDownloadDir:
		return min(maxWidth, 44)
	case sfOllamaURL, sfCompatURL, sfCompatModel:
		return min(maxWidth, 44)
	default:
		return min(maxWidth, 32)
	}
}

// Wide enough for "Feed max size (MiB)" with sectionLabel horizontal padding inside Width().
const labelColW = 22

func (s Settings) viewHints(width int, chrome managerChrome) string {
	if s.discardConfirm {
		question := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.accent).Bold(true).
			Render("  " + truncate(settingsDiscardQuestion, max(1, width-2)))
		hints := renderSoftHints(max(0, width-lipgloss.Width(question)), chrome,
			"y", "discard",
			"^s", "save",
			"esc", "keep editing",
		)
		return padStyled(question+hints, width, chrome.baseBg)
	}
	if s.focusedPane == settingsPaneSidebar {
		return renderSoftHints(width, chrome,
			"↑↓", "section",
			"→", "edit",
			"^s", "save",
			"esc/q", "close",
		)
	}
	if s.activeSection == ssPlugins {
		return renderSoftHints(width, chrome, "tab", "sections", "^s", "save settings")
	}
	if s.isPickerField() {
		return renderSoftHints(width, chrome,
			chrome.softChevrons(), "change",
			"↑↓", "field",
			"tab", "next",
			"^s", "save",
			"esc", "sections",
		)
	}
	if s.activeSection == ssUpdates && s.focusedField == sfUpdateManualCommand {
		return renderSoftHints(width, chrome,
			"enter", "copy",
			"tab", "next",
			"^s", "save",
			"esc", "sections",
		)
	}
	if s.activeSection == ssSupport {
		return renderSoftHints(width, chrome,
			"enter", "select",
			"^c", "copy link",
			"↑↓", "action",
			"esc", "sections",
		)
	}
	if s.isTextInput() {
		return renderSoftHints(width, chrome,
			"enter", "done",
			"esc", "undo",
			"↑↓", "field",
			"^s", "save",
		)
	}
	if s.focusedTextRow() {
		return renderSoftHints(width, chrome,
			"enter", "edit",
			"↑↓", "field",
			"tab", "next",
			"^s", "save",
			"esc", "sections",
		)
	}
	return renderSoftHints(width, chrome,
		"←", "sections",
		"↑↓", "field",
		"tab", "next",
		"^s", "save",
		"esc", "sections",
	)
}

func (s Settings) renderSectionNavRow(width int, label, subtitle string, selected, paneFocused bool, chrome managerChrome) string {
	fg, subFg := chrome.muted, chrome.muted
	bold := false
	display := titleCaseSectionLabel(label)
	if selected {
		display = strings.ToUpper(label)
		fg = chrome.accent
		subFg = chrome.muted
		bold = true
	}

	marker := softRail(chrome, selected && paneFocused, chrome.baseBg)
	innerW := max(1, width-lipgloss.Width(marker)-1)
	var row string
	if subtitle == "" {
		row = padRight(truncate(display, innerW), innerW)
	} else {
		subW := lipgloss.Width(subtitle)
		labelW := max(1, innerW-subW-1)
		left := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(fg).Bold(bold).Width(labelW).Render(truncate(display, labelW))
		spacer := lipgloss.NewStyle().Background(chrome.baseBg).Width(1).Render("")
		right := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(subFg).Render(subtitle)
		row = left + spacer + right
	}
	styled := marker + lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(fg).
		Bold(bold).
		Render(row)
	return padStyled(styled, width, chrome.baseBg)
}

// titleCaseSectionLabel converts an uppercase section label ("DISPLAY", "AI")
// to its quiet sidebar form ("Display", "AI").
func titleCaseSectionLabel(label string) string {
	if label == "" || strings.ToUpper(label) != label {
		return label
	}
	if len([]rune(label)) <= 2 { // acronyms like AI stay uppercase
		return label
	}
	lower := strings.ToLower(label)
	return strings.ToUpper(lower[:1]) + lower[1:]
}

func (s Settings) renderFieldLabel(label string, focused bool, _ int, chrome managerChrome) string {
	style := chrome.sectionLabel
	if focused {
		style = chrome.sectionLabelActive
	}
	return style.Width(labelColW).Render(padRight(label, labelColW))
}

func (s Settings) renderValueRow(label, value string, focused bool, width int, chrome managerChrome) string {
	labelW := formLabelWidth(width)
	valueW := max(1, width-labelW)
	trimmed := strings.TrimSpace(value)
	lines := wrapShellCommand(trimmed, valueW)
	valueStyle := chrome.body.Foreground(chrome.text)
	if len(lines) == 1 {
		return renderSoftRow(label, focused, valueStyle.Width(valueW).Render(lines[0]), width, labelW, chrome)
	}
	padCont := lipgloss.NewStyle().Background(chrome.baseBg).Width(labelW).Render("")
	var b strings.Builder
	for i, line := range lines {
		if i == 0 {
			b.WriteString(renderSoftRow(label, focused, valueStyle.Render(line), width, labelW, chrome))
			continue
		}
		b.WriteString("\n")
		b.WriteString(padCont)
		b.WriteString(valueStyle.Render(line))
	}
	return b.String()
}

// manualInstallCommandLines renders the "Copy Command" label, COPY badge, and solid black bordered code block (one terminal line each).
// rowContentW is the usable width for this row; the box is drawn 5 cells narrower than that so it does not span the full detail width.
func (s Settings) manualInstallCommandLines(rowContentW int, command string, focused bool, chrome managerChrome) []string {
	labelRow := s.renderFieldLabel("Copy Command", focused, rowContentW, chrome) + s.renderBadge("COPY", focused, chrome)
	lines := []string{labelRow}
	// The -5 keeps the box clear of the settings row's own chrome; the modal
	// has none and passes its full content width.
	lines = append(lines, strings.Split(renderShellCommandBox(max(1, rowContentW-5), command, focused, chrome), "\n")...)
	return lines
}

// renderShellCommandBox draws a shell command in a bordered, syntax-highlighted
// code block of the given outer width. Settings and the update modal both show
// commands the user is meant to run elsewhere, and they should look identical
// when they do.
func renderShellCommandBox(boxW int, command string, focused bool, chrome managerChrome) string {
	borderFg := lipgloss.Color("#2a2a2a")
	if focused {
		borderFg = chrome.highlight
	}
	codeBg := lipgloss.Color("#000000")
	kwFg := lipgloss.Color("#a6e3a1")
	flagFg := lipgloss.Color("#fab387")
	urlFg := lipgloss.Color("#f9e2af")
	pipeFg := lipgloss.Color("#89dceb")
	defFg := lipgloss.Color("#e8e8e8")
	boxW = max(1, boxW)
	// Border (2) + horizontal padding (2+2).
	innerTextW := max(1, boxW-6)
	wrapped := wrapShellCommand(command, innerTextW)
	styledLines := make([]string, 0, len(wrapped))
	for _, line := range wrapped {
		lineStyled := styleShellCommandLine(line, codeBg, kwFg, flagFg, urlFg, pipeFg, defFg)
		styledLines = append(styledLines, padStyledCodeLine(lineStyled, codeBg, innerTextW))
	}
	inner := lipgloss.JoinVertical(lipgloss.Left, styledLines...)
	return lipgloss.NewStyle().
		Background(codeBg).
		Border(lipPaneBorder(chrome.plainUI)).
		BorderForeground(borderFg).
		PaddingTop(1).PaddingBottom(1).PaddingLeft(2).PaddingRight(2).
		Width(boxW).
		Align(lipgloss.Left).
		Render(inner)
}

func styleShellCommandLine(line string, bg, kwFg, flagFg, urlFg, pipeFg, defFg lipgloss.Color) string {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return lipgloss.NewStyle().Background(bg).Foreground(defFg).Render("")
	}
	var b strings.Builder
	for i, tok := range parts {
		if i > 0 {
			b.WriteString(lipgloss.NewStyle().Background(bg).Foreground(defFg).Render(" "))
		}
		fg := shellTokenForeground(tok, kwFg, flagFg, urlFg, pipeFg, defFg)
		b.WriteString(lipgloss.NewStyle().Background(bg).Foreground(fg).Render(tok))
	}
	return b.String()
}

func shellTokenForeground(tok string, kwFg, flagFg, urlFg, pipeFg, defFg lipgloss.Color) lipgloss.Color {
	if tok == "|" {
		return pipeFg
	}
	trim := strings.Trim(tok, `"'`)
	if strings.Contains(trim, "://") || strings.HasPrefix(strings.ToLower(trim), "http") {
		return urlFg
	}
	if strings.HasPrefix(tok, "-") {
		return flagFg
	}
	low := strings.ToLower(trim)
	if shellCommandKeywords[low] {
		return kwFg
	}
	if strings.Contains(tok, "/") || strings.HasPrefix(tok, "~/") {
		return defFg
	}
	if isNumericShellToken(trim) {
		return flagFg
	}
	return defFg
}

func isNumericShellToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func padStyledCodeLine(styled string, bg lipgloss.Color, targetCells int) string {
	w := lipgloss.Width(styled)
	if w >= targetCells {
		return styled
	}
	pad := targetCells - w
	return styled + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad))
}

func wrapShellCommand(s string, maxW int) []string {
	s = strings.TrimSpace(s)
	if maxW < 1 {
		maxW = 1
	}
	if s == "" {
		return []string{""}
	}
	words := strings.Fields(s)
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, w := range words {
		if lipgloss.Width(w) > maxW {
			flush()
			out = append(out, hardWrapString(w, maxW)...)
			continue
		}
		try := w
		if cur.Len() > 0 {
			try = cur.String() + " " + w
		}
		if lipgloss.Width(try) <= maxW {
			if cur.Len() > 0 {
				cur.WriteString(" ")
			}
			cur.WriteString(w)
		} else {
			flush()
			cur.WriteString(w)
		}
	}
	flush()
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func hardWrapString(s string, maxW int) []string {
	if maxW < 1 {
		maxW = 1
	}
	var out []string
	runes := []rune(s)
	for len(runes) > 0 {
		var b strings.Builder
		for len(runes) > 0 {
			nextR := runes[0]
			cand := b.String() + string(nextR)
			if b.Len() > 0 && lipgloss.Width(cand) > maxW {
				break
			}
			if b.Len() == 0 && lipgloss.Width(string(nextR)) > maxW {
				b.WriteRune(nextR)
				runes = runes[1:]
				break
			}
			b.WriteRune(nextR)
			runes = runes[1:]
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (s Settings) renderBackLinkRow(focused bool, width int, chrome managerChrome) string {
	label := "← Back to sections"
	marker := softRail(chrome, focused, s.sectionDetailBg(chrome))
	fg := chrome.muted
	if focused {
		fg = chrome.text
	}
	row := marker + lipgloss.NewStyle().Background(s.sectionDetailBg(chrome)).Foreground(fg).Render(label)
	return padStyled(row, max(1, width), s.sectionDetailBg(chrome))
}

// prependBackLink inserts the back-link row and a blank separator at the top of an
// already-rendered section body, bumping existing anchors by the insertion count.
func (s Settings) prependBackLink(body settingsSectionBody, width int, chrome managerChrome) settingsSectionBody {
	bg := s.sectionDetailBg(chrome)
	ind := lipgloss.NewStyle().Background(bg).Width(width)
	blank := lipgloss.NewStyle().Background(bg).Width(width).Render("")
	prefix := []string{
		ind.Render(s.renderBackLinkRow(s.focusedField == sfBackToSections, width, chrome)),
		blank,
	}
	shift := len(prefix)
	out := settingsSectionBody{
		lines:   append(prefix, body.lines...),
		anchors: make(map[settingsField]int, len(body.anchors)+1),
	}
	out.anchors[sfBackToSections] = 0
	for f, i := range body.anchors {
		out.anchors[f] = i + shift
	}
	return out
}

func (s Settings) renderActionRow(label, hint string, focused bool, width int, chrome managerChrome) string {
	labelW := formLabelWidth(width)
	badge := s.renderBadge("ENTER", focused, chrome)
	// The gap is its own cell: renderFormInlineStatus trims its text, so a space
	// put in front of the hint would be lost and the hint would touch the badge.
	gap := ""
	if hint != "" {
		gap = lipgloss.NewStyle().Background(chrome.baseBg).Render(" ")
	}
	controlW := max(1, width-2-labelW)
	control := badge + gap + renderFormInlineStatus(hint, max(1, controlW-lipgloss.Width(badge)-lipgloss.Width(gap)), chrome)
	return renderSoftRow(label, focused, control, width, labelW, chrome)
}

func (s Settings) renderToggle(label string, on bool, focused bool, width int, chrome managerChrome) string {
	control := renderSoftToggle(on, focused, chrome)
	return renderSoftRow(label, focused, control, width, formLabelWidth(width), chrome)
}

func (u settingsUpdateState) statusLabel() string {
	if u.managed {
		return "managed by your package manager"
	}
	switch u.state {
	case updateStateChecking:
		return "checking for TideMail updates..."
	case updateStateAvailable:
		if u.dismissed {
			return "TideMail update dismissed"
		}
		return "TideMail update available"
	case updateStateDownloading:
		return "downloading TideMail update..."
	case updateStateInstalling:
		return "installing TideMail update..."
	case updateStateInstalled:
		if u.installedVersion != "" {
			return "TideMail updated to " + u.installedVersion
		}
		return "TideMail update installed"
	case updateStateNeedsElevation:
		return "admin permission required"
	case updateStateError:
		if u.err != "" {
			return u.err
		}
		return "update failed"
	default:
		if u.lastChecked.IsZero() {
			return "not checked yet"
		}
		if !update.IsStableVersion(u.currentVersion) {
			return "source build, can't compare"
		}
		return "up to date"
	}
}

func (s Settings) renderBadge(text string, focused bool, chrome managerChrome) string {
	return renderFormBadge(text, focused, chrome)
}

func (s Settings) aiTestBadgeColors(focused bool, chrome managerChrome) (lipgloss.Color, lipgloss.Color, bool) {
	switch s.aiConnectionState() {
	case aiConnectionPending:
		return chrome.pendingFg, contrastFg(chrome.pendingFg), true
	case aiConnectionSuccess:
		return chrome.successFg, contrastFg(chrome.successFg), true
	case aiConnectionError:
		return chrome.errorFg, contrastFg(chrome.errorFg), true
	default:
		if focused {
			return chrome.highlight, chrome.highlightFg, true
		}
		return chrome.accent, chrome.accentFg, false
	}
}

func (s Settings) renderAITestBadge(focused bool, chrome managerChrome) string {
	text := "TEST"
	bg, fg, bold := s.aiTestBadgeColors(focused, chrome)
	return renderFormBadgeStyled(text, max(7, lipgloss.Width(text)+2), bg, fg, bold)
}

func (s Settings) renderAIConnectionStatus(width int, focused bool, chrome managerChrome) string {
	state := s.aiConnectionState()
	if width <= 0 {
		return ""
	}

	glyph := aiConnectionStatusGlyph(chrome.plainUI, state)
	indicatorFg := chrome.muted
	labelFg := chrome.muted
	switch state {
	case aiConnectionPending:
		indicatorFg = chrome.pendingFg
	case aiConnectionSuccess:
		indicatorFg = chrome.successFg
		labelFg = chrome.text
	case aiConnectionError:
		indicatorFg = chrome.errorFg
		labelFg = chrome.errorFg
	}
	if focused && state == aiConnectionIdle {
		indicatorFg = chrome.text
		labelFg = chrome.text
	}

	indicator := lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(indicatorFg).
		Bold(state != aiConnectionIdle).
		Render(glyph)
	if width <= lipgloss.Width(indicator) {
		return indicator
	}

	labelWidth := max(1, width-lipgloss.Width(indicator)-1)
	label := lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(labelFg).
		Render(truncate(s.aiConnectionStatusLabel(), labelWidth))
	gap := lipgloss.NewStyle().Background(chrome.baseBg).Render(" ")
	return indicator + gap + label
}

func (s Settings) renderProviderSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfProvider
	providerName := aiProviderLabels[s.providerIdx]
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Provider", focused, renderSettingsPicker(pickerW, providerName, focused, chrome), width, labelW, chrome)
}

func (s Settings) renderDateFormatSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfDateFormat
	name := dateFormatLabels[s.dateFormatIdx]
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Dates", focused, renderSettingsPicker(pickerW, name, focused, chrome), width, labelW, chrome)
}

func (s Settings) renderDensitySelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfDisplayDensity
	name := layoutDensityLabels[s.layoutDensityIdx]
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Layout density", focused, renderSettingsPicker(pickerW, name, focused, chrome), width, labelW, chrome)
}

func (s Settings) renderTagStyleSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfTagStyle
	option := tagAppearanceOptions[clamp(s.tagPickerIdx, 0, len(tagAppearanceOptions)-1)]
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	picker := renderTagPicker(pickerW, option.label, option.style, option.ends, s.icons && !chrome.plainUI, focused, chrome)
	return renderSoftRow("Tag style", focused, picker, width, labelW, chrome)
}

func (s Settings) renderPaneCornersSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfPaneCorners
	name := paneCornersLabels[s.paneCornersIdx]
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Pane corners", focused, renderSettingsPicker(pickerW, name, focused, chrome), width, labelW, chrome)
}

func (s Settings) renderImagesSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfImages
	name := "Auto"
	if s.imagesOff {
		name = "Off"
	}
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Images", focused, renderSettingsPicker(pickerW, name, focused, chrome), width, labelW, chrome)
}

func (s Settings) renderThemeSelector(width int, chrome managerChrome) string {
	focused := s.focusedField == sfTheme
	name := pickableThemeNameAt(s.themeIdx)
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow("Theme", focused, renderSettingsPicker(pickerW, name, focused, chrome), width, labelW, chrome)
}

// systemSlotName is the theme a Light or Dark theme row shows.
func (s Settings) systemSlotName(field settingsField) string {
	if field == sfThemeLight {
		return systemSlotTheme(s.themeLight, config.DefaultLightTheme)
	}
	return systemSlotTheme(s.themeDark, config.DefaultDarkTheme)
}

// stepSystemSlot moves the Light or Dark theme row by delta through
// systemSlotThemes.
func (s *Settings) stepSystemSlot(field settingsField, delta int) {
	themes := systemSlotThemes()
	if len(themes) == 0 {
		return
	}
	current := s.systemSlotName(field)
	idx := 0
	for i, t := range themes {
		if t.Name == current {
			idx = i
			break
		}
	}
	next := themes[(idx+delta+len(themes))%len(themes)].Name
	if field == sfThemeLight {
		s.themeLight = next
	} else {
		s.themeDark = next
	}
}

func (s Settings) renderSystemSlotSelector(field settingsField, width int, chrome managerChrome) string {
	focused := s.focusedField == field
	label := "Dark theme"
	if field == sfThemeLight {
		label = "Light theme"
	}
	labelW := formLabelWidth(width)
	pickerW := max(1, width-labelW-2)
	return renderSoftRow(label, focused, renderSettingsPicker(pickerW, s.systemSlotName(field), focused, chrome), width, labelW, chrome)
}

// previewConfig is cfg with the Light and Dark theme rows applied, so a
// match-system preview shows the themes being picked.
func (s Settings) previewConfig(cfg config.Config) config.Config {
	cfg.ThemeLight = s.themeLight
	cfg.ThemeDark = s.themeDark
	return cfg
}

func renderSettingsPicker(width int, value string, focused bool, chrome managerChrome) string {
	return renderSoftPicker(width, value, focused, chrome)
}

func (s Settings) fieldHint(field settingsField) string {
	switch field {
	case sfImages:
		return "Auto shows embedded images where supported; Off uses text placeholders. Remote images stay blocked until i."

	case sfBrowser:
		return "leave blank to use the system default browser"
	case sfDownloadDir:
		return "where saving attachments and logs starts; blank = your system Downloads folder"
	case sfFeedMaxBody:
		return "larger bodies need more memory; default is 10 MiB"
	case sfReadingWidth:
		return "max columns for article text; 0 = no limit (e.g. 80, 100)"
	case sfSendMaxAttempts:
		return "1–10 total tries, including the first; 1 disables retries; retries wait 1 minute"
	case sfSendDelay:
		return "grace period to take back a send" + withKey(shownKeys.Undo) + "; 0 = send immediately"
	case sfTestAIConnection:
		if s.aiValidatePending {
			return "Contacting provider..."
		}
		if s.aiTestError != "" {
			return s.aiTestError
		}
		if s.aiTestOk {
			return "Connection OK."
		}
		return "Checks the current draft with the live provider."

	case sfAPIKey:
		if msg, ok := s.selectedAIKeyValidation(); msg != "" {
			if ok {
				return msg + "."
			}
			return msg
		}
		return "Only the active provider key is used."
	case sfOllamaURL:
		return "Ollama, llama.cpp, LM Studio or any OpenAI-compatible server. Leave blank to look on the usual ports."
	case sfOpenAIModel:
		return "← → or space to pick model"
	case sfClaudeModel:
		return "← → or space to pick model"
	case sfGeminiModel:
		return "← → or space to pick model"
	case sfOllamaModel:
		return s.localModelHint()
	case sfCompatPreset:
		return "Fills in the base URL for a known server. ← → or space to pick; Custom keeps your own."
	case sfCompatURL:
		if _, err := ai.CheckCompatURL(s.compatURLInput.Value()); err != nil && strings.TrimSpace(s.compatURLInput.Value()) != "" {
			return err.Error()
		}
		return "Usually ends in /v1. A remote server needs https://; plain http only for this computer."
	case sfCompatKey:
		return "Optional for local servers. Kept in the keychain for this address only, never sent to another."
	case sfCompatModel:
		return "As the server names it, such as openai/gpt-4o-mini on OpenRouter. Test connection lists them."
	case sfSavePath:
		return "Directory for exported markdown summaries."
	case sfRetroBg, sfRetroFg, sfRetroAccent:
		return "leave blank to use the built-in palette for this theme"
	case sfDisplayDensity:
		return "comfortable adds vertical spacing in lists; compact fits more rows on small terminals"
	case sfPaneCorners:
		return "square or round corners for the pane borders"
	case sfActionableLinks:
		return "enable " + keyText(shownKeys.NextLink) + " / " + keyText(shownKeys.PrevLink) + " to select links in article content; " + keyText(shownKeys.OpenBrowser) + " opens selected link"
	case sfFilterLinks:
		return "strip bare URLs from the article body text"
	case sfFocusLine:
		return "highlight the current readable line in the content pane"
	case sfSupportReminder:
		return "show a single friendly note about supporting TideMail after about a week of use; never repeats"
	case sfTheme:
		return "← → step through themes; " + keyText(shownKeys.ThemePicker) + " opens the picker, grouped by family with search"
	case sfThemeLight:
		return "theme match-system uses while the desktop is in light mode"
	case sfThemeDark:
		return "theme match-system uses while the desktop is in dark mode"
	case sfShowPaneHeaders:
		return "show pane titles and shortcuts above content; when off, both move to the status line"
	case sfShowMessageTagsInHeader:
		return "show a message's tags below its date and sender in the content pane"
	case sfShowNeedsYou:
		return "show the Needs You view in the sidebar; when off, only the row is hidden"
	case sfShowWaiting:
		return "show the Waiting on Them view in the sidebar; when off, only the row is hidden"
	case sfShadow:
		return "draw a soft drop shadow behind modal overlays"
	case sfTransparent:
		return "let your terminal's background opacity show through the theme background (kitty, Ghostty and others with opacity set); off keeps the background solid"
	case sfTagStyle:
		return "← → to compare Pills (Square/Round/None), Compact, Plain, Glyph Pills (Round), and Tag icons; Round and Tag icons need a Nerd Font"
	case sfShowSender:
		return "show the sender's name in a column before the subject in the message list"
	case sfAccountColorHighlight:
		return "in views that mix accounts, highlight the current message in its account's color; accounts with no color keep the theme's highlight"
	case sfThreadedConversations:
		return "group related replies into one optional conversation row"
	case sfNotifications:
		return "show new mail from background sync; one-message Linux notifications add Mark Read, Delete, and Read actions"
	case sfMouseSupport:
		return "click to select folders, messages, and links; turns off the terminal's native click-drag text selection while on"
	case sfUpdateManualCommand:
		return "enter or c copies the command"
	default:
		return ""
	}
}

func (s Settings) renderAboutSection(width int, chrome managerChrome) settingsSectionBody {
	ind := lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Width(width)
	blank := lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Width(width).Render("")
	bodyW := max(1, width)
	lines := []string{}
	addBlock := func(block string) int {
		start := len(lines)
		lines = append(lines, strings.Split(block, "\n")...)
		return start
	}
	addBlock(ind.Render(s.renderAboutHero(bodyW, chrome)))
	heroEnd := len(lines)
	lines = append(lines, blank)
	// Backronym below hero
	tideLine := lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Foreground(chrome.muted).Italic(true).Width(bodyW).Align(lipgloss.Center).Render("terminal information delivery engine")
	lines = append(lines, tideLine, blank)
	// Version info
	verLine := lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Foreground(chrome.muted).Width(bodyW).Align(lipgloss.Center).Render(s.update.currentVersion)
	lines = append(lines, verLine, blank)
	closingBlock := s.renderAboutClosingNote(bodyW, chrome)
	closingStart := addBlock(ind.Render(closingBlock))
	heartLine := closingStart + max(0, lipgloss.Height(closingBlock)-1)
	lines = append(lines, blank)
	linksBlock := ind.Render(s.renderAboutLinks(bodyW, chrome))
	linksLines := strings.Split(linksBlock, "\n")
	// The About body gets a two-line back-link prefix after this section is
	// rendered. Use the extra space above the backronym when it fits, then pin
	// the link row to the pane bottom.
	if targetHeight := s.detailHeight - 2; targetHeight > 0 {
		extraGap := min(3, max(0, targetHeight-len(lines)-len(linksLines)))
		if extraGap > 0 {
			spacers := make([]string, extraGap)
			for i := range spacers {
				spacers[i] = blank
			}
			lines = slices.Insert(lines, heroEnd+1, spacers...)
			heartLine += extraGap
		}
		for len(lines)+len(linksLines) < targetHeight {
			lines = append(lines, blank)
		}
	}
	linksStart := len(lines)
	lines = append(lines, linksLines...)
	return settingsSectionBody{
		lines: lines,
		anchors: map[settingsField]int{
			sfAboutHeart:   heartLine,
			sfAboutSupport: linksStart,
			sfAboutRepo:    linksStart,
			sfAboutIssues:  linksStart,
		},
	}
}

func (s Settings) renderAboutHero(width int, chrome managerChrome) string {
	panelW := max(1, width-4)
	contentW := max(1, panelW-2)

	titleTxt := "TIDEMAIL"
	tagline := "your mail, your rules"

	titleCentered := aboutCenterText(titleTxt, contentW)
	taglineCentered := aboutCenterText(tagline, contentW)

	helixRows := 5
	if contentW < 32 || (s.detailHeight > 0 && s.detailHeight <= 22) {
		helixRows = 3
	}
	lines := []string{s.renderAboutHeroTextLine(titleCentered, contentW, 0, true)}
	lines = append(lines, renderPrideDNA(contentW, helixRows, s.aboutGradientFrame, s.aboutRevealActive, s.aboutRevealFrame, chrome.plainUI)...)
	lines = append(lines, s.renderAboutHeroTextLine(taglineCentered, contentW, 1, false))

	panelBg := lipgloss.Color("#000000")
	panel := lipgloss.NewStyle().
		Width(panelW).
		Background(panelBg).
		Border(lipPaneBorder(chrome.plainUI)).
		BorderForeground(lipgloss.Color("#143a4a")).
		BorderBackground(panelBg).
		Padding(0, 1).
		Render(strings.Join(lines, "\n"))

	return lipgloss.NewStyle().Width(width).Background(lipgloss.Color("#000000")).Align(lipgloss.Center).Render(panel)
}

var aboutPrideColors = [...]lipgloss.Color{
	"#E40303", "#FF8C00", "#FFED00", "#008026", "#004DFF", "#750787",
}

var aboutDNARestColors = [...]lipgloss.Color{
	"#24163A", // rungs
	"#6D4AA2", // strand A
	"#B79AF4", // strand B
	"#E2D6FF", // crossings
}

const aboutDNAPulseColor lipgloss.Color = "#F7F1FF"

type aboutDNAColorRole int

const (
	aboutDNAColorRung aboutDNAColorRole = iota
	aboutDNAColorStrandA
	aboutDNAColorStrandB
	aboutDNAColorCross
)

type aboutHelixCell struct {
	ch       rune
	fg       lipgloss.Color
	priority int
}

func renderPrideDNA(width, rows, frame int, revealActive bool, revealFrame int, plainUI bool) []string {
	width = max(1, width)
	if rows != 3 {
		rows = 5
	}
	grid := make([][]aboutHelixCell, rows)
	for row := range grid {
		grid[row] = make([]aboutHelixCell, width)
	}

	intensity := aboutRevealIntensity(revealActive, revealFrame)
	hold := revealActive && revealFrame >= settingsAboutRevealStart && revealFrame < settingsAboutRevealEnd
	center := float64(rows-1) / 2
	amplitude := center
	for col := 0; col < width; col++ {
		theta := 2 * math.Pi * float64((col+frame)%16) / 16
		normalA := center + math.Sin(theta)*amplitude
		normalB := center - math.Sin(theta)*amplitude
		yA := clamp(int(math.Round(lerp(normalA, 0, intensity))), 0, rows-1)
		yB := clamp(int(math.Round(lerp(normalB, float64(rows-1), intensity))), 0, rows-1)
		rungColor := aboutDNAColor(aboutDNAColorRung, width, col, frame, hold, intensity)
		strandAColor := aboutDNAColor(aboutDNAColorStrandA, width, col, frame, hold, intensity)
		strandBColor := aboutDNAColor(aboutDNAColorStrandB, width, col, frame, hold, intensity)
		crossColor := aboutDNAColor(aboutDNAColorCross, width, col, frame, hold, intensity)
		rung := (col+frame/2)%4 == 0
		if rung && !hold {
			for row := min(yA, yB) + 1; row < max(yA, yB); row++ {
				setAboutHelixCell(grid, row, col, aboutDNAChars(plainUI).rung, rungColor, 1)
			}
		}
		chars := aboutDNAChars(plainUI)
		strandA := chars.rise
		strandB := chars.fall
		if math.Cos(theta) >= 0 {
			strandA, strandB = chars.fall, chars.rise
		}
		if rung {
			strandA, strandB = chars.base, chars.base
		}
		if hold {
			strandA, strandB = chars.hold, chars.hold
		}
		if yA == yB {
			crossing := (col+frame)%8 == 0
			if crossing {
				setAboutHelixCell(grid, yA, col, chars.cross, crossColor, 3)
			} else {
				setAboutHelixCell(grid, yA, col, strandA, strandAColor, 2)
			}
		} else {
			setAboutHelixCell(grid, yA, col, strandA, strandAColor, 2)
			setAboutHelixCell(grid, yB, col, strandB, strandBColor, 2)
		}
	}
	if hold {
		overlayAboutReveal(grid, "LOVE IS LOVE")
	}

	bg := lipgloss.Color("#000000")
	lines := make([]string, rows)
	for row := range grid {
		var line strings.Builder
		for _, cell := range grid[row] {
			ch := cell.ch
			if ch == 0 {
				ch = ' '
			}
			if plainUI {
				line.WriteRune(ch)
				continue
			}
			fg := cell.fg
			if fg == "" {
				fg = bg
			}
			line.WriteString(lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(cell.priority >= 3).Render(string(ch)))
		}
		lines[row] = line.String()
	}
	return lines
}

type aboutHelixChars struct {
	rise, fall, rung, base, cross, hold rune
}

func aboutDNAChars(plainUI bool) aboutHelixChars {
	if plainUI {
		return aboutHelixChars{rise: '/', fall: '\\', rung: '|', base: 'o', cross: 'X', hold: '-'}
	}
	return aboutHelixChars{rise: '╱', fall: '╲', rung: '│', base: '●', cross: '◆', hold: '━'}
}

func setAboutHelixCell(grid [][]aboutHelixCell, row, col int, ch rune, fg lipgloss.Color, priority int) {
	if row < 0 || row >= len(grid) || col < 0 || col >= len(grid[row]) || priority < grid[row][col].priority {
		return
	}
	grid[row][col] = aboutHelixCell{ch: ch, fg: fg, priority: priority}
}

func overlayAboutReveal(grid [][]aboutHelixCell, message string) {
	if len(grid) == 0 || len(grid[0]) == 0 {
		return
	}
	width := len(grid[0])
	runes := []rune(message)
	if len(runes) > width {
		runes = runes[:width]
	}
	start := max(0, (width-len(runes))/2)
	row := len(grid) / 2
	colorIdx := 0
	for i, ch := range runes {
		color := lipgloss.Color("#ffffff")
		if ch != ' ' {
			color = aboutPrideColors[colorIdx%len(aboutPrideColors)]
			colorIdx++
		}
		setAboutHelixCell(grid, row, start+i, ch, color, 4)
	}
}

func aboutRevealIntensity(active bool, frame int) float64 {
	if !active {
		return 0
	}
	switch {
	case frame < settingsAboutRevealStart:
		return clamp01(float64(frame+1) / settingsAboutRevealStart)
	case frame < settingsAboutRevealEnd:
		return 1
	default:
		return clamp01(float64(settingsAboutRevealTotal-frame) / (settingsAboutRevealTotal - settingsAboutRevealEnd))
	}
}

func prideDNAColor(width, col, frame int) lipgloss.Color {
	if width <= 0 {
		return aboutPrideColors[0]
	}
	bandWidth := max(1, (width+len(aboutPrideColors)-1)/len(aboutPrideColors))
	base := aboutPrideColors[((col+frame/2)/bandWidth)%len(aboutPrideColors)]
	pulse := (frame * 2) % width
	distance := col - pulse
	if distance < 0 {
		distance = -distance
	}
	distance = min(distance, width-distance)
	if distance <= 3 {
		return adjustLightness(base, 0.24*(1-float64(distance)/4))
	}
	return base
}

func aboutDNAColor(role aboutDNAColorRole, width, col, frame int, prideReveal bool, revealIntensity float64) lipgloss.Color {
	if prideReveal {
		return prideDNAColor(width, col, frame)
	}
	role = aboutDNAColorRole(clamp(int(role), 0, len(aboutDNARestColors)-1))
	base := aboutDNARestColors[role]
	if width <= 0 {
		return base
	}
	pulse := (frame * 2) % width
	distance := col - pulse
	if distance < 0 {
		distance = -distance
	}
	distance = min(distance, width-distance)
	if distance == 0 || revealIntensity > 0.7 && distance <= 1 {
		return aboutDNAPulseColor
	}
	if distance <= 3 {
		return adjustLightness(base, (0.18+0.12*revealIntensity)*(1-float64(distance)/4))
	}
	return base
}

func lerp(from, to, amount float64) float64 {
	return from + (to-from)*clamp01(amount)
}

func renderSettingsLinkButton(label string, buttonWidth int, focused bool, background lipgloss.Color, chrome managerChrome) string {
	bg := background
	fg := chrome.accent
	if focused {
		bg = chrome.accent
		fg = readableText(chrome.accent, chrome.accent, 4.5)
	}
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Border(lipgloss.RoundedBorder()).
		BorderBackground(background).
		BorderForeground(chrome.accent).
		Bold(focused).
		Width(buttonWidth).
		Align(lipgloss.Center).
		Render(truncate(label, buttonWidth))
}

func (s Settings) renderAboutLinks(width int, chrome managerChrome) string {
	aboutBg := lipgloss.Color("#000000")
	supportBtn := renderSettingsLinkButton("Support Tidemail", 16, s.focusedField == sfAboutSupport, aboutBg, chrome)
	repoBtn := renderSettingsLinkButton("Repository", 14, s.focusedField == sfAboutRepo, aboutBg, chrome)
	issuesBtn := renderSettingsLinkButton("Issues", 14, s.focusedField == sfAboutIssues, aboutBg, chrome)
	supportBtn = markHitLines(settingsHitButton+strconv.Itoa(int(sfAboutSupport)), supportBtn)
	repoBtn = markHitLines(settingsHitButton+strconv.Itoa(int(sfAboutRepo)), repoBtn)
	issuesBtn = markHitLines(settingsHitButton+strconv.Itoa(int(sfAboutIssues)), issuesBtn)
	gap := lipgloss.NewStyle().
		Background(aboutBg).
		Width(2).
		Height(lipgloss.Height(repoBtn)).
		Render("")
	line := lipgloss.JoinHorizontal(lipgloss.Center, supportBtn, gap, repoBtn, gap, issuesBtn)
	if lipgloss.Width(line) <= width {
		return lipgloss.NewStyle().Background(aboutBg).Width(width).Align(lipgloss.Center).Render(line)
	}
	supportLine := lipgloss.NewStyle().Background(aboutBg).Width(width).Align(lipgloss.Center).Render(supportBtn)
	repoLine := lipgloss.JoinHorizontal(lipgloss.Center, repoBtn, gap, issuesBtn)
	repoLine = lipgloss.NewStyle().Background(aboutBg).Width(width).Align(lipgloss.Center).Render(repoLine)
	blank := lipgloss.NewStyle().Background(aboutBg).Width(width).Render("")
	return lipgloss.JoinVertical(lipgloss.Left, supportLine, blank, repoLine)
}

func aboutCenterText(s string, width int) string {
	runes := []rune(s)
	if len(runes) >= width {
		return string(runes[:width])
	}
	left := (width - len(runes)) / 2
	right := width - len(runes) - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

func (s Settings) renderAboutClosingNote(width int, chrome managerChrome) string {
	aboutBg := lipgloss.Color("#000000")
	signoff := lipgloss.NewStyle().
		Background(aboutBg).
		Foreground(lipgloss.Color("#ffffff")).
		Italic(true).
		Width(max(1, width)).
		Align(lipgloss.Center).
		Render("Thanks for taking a look -allie")

	focused := s.focusedField == sfAboutHeart
	heartText := "  ❤  "
	if chrome.plainUI {
		heartText = " <3 "
	}
	if focused {
		if chrome.plainUI {
			heartText = ".<3."
		} else {
			heartText = "· ❤ ·"
		}
	}
	if s.aboutRevealActive {
		if chrome.plainUI {
			heartText = "*<3*"
		} else {
			heartText = "✦ ❤ ✦"
		}
	}
	heartColor := lipgloss.Color("#e64553")
	if s.aboutRevealActive && s.aboutRevealFrame >= settingsAboutRevealStart && s.aboutRevealFrame < settingsAboutRevealEnd {
		heartColor = prideDNAColor(max(1, width), width/2, s.aboutGradientFrame)
	} else if focused || s.aboutRevealActive {
		heartColor = aboutDNAColor(aboutDNAColorCross, max(1, width), width/2, s.aboutGradientFrame, false,
			aboutRevealIntensity(s.aboutRevealActive, s.aboutRevealFrame))
	}
	heart := lipgloss.NewStyle().Background(aboutBg).Foreground(heartColor).Bold(focused).
		Width(max(1, width)).Align(lipgloss.Center).Render(heartText)

	heartBlock := lipgloss.NewStyle().
		Background(aboutBg).
		Render(heart)
	gap := lipgloss.NewStyle().
		Background(aboutBg).
		Width(max(1, width)).
		Render("")

	return lipgloss.NewStyle().
		Background(aboutBg).
		PaddingTop(1).
		Render(lipgloss.JoinVertical(lipgloss.Left, signoff, gap, heartBlock))
}

func (s Settings) renderAboutHeroTextLine(text string, width, row int, bold bool) string {
	runes := []rune(text)
	if len(runes) > width {
		runes = []rune(truncate(text, width))
	}

	var b strings.Builder
	for i := 0; i < width; i++ {
		ch := ' '
		if i < len(runes) {
			ch = runes[i]
		}
		bg := aboutHeroBackground(s.aboutGradientFrame, row, i, width)
		fg := aboutHeroTextForeground(bg, row, ch)
		b.WriteString(renderAboutHeroCell(ch, bg, fg, bold && ch != ' '))
	}
	return b.String()
}

func renderAboutHeroCell(ch rune, bg, fg lipgloss.Color, bold bool) string {
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Bold(bold).
		Render(string(ch))
}

func aboutHeroBackground(frame, row, col, width int) lipgloss.Color {
	return lipgloss.Color("#000000")
}

func aboutHeroTextForeground(bg lipgloss.Color, row int, ch rune) lipgloss.Color {
	// Title row (row 0): bright accent for "TIDEMAIL"
	if row == 0 && ch != ' ' {
		return lipgloss.Color("#84c5d4")
	}
	// Tagline row (row 1): dimmed text
	if row == 1 && ch != ' ' {
		return readableText(lipgloss.Color("#84c5d4"), bg, 3.5)
	}
	// Signal bar (row 2): Cylon red-white glow
	if row == 2 {
		return readableText(lipgloss.Color("#ff4444"), bg, 4.5)
	}
	// Default: dim text for spaces etc.
	return readableText(lipgloss.Color("#b3b1ad"), bg, 4.5)
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}
