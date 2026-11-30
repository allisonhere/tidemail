// Command tidemail-plugin-theme-studio is TideMail's first-party theme manager.
// It is a ui.screen plugin: it describes screens (a library of custom themes, a
// file browser, an editor form) and TideMail draws them, asks for confirmation,
// runs the color picker and shows the preview. The plugin itself only does file
// work, through the same hardened store TideMail uses to read theme files
// (internal/themefile): no symbolic links are followed, writes never overwrite
// by accident, and every file is validated on the way in and out.
//
// See docs/plugins/ui.md for the protocol and docs/themes.md for the theme file
// format. Because it imports TideMail's internal packages it lives in this
// repository and is built from it; it is not meant to be copied out.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/allisonhere/tidemail/internal/config"
)

const apiVersion = 1

type request struct {
	API       int             `json:"api"`
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"`
	Method    string          `json:"method"`
	Data      json.RawMessage `json:"data,omitempty"`
}

type response struct {
	API       int        `json:"api"`
	Type      string     `json:"type"`
	RequestID string     `json:"request_id"`
	OK        bool       `json:"ok"`
	Data      any        `json:"data,omitempty"`
	Error     *errorBody `json:"error,omitempty"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func main() { os.Exit(run(os.Stdin, os.Stdout, os.Stderr)) }

// run answers exactly one request.
func run(in io.Reader, out, errOut io.Writer) int {
	var req request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		fmt.Fprintln(errOut, "theme-studio: unreadable request:", err)
		return 1
	}
	resp := response{API: apiVersion, Type: "response", RequestID: req.RequestID, OK: true}
	switch req.Method {
	case "ping":
		resp.Data = map[string]string{"message": "pong"}
	case "ui.screen":
		var sr screenRequest
		if err := json.Unmarshal(req.Data, &sr); err != nil {
			resp.OK, resp.Error = false, &errorBody{Code: "bad_request", Message: "unreadable ui.screen data"}
			break
		}
		data, err := handle(sr)
		if err != nil {
			resp.OK, resp.Error = false, &errorBody{Code: "failed", Message: plain(err.Error(), 200)}
			break
		}
		resp.Data = data
	default:
		resp.OK, resp.Error = false, &errorBody{Code: "unsupported_method", Message: plain(req.Method, 60)}
	}
	if err := json.NewEncoder(out).Encode(resp); err != nil {
		fmt.Fprintln(errOut, "theme-studio:", err)
		return 1
	}
	return 0
}

// ── Request and screen wire types ────────────────────────────────────────────

type screenRequest struct {
	Event   event           `json:"event"`
	State   json.RawMessage `json:"state"`
	Context struct {
		ActiveTheme string `json:"active_theme"`
	} `json:"context"`
}

type event struct {
	Type   string         `json:"type"`
	Action string         `json:"action"`
	Item   string         `json:"item"`
	Values map[string]any `json:"values"`
}

type message struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"`
}

type item struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Tone   string `json:"tone,omitempty"`
}

type page struct {
	Number int `json:"number"`
	Total  int `json:"total"`
}

type list struct {
	Label      string `json:"label,omitempty"`
	Empty      string `json:"empty,omitempty"`
	Items      []item `json:"items"`
	Filterable bool   `json:"filterable,omitempty"`
	Page       *page  `json:"page,omitempty"`
}

type option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type field struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Value       any    `json:"value,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Max         int    `json:"max,omitempty"`
	Optional    bool   `json:"optional,omitempty"`
}

type form struct {
	Fields []field `json:"fields"`
}

type confirmation struct {
	Title       string `json:"title"`
	Text        string `json:"text,omitempty"`
	Destructive bool   `json:"destructive,omitempty"`
}

type action struct {
	ID             string        `json:"id"`
	Label          string        `json:"label"`
	Key            string        `json:"key,omitempty"`
	Scope          string        `json:"scope,omitempty"`
	Default        bool          `json:"default,omitempty"`
	Enabled        *bool         `json:"enabled,omitempty"`
	DisabledReason string        `json:"disabled_reason,omitempty"`
	Confirmation   *confirmation `json:"confirmation,omitempty"`
	Preview        bool          `json:"preview,omitempty"`
}

type view struct {
	Title  string      `json:"title"`
	Blocks []viewBlock `json:"blocks"`
}

type viewBlock struct {
	Type  string       `json:"type"`
	Title string       `json:"title,omitempty"`
	Text  string       `json:"text,omitempty"`
	Items []swatchItem `json:"items,omitempty"`
}

type swatchItem struct {
	Label string `json:"label"`
	Color string `json:"color"`
}

type screen struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle,omitempty"`
	View     *view    `json:"view,omitempty"`
	List     *list    `json:"list,omitempty"`
	Form     *form    `json:"form,omitempty"`
	Actions  []action `json:"actions,omitempty"`
	Message  *message `json:"message,omitempty"`
}

type previewPalette struct {
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Accent     string `json:"accent"`
	Muted      string `json:"muted,omitempty"`
	Selection  string `json:"selection,omitempty"`
	Surface    string `json:"surface,omitempty"`
	Unread     string `json:"unread,omitempty"`
}

type preview struct {
	ID      string         `json:"id,omitempty"`
	Label   string         `json:"label"`
	Palette previewPalette `json:"palette"`
}

type reply struct {
	Screen  *screen  `json:"screen"`
	Preview *preview `json:"preview,omitempty"`
	State   state    `json:"state"`
}

// ── Plain text ───────────────────────────────────────────────────────────────

// plain makes s safe for a screen: valid UTF-8, no control, format or
// line-break characters, at most n characters (cut with an ellipsis).
func plain(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	s = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return '?'
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:max(0, n-1)]) + "…"
	}
	return s
}

// tail keeps the end of a long path, where the interesting part is.
func tail(s string, n int) string {
	s = plain(s, 1<<20)
	if r := []rune(s); len(r) > n {
		return "…" + string(r[len(r)-n+1:])
	}
	return s
}

func msg(tone, format string, args ...any) *message {
	return &message{Text: plain(fmt.Sprintf(format, args...), 120), Tone: tone}
}

func themesDir() (string, error) {
	dir, err := config.ThemesDir()
	if err != nil {
		return "", errors.New("cannot find the TideMail configuration directory")
	}
	return dir, nil
}
