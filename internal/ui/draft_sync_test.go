package ui

import (
	"errors"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
)

var errTestDraft = errors.New("disk full")

func TestDraftSyncIsOnByDefault(t *testing.T) {
	if !config.DefaultConfig().Display.SyncDrafts {
		t.Fatal("drafts must sync to the server unless the user turns it off")
	}
}

func TestDraftPushIsSupersededByLaterSavesAndHonorsTheSetting(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.cfg.Display.SyncDrafts = false
	if cmd := m.scheduleDraftPush(7, false); cmd != nil {
		t.Fatal("an upload was scheduled with draft sync turned off")
	}

	m.cfg.Display.SyncDrafts = true
	if cmd := m.scheduleDraftPush(7, false); cmd == nil {
		t.Fatal("no upload scheduled after a save")
	}
	first := m.draftPushGen[7]
	if cmd := m.scheduleDraftPush(7, false); cmd == nil {
		t.Fatal("no upload scheduled after a second save")
	}
	second := m.draftPushGen[7]

	if _, cmd := m.Update(DraftPushDueMsg{DraftID: 7, Gen: first}); cmd != nil {
		t.Fatal("an upload scheduled by an older save still ran")
	}
	if _, cmd := m.Update(DraftPushDueMsg{DraftID: 7, Gen: second}); cmd == nil {
		t.Fatal("the upload scheduled by the latest save did not run")
	}
}

func TestAcceptedAutosaveSchedulesAnUploadAndStaleOrDiscardedOnesDoNot(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.cfg.Display.SyncDrafts = true
	m.compose.saveSession, m.compose.saving = 1, true
	m.compose.saveRevision, m.compose.savingRevision = 1, 1

	// An acknowledgement for the save in flight schedules the upload.
	next, _ := m.Update(DraftSavedMsg{Session: 1, Revision: 1, DraftID: 9})
	if next.(Model).draftPushGen[9] == 0 {
		t.Fatal("a finished autosave did not schedule an upload")
	}

	// A stale acknowledgement, one for a draft being discarded, and a failed save schedule nothing.
	for name, mutate := range map[string]func(*Model, *DraftSavedMsg){
		"stale revision": func(_ *Model, msg *DraftSavedMsg) { msg.Revision = 0 },
		"discarding":     func(m *Model, _ *DraftSavedMsg) { m.compose.discardAfterSave = true },
		"failed save":    func(_ *Model, msg *DraftSavedMsg) { msg.Err = errTestDraft },
	} {
		mm := f.model
		mm.cfg.Display.SyncDrafts = true
		mm.compose.saveSession, mm.compose.saving = 1, true
		mm.compose.saveRevision, mm.compose.savingRevision = 1, 1
		msg := DraftSavedMsg{Session: 1, Revision: 1, DraftID: 11}
		mutate(&mm, &msg)
		next, _ := mm.Update(msg)
		if next.(Model).draftPushGen[11] != 0 {
			t.Fatalf("%s: an upload was scheduled", name)
		}
	}
}
