package ui

import (
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/update"
)

func TestExternallyManagedBuildSkipsUpdateChecksAndShowsPackageManagerSettings(t *testing.T) {
	const command = "sudo apt upgrade tidemail"
	orig := update.UpdatesManagedExternally
	update.UpdatesManagedExternally = command
	t.Cleanup(func() { update.UpdatesManagedExternally = orig })

	m := NewModel(nil, config.DefaultConfig(), "1.11.0", false)
	if !m.packagedBuild {
		t.Fatal("expected packaged build to be detected")
	}
	if cmd := m.maybeCheckForUpdatesCmd(false); cmd != nil {
		t.Fatal("packaged build must not schedule a startup update check")
	}

	m.pendingUpdateInstall = true
	m.updateState = updateStateAvailable
	m.updateInfo.Version = "v9.9.9"
	if m.showAvailableUpdatePrompt() {
		t.Fatal("packaged build must not offer a GitHub update")
	}
	_ = m.checkForUpdatesCmd(true)
	if m.updateState != updateStateIdle || m.pendingUpdateInstall {
		t.Fatalf("blocked check left state=%v pending=%v", m.updateState, m.pendingUpdateInstall)
	}

	state := m.settingsUpdateState()
	if !state.managed {
		t.Fatal("settings update state must be marked managed")
	}
	if got := state.manualCommand; got != command {
		t.Fatalf("manual command = %q, want %q", got, command)
	}

	s := newSettings(config.DefaultConfig(), state)
	fields := s.sectionFields(ssUpdates)
	if len(fields) != 2 || fields[0] != sfBackToSections || fields[1] != sfUpdateManualCommand {
		t.Fatalf("packaged update fields = %v, want [back, manual command]", fields)
	}
}
