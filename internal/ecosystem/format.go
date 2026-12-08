package ecosystem

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/allisonhere/tidewire/svc"
)

// FormatSlots renders proposed meeting times as text for a message body, in
// the given IANA zone (the local zone when zone is empty or unknown):
//
//	Here are some times that work for me:
//	  - Thu Dec 10, 10:00–10:30 CET
func FormatSlots(slots []svc.Slot, zone string) string {
	loc := time.Local
	if zone != "" {
		if l, err := time.LoadLocation(zone); err == nil {
			loc = l
		}
	}
	var b strings.Builder
	b.WriteString("Here are some times that work for me:\n")
	for _, s := range slots {
		st, en := s.Start.In(loc), s.End.In(loc)
		b.WriteString("  - " + st.Format("Mon Jan 2, 15:04") + "–" + en.Format("15:04 MST") + "\n")
	}
	return b.String()
}

// MaxTitle bounds an event title made from a message subject.
const MaxTitle = 200

// BuildEventDraft turns the fields of the "create event from this message"
// form into the event TideCal is asked to create. date is YYYY-MM-DD, clock
// is HH:MM (24 hour), minutes is the length, 1 to 1440. The times stay
// unzoned: zone, when known, tells TideCal which zone they are in. Nothing
// from the message beyond the title the user confirmed goes into the event.
func BuildEventDraft(title, date, clock, minutes, location, zone string) (svc.EventDraft, error) {
	title = Clean(title, MaxTitle)
	if title == "" {
		return svc.EventDraft{}, fmt.Errorf("the event needs a title")
	}
	start, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(date)+" "+strings.TrimSpace(clock), time.UTC)
	if err != nil {
		return svc.EventDraft{}, fmt.Errorf("use a date like 2026-12-10 and a time like 14:30")
	}
	n, err := strconv.Atoi(strings.TrimSpace(minutes))
	if err != nil || n < 1 || n > 1440 {
		return svc.EventDraft{}, fmt.Errorf("the length is 1 to 1440 minutes")
	}
	const layout = "2006-01-02T15:04:05"
	return svc.EventDraft{Title: title, Start: start.Format(layout), End: start.Add(time.Duration(n) * time.Minute).Format(layout),
		Zone: zone, Location: Clean(location, 200)}, nil
}

// EventKey is the idempotency key for creating an event from a message: the
// same message with the same title and start always names the same event, so
// pressing the key twice, or a retry after a lost reply, creates one event.
func EventKey(messageRef string, d svc.EventDraft) string {
	return "tidemail-event-" + hash(messageRef+"\x00"+d.Title+"\x00"+d.Start+"\x00"+d.End)
}

// LocalZone returns the IANA name of the local time zone ("Europe/Berlin"),
// or "" when it cannot be told: Go reports "Local" for the system zone, which
// TideCal cannot use.
func LocalZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" && tz != "Local" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, rest, ok := strings.Cut(target, "zoneinfo/"); ok {
			if _, err := time.LoadLocation(rest); err == nil {
				return rest
			}
		}
	}
	return ""
}
