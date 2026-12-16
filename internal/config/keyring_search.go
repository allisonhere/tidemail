package config

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
)

const (
	secretsName  = "org.freedesktop.secrets"
	gnomeKeyring = "org.gnome.keyring"
)

// savedKeyringItems counts TideMail's items in GNOME Keyring, locked ones
// included. Unlike storing or reading a secret, it never asks the user to unlock
// anything. It is a variable so tests can stand in for the session's keyring.
var savedKeyringItems = searchGnomeKeyring

var keyringSearchFailed atomic.Bool

// keyringHoldsNothing reports that the keyring is known to have no TideMail item,
// so there is nothing to read and no reason to make the user unlock it. Any doubt
// (no session bus, another keyring, an error) is false: the caller then probes the
// keychain as usual, and the keyring is not asked again, so one that is slow to
// answer costs one wait. Otherwise it is asked on every call, because a secret may
// be stored at any time, by this process or another.
func keyringHoldsNothing() bool {
	if runtime.GOOS != "linux" || keyringSearchFailed.Load() || !keyringInstalledFor(runtime.GOOS) {
		return false
	}
	n, err := savedKeyringItems()
	if err != nil {
		keyringSearchFailed.Store(true)
	}
	return err == nil && n == 0
}

func searchGnomeKeyring() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keyringOpTimeout)
	defer cancel()
	conn, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.Auth(nil); err != nil {
		return 0, err
	}
	if err := conn.Hello(); err != nil {
		return 0, err
	}

	// Ask only GNOME Keyring. KeePassXC answers "none" while its database is
	// locked, or opens its unlock window just to search. Starting the service is
	// what the keychain tool would do anyway.
	var started uint32
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.StartServiceByName", 0, secretsName, uint32(0)).Store(&started); err != nil {
		return 0, err
	}
	var secrets, gnome string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, secretsName).Store(&secrets); err != nil {
		return 0, err
	}
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, gnomeKeyring).Store(&gnome); err != nil {
		return 0, err
	}
	if secrets != gnome {
		return 0, errors.New("the keyring is not GNOME Keyring")
	}

	var unlocked, locked []dbus.ObjectPath
	err = conn.Object(secretsName, "/org/freedesktop/secrets").CallWithContext(ctx,
		"org.freedesktop.Secret.Service.SearchItems", 0,
		map[string]string{"application": keyringApp}).Store(&unlocked, &locked)
	if err != nil {
		return 0, err
	}
	return len(unlocked) + len(locked), nil
}
