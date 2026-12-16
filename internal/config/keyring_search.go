package config

import (
	"context"
	"errors"
	"runtime"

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

// keyringHoldsNothing reports that the keyring is known to have no TideMail item,
// so there is nothing to read and no reason to make the user unlock it. Any doubt
// (no session bus, another keyring, an error) is false: the caller then probes the
// keychain as usual. It is asked again on every call, because a secret may be
// stored at any time, by this process or another.
func keyringHoldsNothing() bool {
	if runtime.GOOS != "linux" || !keyringInstalledFor(runtime.GOOS) {
		return false
	}
	n, err := savedKeyringItems()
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

	var unlocked, locked []dbus.ObjectPath
	err = conn.Object(secretsName, "/org/freedesktop/secrets").CallWithContext(ctx,
		"org.freedesktop.Secret.Service.SearchItems", 0,
		map[string]string{"application": keyringApp}).Store(&unlocked, &locked)
	if err != nil {
		return 0, err
	}
	// Only GNOME Keyring is known to list the items of a locked collection. Others,
	// such as KeePassXC with its database locked, can answer "none" when there are
	// some, and believing that would leave saved passwords unread.
	if n := len(unlocked) + len(locked); n > 0 {
		return n, nil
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
	return 0, nil
}
