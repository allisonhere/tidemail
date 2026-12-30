package config

import "fmt"

// KeyOverrides is the [keys] table: the keys of the shortcuts the user changed,
// by shortcut name. The names and what may be a key are the UI's business (see
// internal/ui/shortcuts.go), which reports entries it can't use.
type KeyOverrides map[string]KeyList

// KeyList is a shortcut's keys. In the file it is a list, or a single string
// for one key. An empty list means the shortcut has no key.
type KeyList []string

// UnmarshalTOML accepts "ctrl+o" as well as ["ctrl+o", "f4"].
func (l *KeyList) UnmarshalTOML(value any) error {
	switch v := value.(type) {
	case string:
		*l = KeyList{v}
		return nil
	case []any:
		out := KeyList{}
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return fmt.Errorf("[keys]: %v is not a key name", item)
			}
			out = append(out, s)
		}
		*l = out
		return nil
	}
	return fmt.Errorf("[keys]: %v is not a list of key names", value)
}
