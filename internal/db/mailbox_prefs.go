package db

// MailboxPref is a folder's local view preference.
type MailboxPref struct {
	Hidden bool
	// Unified includes the folder in the Unified Inbox (and everything that uses the inbox set).
	Unified bool
	// BackgroundSync keeps the folder current like an inbox without including
	// it in the Unified Inbox.
	BackgroundSync bool
	// Order is the folder's position among its siblings; 0 means never
	// reordered, which sorts after every explicitly ordered sibling.
	Order int
}

// ListMailboxPrefs returns every stored preference, by account then folder name.
func (db *DB) ListMailboxPrefs() (map[int64]map[string]MailboxPref, error) {
	rows, err := db.Query(`SELECT account_id, name, hidden, sort_order, unified, background_sync FROM mailbox_prefs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[string]MailboxPref{}
	for rows.Next() {
		var (
			accountID int64
			name      string
			hidden    int
			order     int
			unified   int
			sync      int
		)
		if err := rows.Scan(&accountID, &name, &hidden, &order, &unified, &sync); err != nil {
			return nil, err
		}
		if out[accountID] == nil {
			out[accountID] = map[string]MailboxPref{}
		}
		out[accountID][name] = MailboxPref{Hidden: hidden != 0, Order: order, Unified: unified != 0, BackgroundSync: sync != 0}
	}
	return out, rows.Err()
}

// SetMailboxHidden shows or hides a folder in the sidebar.
func (db *DB) SetMailboxHidden(accountID int64, name string, hidden bool) error {
	h := 0
	if hidden {
		h = 1
	}
	_, err := db.Exec(`
		INSERT INTO mailbox_prefs (account_id, name, hidden) VALUES (?, ?, ?)
		ON CONFLICT(account_id, name) DO UPDATE SET hidden = excluded.hidden`, accountID, name, h)
	return err
}

// SetMailboxUnified includes a folder in the Unified Inbox, or takes it out.
func (db *DB) SetMailboxUnified(accountID int64, name string, unified bool) error {
	u := 0
	if unified {
		u = 1
	}
	_, err := db.Exec(`
		INSERT INTO mailbox_prefs (account_id, name, unified) VALUES (?, ?, ?)
		ON CONFLICT(account_id, name) DO UPDATE SET unified = excluded.unified`, accountID, name, u)
	return err
}

// SetMailboxBackgroundSync turns a folder's own background sync on or off.
func (db *DB) SetMailboxBackgroundSync(accountID int64, name string, on bool) error {
	_, err := db.Exec(`
		INSERT INTO mailbox_prefs (account_id, name, background_sync) VALUES (?, ?, ?)
		ON CONFLICT(account_id, name) DO UPDATE SET background_sync = excluded.background_sync`, accountID, name, on)
	return err
}

// SetMailboxOrders stores the sibling order of several folders at once.
func (db *DB) SetMailboxOrders(accountID int64, orders map[string]int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for name, order := range orders {
		if _, err := tx.Exec(`
			INSERT INTO mailbox_prefs (account_id, name, sort_order) VALUES (?, ?, ?)
			ON CONFLICT(account_id, name) DO UPDATE SET sort_order = excluded.sort_order`,
			accountID, name, order); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteMailboxPrefs forgets the preferences of a folder that no longer exists.
func (db *DB) DeleteMailboxPrefs(accountID int64, name string) error {
	_, err := db.Exec(`DELETE FROM mailbox_prefs WHERE account_id = ? AND name = ?`, accountID, name)
	return err
}
