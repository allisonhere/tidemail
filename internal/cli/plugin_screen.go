package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// maxScreenFixtureBytes bounds a --screen-fixture file.
const maxScreenFixtureBytes = 1 << 20

// readScreenFixture reads the events a developer wants replayed after the open
// event: a JSON array of {"type":"action","action":…,"item":…,"values":{…}}.
// "type" may be left out; it means "action".
func readScreenFixture(path string) ([]plugin.ScreenEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("screen fixture: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxScreenFixtureBytes+1))
	if err != nil {
		return nil, fmt.Errorf("screen fixture: %w", err)
	}
	if len(data) > maxScreenFixtureBytes {
		return nil, fmt.Errorf("screen fixture is larger than %d bytes", maxScreenFixtureBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var events []plugin.ScreenEvent
	if err := dec.Decode(&events); err != nil {
		return nil, fmt.Errorf("screen fixture: %w", err)
	}
	if dec.More() {
		return nil, errors.New("screen fixture: trailing data after the event list")
	}
	for i := range events {
		if events[i].Type == "" {
			events[i].Type = plugin.EventAction
		}
		if events[i].Type == plugin.EventOpen {
			return nil, fmt.Errorf("screen fixture: event %d is an open event; the test always opens first", i+1)
		}
	}
	return events, nil
}

// testScreens opens the plugin's screen and replays the fixture events, the
// way TideMail would drive it: state is threaded from one reply to the next, an
// event is refused when the previous screen would not have offered it, a
// preview is allowed only after an action declared with preview, and every
// response goes through the same parser and permission checks the app uses.
// It stops at the first failure.
func testScreens(ctx context.Context, p plugin.Plugin, opts testOptions, settings map[string]any, secrets map[string]string, events []plugin.ScreenEvent) []testCheck {
	var checks []testCheck
	var state json.RawMessage
	var last *plugin.Screen
	closed := false

	all := append([]plugin.ScreenEvent{{Type: plugin.EventOpen}}, events...)
	for i, ev := range all {
		name := plugin.MethodScreen
		if i > 0 {
			name = fmt.Sprintf("%s step %d (%s)", plugin.MethodScreen, i, ev.Action)
		}
		fail := func(err error) []testCheck {
			return append(checks, testCheck{Name: name, Status: "fail", Error: sanitizeError(err.Error())})
		}
		if closed {
			return fail(errors.New("the plugin closed the screen earlier; there is nothing to send this event to"))
		}
		if err := ev.Validate(); err != nil {
			return fail(err)
		}
		if last != nil {
			if err := last.CheckEvent(ev); err != nil {
				return fail(err)
			}
		}
		sr := plugin.ScreenRequest{Event: ev, State: state}
		if p.Manifest.Permissions.ThemePreview {
			sr.Context = &plugin.ScreenContext{}
			sr.AllowPreview = i > 0 && actionAllowsPreview(last, ev.Action)
		}
		data, err := json.Marshal(sr)
		if err != nil {
			return fail(err)
		}
		req, err := plugin.NewRequest(plugin.MethodScreen, data)
		if err != nil {
			return fail(err)
		}
		req.Settings = settings
		resp, err := plugin.Invoke(ctx, p, req, opts.timeout, secrets)
		if err == nil && !resp.OK {
			err = resp.Error
		}
		if err != nil {
			return fail(err)
		}
		res, err := plugin.ParseScreenResponse(resp.Data)
		if err != nil {
			return fail(err)
		}
		if err := plugin.CheckScreenResult(p.Manifest, sr, res); err != nil {
			return fail(err)
		}
		state = res.State
		checks = append(checks, testCheck{Name: name, Status: "pass", Detail: describeScreenResult(res)})
		switch {
		case res.Close != nil:
			closed = true
		default:
			last = res.Screen
		}
	}
	return checks
}

func actionAllowsPreview(s *plugin.Screen, id string) bool {
	if s == nil {
		return false
	}
	for _, a := range s.Actions {
		if a.ID == id {
			return a.Preview
		}
	}
	return false
}

// describeScreenResult is the one-line summary shown next to a passing step.
func describeScreenResult(res plugin.ScreenResult) string {
	if res.Close != nil {
		return "closed"
	}
	sc := res.Screen
	d := fmt.Sprintf("%q, %s", sc.Title, countNoun(len(sc.Actions), "action", "actions"))
	switch {
	case sc.List != nil:
		d += ", " + countNoun(len(sc.List.Items), "item", "items")
	case len(sc.Form) > 0:
		d += ", " + countNoun(len(sc.Form), "field", "fields")
	}
	if res.Preview != nil {
		d += fmt.Sprintf(", preview %q", res.Preview.Label)
	}
	return d
}
