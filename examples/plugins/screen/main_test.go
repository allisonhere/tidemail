package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// step sends one ui.screen event and returns the validated response.
func step(t *testing.T, st json.RawMessage, event string) plugin.ScreenResult {
	t.Helper()
	data := `{"event":` + event
	if st != nil {
		data += `,"state":` + string(st)
	}
	data += `}`
	in := `{"api":1,"type":"request","request_id":"r","method":"ui.screen","data":` + data + `}`
	var out bytes.Buffer
	if code := run(strings.NewReader(in), &out); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var resp struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("response %s: %v", out.String(), err)
	}
	res, err := plugin.ParseScreenResponse(resp.Data)
	if err != nil {
		t.Fatalf("TideMail would reject this response: %v\n%s", err, resp.Data)
	}
	return res
}

func TestManifestLoads(t *testing.T) {
	m, err := plugin.LoadManifest("plugin.toml")
	if err != nil {
		t.Fatal(err)
	}
	if m.DefaultLaunch() != plugin.CapabilityScreen {
		t.Fatalf("default launch %q", m.DefaultLaunch())
	}
}

func TestAddAndFinishATask(t *testing.T) {
	res := step(t, nil, `{"type":"open"}`)
	if len(res.Screen.List.Items) != 0 {
		t.Fatal("a new list is empty")
	}
	res = step(t, res.State, `{"type":"action","action":"add"}`)
	if res.Screen.Form == nil {
		t.Fatal("add opens the form")
	}
	// An empty title is refused and the form stays.
	bad := step(t, res.State, `{"type":"action","action":"save","values":{"title":"  "}}`)
	if bad.Screen.Form == nil || bad.Screen.Message == nil {
		t.Fatal("an empty title must keep the form with a message")
	}
	res = step(t, res.State, `{"type":"action","action":"save","values":{"title":"Water plants"}}`)
	if items := res.Screen.List.Items; len(items) != 1 || items[0].Label != "Water plants" {
		t.Fatalf("items = %+v", items)
	}
	res = step(t, res.State, `{"type":"action","action":"done","item":"0"}`)
	if len(res.Screen.List.Items) != 0 {
		t.Fatal("done removes the task")
	}
}

func TestHostileStateAndItemsAreHarmless(t *testing.T) {
	res := step(t, json.RawMessage(`"not an object"`), `{"type":"action","action":"done","item":"99"}`)
	if res.Screen == nil || res.Screen.List == nil {
		t.Fatal("a bad state reopens the list")
	}
}
