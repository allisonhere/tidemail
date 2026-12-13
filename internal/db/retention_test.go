package db

import (
	"testing"
	"time"
)

func TestRetentionPolicyValidationAndConfirmation(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	acc, _ := database.AddAccount("", "A", "")

	good := RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 14, Action: RetentionTrash, ProtectStarred: true, ProtectUnread: true, Enabled: true}
	for name, bad := range map[string]RetentionPolicy{
		"no account":   {Mailbox: "x", Days: 1, Action: RetentionTrash},
		"no folder":    {AccountID: acc, Days: 1, Action: RetentionTrash},
		"zero days":    {AccountID: acc, Mailbox: "x", Days: 0, Action: RetentionTrash},
		"huge":         {AccountID: acc, Mailbox: "x", Days: 99999, Action: RetentionTrash},
		"move no dest": {AccountID: acc, Mailbox: "x", Days: 1, Action: RetentionMove},
		"move to self": {AccountID: acc, Mailbox: "x", Days: 1, Action: RetentionMove, Target: "X"},
		"unknown":      {AccountID: acc, Mailbox: "x", Days: 1, Action: "delete"},
	} {
		if _, err := database.UpsertRetentionPolicy(bad); err == nil {
			t.Errorf("%s: expected a validation error (there is no delete action)", name)
		}
	}

	id, err := database.UpsertRetentionPolicy(good)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.ConfirmRetentionPolicy(id); err != nil {
		t.Fatal(err)
	}
	get := func() RetentionPolicy {
		ps, _ := database.ListRetentionPolicies()
		return ps[0]
	}
	if !get().Confirmed {
		t.Fatal("confirmation should stick")
	}
	// Switching off and on, or renaming nothing, keeps it confirmed.
	good.ID = id
	good.Enabled = false
	database.UpsertRetentionPolicy(good) //nolint:errcheck
	if !get().Confirmed {
		t.Fatal("turning a policy off must not withdraw its confirmation")
	}
	// Changing what it moves does.
	good.Days = 3
	database.UpsertRetentionPolicy(good) //nolint:errcheck
	if got := get(); got.Confirmed || got.Days != 3 {
		t.Fatalf("a changed policy must be previewed again: %+v", got)
	}
}

func TestRetentionHistoryOutlivesThePolicy(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	acc, _ := database.AddAccount("", "A", "")
	id, _ := database.UpsertRetentionPolicy(RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 7, Action: RetentionTrash, Enabled: true})

	when := time.Now().Add(-time.Hour)
	if err := database.RecordRetentionRun(RetentionRun{PolicyID: id, Summary: "Alerts → Trash after 1w", RanAt: when, Moved: 3, Protected: 1, More: true}); err != nil {
		t.Fatal(err)
	}
	ps, _ := database.ListRetentionPolicies()
	if ps[0].LastRun.Unix() != when.Unix() || !ps[0].LastMore {
		t.Fatalf("policy not stamped: %+v", ps[0])
	}
	database.DeleteRetentionPolicy(id) //nolint:errcheck
	runs, _ := database.ListRetentionRuns(10)
	if len(runs) != 1 || runs[0].Summary != "Alerts → Trash after 1w" || runs[0].Moved != 3 || !runs[0].More {
		t.Fatalf("history = %+v", runs)
	}
}

// A month age round-trips, and changing it asks for a new preview.
func TestRetentionPolicyMonthsRoundTrip(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	acc, _ := database.AddAccount("", "A", "")
	p := RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 182, Months: 6, Action: RetentionTrash, Enabled: true}
	id, err := database.UpsertRetentionPolicy(p)
	if err != nil {
		t.Fatal(err)
	}
	database.ConfirmRetentionPolicy(id) //nolint:errcheck
	ps, _ := database.ListRetentionPolicies()
	if len(ps) != 1 || ps[0].Months != 6 || ps[0].Days != 182 || !ps[0].Confirmed {
		t.Fatalf("stored %+v", ps)
	}
	p.ID, p.Months, p.Days = id, 7, 212
	if _, err := database.UpsertRetentionPolicy(p); err != nil {
		t.Fatal(err)
	}
	if ps, _ = database.ListRetentionPolicies(); ps[0].Months != 7 || ps[0].Confirmed {
		t.Fatalf("a new age should need a new preview: %+v", ps[0])
	}
	if err := ValidateRetentionPolicy(RetentionPolicy{AccountID: acc, Mailbox: "x", Days: 1, Months: 121, Action: RetentionTrash}); err == nil {
		t.Fatal("121 months should be refused")
	}
}
