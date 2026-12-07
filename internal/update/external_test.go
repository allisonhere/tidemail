package update

import (
	"errors"
	"net/http"
	"testing"
)

const testPackageManagerCommand = "sudo apt upgrade tidemail"

func setUpdatesManagedExternally(t *testing.T, command string) {
	t.Helper()
	orig := UpdatesManagedExternally
	UpdatesManagedExternally = command
	t.Cleanup(func() { UpdatesManagedExternally = orig })
}

func TestUpdatesManagedByPackageManager(t *testing.T) {
	setUpdatesManagedExternally(t, testPackageManagerCommand)
	if !UpdatesManagedByPackageManager() {
		t.Fatal("expected packaged build to be detected")
	}
	if got, want := PackageManagerUpdateCommand(), testPackageManagerCommand; got != want {
		t.Fatalf("PackageManagerUpdateCommand() = %q, want %q", got, want)
	}
}

func TestUpdatesNotManagedExternallyByDefault(t *testing.T) {
	setUpdatesManagedExternally(t, "")
	if UpdatesManagedByPackageManager() {
		t.Fatal("a normal build must not be treated as packaged")
	}
}

func TestManualUpdateCommandUsesPackageManagerCommand(t *testing.T) {
	setUpdatesManagedExternally(t, testPackageManagerCommand)
	if got, want := ManualUpdateCommand(), testPackageManagerCommand; got != want {
		t.Fatalf("ManualUpdateCommand() = %q, want %q", got, want)
	}
}

func TestInstallNeverReplacesExternallyManagedBinary(t *testing.T) {
	setUpdatesManagedExternally(t, testPackageManagerCommand)
	result, err := (&Updater{}).Install(DownloadedAsset{BinaryPath: "/tmp/tidemail"}, "/usr/bin/tidemail")
	if err != nil {
		t.Fatalf("Install returned error: %v", err)
	}
	if !result.RequiresManual || result.ManualCommand != testPackageManagerCommand {
		t.Fatalf("Install result = %+v, want package manager command", result)
	}
}

func TestCheckRefusesExternallyManagedBeforeRequest(t *testing.T) {
	setUpdatesManagedExternally(t, testPackageManagerCommand)
	updater := &Updater{HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("packaged build must not query GitHub")
		return nil, nil
	})}}
	if _, err := updater.Check("1.11.0"); !errors.Is(err, ErrUpdatesManagedExternally) {
		t.Fatalf("Check error = %v, want ErrUpdatesManagedExternally", err)
	}
}
