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

// savedKeyringItems lists the key of each of TideMail's items in GNOME Keyring,
// locked ones included. Unlike storing or reading a secret, it never asks the
// user to unlock anything. It is a variable so tests can stand in for the
// session's keyring.
var savedKeyringItems = searchGnomeKeyring

var keyringSearchFailed atomic.Bool

// keyringHoldsNothing reports that the keyring is known to have no TideMail item,
// so there is nothing to read and no reason to make the user unlock it. Any doubt
// (no session bus, another keyring, an error) is false: the caller then probes the
// keychain as usual, and the keyring is not asked again, so one that is slow to
// answer costs one wait. Otherwise it is asked on every call, because a secret may
// be stored at any time, by this process or another.
func keyringHoldsNothing() bool {
	keys, ok := savedKeyringKeys()
	return ok && len(keys) == 0
}

// savedKeyringKeys returns the keys the keyring holds for TideMail. ok is false
// when that is not known, under the same rules as keyringHoldsNothing.
func savedKeyringKeys() (keys map[string]bool, ok bool) {
	if runtime.GOOS != "linux" || keyringSearchFailed.Load() || !keyringInstalledFor(runtime.GOOS) {
		return nil, false
	}
	list, err := savedKeyringItems()
	if err != nil {
		keyringSearchFailed.Store(true)
		return nil, false
	}
	keys = make(map[string]bool, len(list))
	for _, k := range list {
		keys[k] = true
	}
	return keys, true
}

func searchGnomeKeyring() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keyringOpTimeout)
	defer cancel()
	conn, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.Auth(nil); err != nil {
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		return nil, err
	}

	// Ask only GNOME Keyring. KeePassXC answers "none" while its database is
	// locked, or opens its unlock window just to search. Starting the service is
	// what the keychain tool would do anyway.
	var started uint32
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.StartServiceByName", 0, secretsName, uint32(0)).Store(&started); err != nil {
		return nil, err
	}
	var secrets, gnome string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, secretsName).Store(&secrets); err != nil {
		return nil, err
	}
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, gnomeKeyring).Store(&gnome); err != nil {
		return nil, err
	}
	if secrets != gnome {
		return nil, errors.New("the keyring is not GNOME Keyring")
	}

	var unlocked, locked []dbus.ObjectPath
	err = conn.Object(secretsName, "/org/freedesktop/secrets").CallWithContext(ctx,
		"org.freedesktop.Secret.Service.SearchItems", 0,
		map[string]string{"application": keyringApp}).Store(&unlocked, &locked)
	if err != nil {
		return nil, err
	}
	// Attributes are readable on a locked item; only its secret is not.
	paths := append(unlocked, locked...)
	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		var attrs dbus.Variant
		err := conn.Object(secretsName, path).CallWithContext(ctx,
			"org.freedesktop.DBus.Properties.Get", 0,
			"org.freedesktop.Secret.Item", "Attributes").Store(&attrs)
		if err != nil {
			return nil, err
		}
		m, ok := attrs.Value().(map[string]string)
		if !ok {
			return nil, errors.New("the keyring item has no readable attributes")
		}
		keys = append(keys, m["key"])
	}
	return keys, nil
}
