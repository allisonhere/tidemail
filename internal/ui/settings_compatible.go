package ui

import (
	"strings"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/config"
)

// Settings → AI → OpenAI-compatible (issue #188): a preset or custom base URL,
// an optional API key, and a model. The key belongs to one address: changing
// the address swaps in that address's own saved key (or none), so a key typed
// for OpenRouter is never sent to some other server.

// compatProviderIdx is "OpenAI-compatible" in aiProviderIDs.
const compatProviderIdx = 5

// sameCompatAddress reports whether two base URLs share a key slot.
func sameCompatAddress(a, b string) bool {
	return config.CompatKeySlot(a) == config.CompatKeySlot(b)
}

// compatKeyValue is the key to use with the current address: the typed key
// when it was entered for this address, otherwise none.
func (s Settings) compatKeyValue() string {
	key := strings.TrimSpace(s.compatKeyInput.Value())
	if key == "" || !sameCompatAddress(s.compatURLInput.Value(), s.compatKeyFor) {
		return ""
	}
	return key
}

// compatAddressChanged follows a new base URL: the preset shown, and the key,
// which becomes that address's own saved key (or empty).
func (s *Settings) compatAddressChanged() {
	url := strings.TrimSpace(s.compatURLInput.Value())
	s.compatPresetIdx = ai.CompatPresetIndex(url)
	if sameCompatAddress(url, s.compatKeyFor) {
		return
	}
	s.clearAITestFeedback()
	key := ""
	if slot := config.CompatKeySlot(url); slot != "" {
		key = config.GetAIKey(slot)
	}
	s.compatKeyInput.SetValue(key)
	s.compatKeyFor = url
}

// selectCompatPreset picks a preset; one with an address fills in the URL.
func (s *Settings) selectCompatPreset(i int) {
	s.clearAITestFeedback()
	s.compatPresetIdx = i
	if u := ai.CompatPresets[i].URL; u != "" {
		s.compatURLInput.SetValue(u)
		s.compatAddressChanged()
		s.compatPresetIdx = i
	}
}
