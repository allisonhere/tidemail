// Command tidemail-plugin-screen is the smallest useful ui.screen plugin: a
// to-do list. It describes screens (a list, then a form) and TideMail draws
// them, asks before deleting, and calls back once per key press. The plugin
// keeps nothing between calls: the whole list travels in "state", which
// TideMail stores verbatim and sends back.
//
// It uses only the standard library, so it can be copied out of this
// repository as is. See docs/plugins/ui.md.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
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
	API       int    `json:"api"`
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	OK        bool   `json:"ok"`
	Data      any    `json:"data,omitempty"`
	Error     *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type screenRequest struct {
	Event struct {
		Type   string         `json:"type"`
		Action string         `json:"action"`
		Item   string         `json:"item"`
		Values map[string]any `json:"values"`
	} `json:"event"`
	State json.RawMessage `json:"state"`
}

// state is the plugin's whole memory.
type state struct {
	Screen string   `json:"screen"` // "list" or "add"
	Tasks  []string `json:"tasks"`
}

type obj = map[string]any

func main() { os.Exit(run(os.Stdin, os.Stdout)) }

func run(in io.Reader, out io.Writer) int {
	var req request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "unreadable request:", err)
		return 1
	}
	resp := response{API: apiVersion, Type: "response", RequestID: req.RequestID, OK: true}
	switch req.Method {
	case "ping":
		resp.Data = obj{"message": "pong"}
	case "ui.screen":
		var sr screenRequest
		if err := json.Unmarshal(req.Data, &sr); err != nil {
			resp.OK, resp.Error = false, &struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}{"bad_request", "unreadable ui.screen data"}
			break
		}
		resp.Data = handle(sr)
	default:
		resp.OK, resp.Error = false, &struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{"unsupported_method", "unsupported method"}
	}
	if err := json.NewEncoder(out).Encode(resp); err != nil {
		return 1
	}
	return 0
}

func handle(sr screenRequest) obj {
	var st state
	if sr.Event.Type != "open" {
		_ = json.Unmarshal(sr.State, &st) // bad state starts over
	}
	switch {
	case sr.Event.Type == "open":
		return listScreen(st, "")
	case sr.Event.Action == "add":
		return addScreen(st, "")
	case sr.Event.Action == "cancel":
		return listScreen(st, "")
	case sr.Event.Action == "save":
		title, _ := sr.Event.Values["title"].(string)
		title = strings.TrimSpace(title)
		if title == "" {
			return addScreen(st, "A task needs a title")
		}
		st.Tasks = append(st.Tasks, title)
		return listScreen(st, "Added")
	case sr.Event.Action == "done":
		if i, err := strconv.Atoi(sr.Event.Item); err == nil && i >= 0 && i < len(st.Tasks) {
			st.Tasks = append(st.Tasks[:i], st.Tasks[i+1:]...)
			return listScreen(st, "Done")
		}
	}
	return listScreen(st, "")
}

func listScreen(st state, note string) obj {
	st.Screen = "list"
	items := []obj{}
	for i, t := range st.Tasks {
		items = append(items, obj{"id": strconv.Itoa(i), "label": clip(t, 80)})
	}
	screen := obj{
		"title": "Tasks",
		"list":  obj{"items": items, "empty": "Nothing to do. Press n to add a task."},
		"actions": []obj{
			{"id": "add", "label": "Add", "scope": "screen", "key": "n", "default": len(st.Tasks) == 0},
			{"id": "done", "label": "Done", "default": len(st.Tasks) > 0, "confirmation": obj{"title": "Finish task?", "text": "The task is removed from the list."}},
		},
	}
	if note != "" {
		screen["message"] = obj{"text": note, "tone": "positive"}
	}
	return obj{"screen": screen, "state": st}
}

func addScreen(st state, problem string) obj {
	st.Screen = "add"
	screen := obj{
		"title": "New task",
		"form": obj{"fields": []obj{
			{"id": "title", "label": "Title", "type": "text", "value": "", "max": 80},
		}},
		"actions": []obj{
			{"id": "save", "label": "Save", "default": true},
			{"id": "cancel", "label": "Cancel"},
		},
	}
	if problem != "" {
		screen["message"] = obj{"text": problem, "tone": "critical"}
	}
	return obj{"screen": screen, "state": st}
}

// clip keeps text within a screen limit, counting characters.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
