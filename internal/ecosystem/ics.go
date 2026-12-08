package ecosystem

import (
	"bytes"
	"strings"
)

// ICSMethod reads the METHOD property of an iCalendar object (REQUEST,
// CANCEL, REPLY and so on) without otherwise interpreting it: TideCal is the
// only parser of invitations. It returns "" when the property is missing or
// is not one of the methods RFC 5546 defines, so hostile text never reaches a
// display through this field.
func ICSMethod(data []byte) string {
	if len(data) > MaxAttachmentBytes {
		data = data[:MaxAttachmentBytes]
	}
	depth := 0
	for _, line := range bytes.Split(data, []byte("\n")) {
		l := strings.ToUpper(strings.TrimSpace(string(line)))
		switch {
		case strings.HasPrefix(l, "BEGIN:"):
			depth++
		case strings.HasPrefix(l, "END:"):
			depth--
		case depth == 1 && strings.HasPrefix(l, "METHOD:"):
			m := strings.TrimSpace(strings.TrimPrefix(l, "METHOD:"))
			switch m {
			case "REQUEST", "CANCEL", "REPLY", "PUBLISH", "COUNTER", "REFRESH", "ADD", "DECLINECOUNTER":
				return m
			}
			return ""
		}
	}
	return ""
}
