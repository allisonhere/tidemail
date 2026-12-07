package config

import (
	"fmt"
	"net/mail"
	"reflect"
	"slices"
	"strings"
)

// IdentityConfig is an extra sending address on an account with signatures of
// its own, like a Thunderbird identity: the account stays one mailbox and one
// sync. An empty Signature or SignatureHTMLFile falls back to the account's
// value for that field.
type IdentityConfig struct {
	From              string `toml:"from"`
	Signature         string `toml:"signature"`
	SignatureHTMLFile string `toml:"signature_html_file,omitempty"`
}

// SplitAddressList parses a comma-separated address list, such as an account's
// aliases, into one canonical entry per address: "Name <addr>" when the name
// needs no quoting, the bare address when there is no name, and the quoted
// RFC 5322 form otherwise. A list that does not parse yields nothing.
func SplitAddressList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	addresses, err := mail.ParseAddressList(raw)
	if err != nil {
		return nil
	}
	result := make([]string, 0, len(addresses))
	for _, address := range addresses {
		result = append(result, formatAddress(address))
	}
	return result
}

func formatAddress(address *mail.Address) string {
	switch {
	case address.Name == "":
		return address.Address
	case !strings.ContainsAny(address.Name, `,\"<>`):
		return address.Name + " <" + address.Address + ">"
	default:
		return address.String()
	}
}

// ParseSendingAddress returns the canonical form of a sending address, such as
// an identity's From, and its lowercase bare address. It accepts exactly one
// address containing "@".
func ParseSendingAddress(from string) (formatted, bare string, err error) {
	address, err := mail.ParseAddress(strings.TrimSpace(from))
	if err != nil {
		return "", "", err
	}
	if !strings.Contains(address.Address, "@") {
		return "", "", fmt.Errorf("no @ in address")
	}
	return formatAddress(address), strings.ToLower(address.Address), nil
}

// bareAddress returns the lowercase address in s, or "" if s is not one
// address. Display names never count.
func bareAddress(s string) string {
	address, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return strings.ToLower(address.Address)
}

// SendingAddresses lists the addresses this account can send as besides its
// own From: the aliases, then each identity, in order. An address listed
// twice keeps its first position. An identity whose From is not a usable
// address is left out (IdentityWarnings reports it).
func (a AccountConfig) SendingAddresses() []string {
	var out []string
	seen := map[string]bool{}
	add := func(formatted, bare string) {
		if bare == "" || seen[bare] {
			return
		}
		seen[bare] = true
		out = append(out, formatted)
	}
	for _, alias := range SplitAddressList(a.Aliases) {
		add(alias, bareAddress(alias))
	}
	for _, identity := range a.Identities {
		if formatted, bare, err := ParseSendingAddress(identity.From); err == nil {
			add(formatted, bare)
		}
	}
	return out
}

// ForSender returns a copy of the account set up to send as from: From is
// replaced, and when from matches an identity (by bare address, ignoring case
// and display name) that identity's non-empty signature fields replace the
// account's. An empty from returns the account unchanged.
func (a AccountConfig) ForSender(from string) AccountConfig {
	if from == "" {
		return a
	}
	a.From = from
	bare := bareAddress(from)
	if bare == "" {
		return a
	}
	for _, identity := range a.Identities {
		_, identityBare, err := ParseSendingAddress(identity.From)
		if err != nil || identityBare != bare {
			continue
		}
		if strings.TrimSpace(identity.Signature) != "" {
			a.Signature = identity.Signature
		}
		if strings.TrimSpace(identity.SignatureHTMLFile) != "" {
			a.SignatureHTMLFile = identity.SignatureHTMLFile
		}
		break
	}
	return a
}

// Equal reports whether a and b are the same account settings, field for
// field. AccountConfig holds a slice (Identities), so it cannot be compared
// with ==; the remaining fields are compared one by one.
func (a AccountConfig) Equal(b AccountConfig) bool {
	if !slices.Equal(a.Identities, b.Identities) {
		return false
	}
	a.Identities, b.Identities = nil, nil
	return reflect.DeepEqual(a, b)
}

// IdentityWarnings describes identities that cannot be used because their
// From is not one email address. Those identities are skipped rather than
// stopping the config from loading; the account form will not save them.
func IdentityWarnings(cfg Config) []string {
	var warnings []string
	for _, account := range cfg.Accounts {
		name := account.Name
		if name == "" {
			name = account.User
		}
		for i, identity := range account.Identities {
			if _, _, err := ParseSendingAddress(identity.From); err != nil {
				warnings = append(warnings, fmt.Sprintf("account %q identity %d: from %q is not an email address; it is not offered as a sender", name, i+1, identity.From))
			}
		}
	}
	return warnings
}
