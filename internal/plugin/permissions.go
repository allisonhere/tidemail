package plugin

import "errors"

// ErrPermissionDenied is returned, before the plugin is started, when a call
// needs a permission the plugin's manifest does not declare.
var ErrPermissionDenied = errors.New("permission denied")

// Permissions lists the capabilities a plugin asks for in its manifest.
//
// This is capability metadata, not a sandbox. A plugin runs as an ordinary
// process with the user's privileges, so nothing here stops it from opening
// sockets or reading files. The flags only decide what TideMail itself will
// choose to send to the plugin. Every flag defaults to false, so a plugin
// gets nothing it did not ask for, and future capabilities stay off until a
// plugin requests them.
type Permissions struct {
	// MessageMetadata allows TideMail to send headers such as sender, subject,
	// and date.
	MessageMetadata bool `toml:"message_metadata" json:"message_metadata,omitempty"`
	// MessageBody allows TideMail to send message bodies.
	MessageBody bool `toml:"message_body" json:"message_body,omitempty"`
	// Network declares that the plugin makes network requests. TideMail cannot
	// enforce this; it exists so the user can see what the plugin claims.
	Network bool `toml:"network" json:"network,omitempty"`
	// Annotations allows the plugin to return annotations for TideMail to
	// store and display.
	Annotations bool `toml:"annotations" json:"annotations,omitempty"`
	// MessageRaw allows TideMail to send the encrypted or signed parts of a
	// received message, on the user's explicit open, to message.decode.
	MessageRaw bool `toml:"message_raw" json:"message_raw,omitempty"`
	// MessageCompose allows TideMail to send an outgoing message's content to
	// message.prepare, which signs and/or encrypts it.
	MessageCompose bool `toml:"message_compose" json:"message_compose,omitempty"`
	// ContactsRead allows TideMail to send the text typed in a recipient field
	// to contacts.search and show the matches as suggestions. Nothing the
	// plugin returns is stored.
	ContactsRead bool `toml:"contacts_read" json:"contacts_read,omitempty"`
	// ContactsWrite allows explicit user saves to a plugin address book.
	ContactsWrite bool `toml:"contacts_write" json:"contacts_write,omitempty"`

	// The read-only query permissions below let TideMail disclose selected
	// structured data to a plugin during a report (see query.go). They never
	// grant database access, bodies, or any way to change mail, and none of
	// them implies another.

	// MessagesQuery allows query.messages: allowlisted header fields of
	// messages in a scope, a bounded page at a time.
	MessagesQuery bool `toml:"messages_query" json:"messages_query,omitempty"`
	// ThreadsQuery allows query.threads: conversation summaries.
	ThreadsQuery bool `toml:"threads_query" json:"threads_query,omitempty"`
	// AnnotationsQuery allows query.annotations: stored plugin annotations.
	// With AnalyticsRead it also allows query.classification.
	AnnotationsQuery bool `toml:"annotations_query" json:"annotations_query,omitempty"`
	// AnalyticsRead allows the analytics.* queries: computed counts and
	// statistics, not message records.
	AnalyticsRead bool `toml:"analytics_read" json:"analytics_read,omitempty"`

	// ThemePreview lets a ui.screen plugin ask the host to show a candidate
	// theme in an isolated preview. TideMail draws the preview and applies a
	// theme only after the user confirms it; nothing is sent to the plugin.
	ThemePreview bool `toml:"theme_preview" json:"theme_preview,omitempty"`
}

// Names lists the granted permissions with short display names, in a fixed
// order.
func (p Permissions) Names() []string {
	var names []string
	for _, perm := range []struct {
		on   bool
		name string
	}{
		{p.MessageMetadata, "metadata"},
		{p.MessageBody, "body"},
		{p.Network, "network"},
		{p.Annotations, "annotations"},
		{p.MessageRaw, "raw message"},
		{p.MessageCompose, "compose"},
		{p.ContactsRead, "contacts"},
		{p.ContactsWrite, "edit contacts"},
		{p.MessagesQuery, "messages query"},
		{p.ThreadsQuery, "threads query"},
		{p.AnnotationsQuery, "annotations query"},
		{p.AnalyticsRead, "analytics"},
		{p.ThemePreview, "theme preview"},
	} {
		if perm.on {
			names = append(names, perm.name)
		}
	}
	return names
}
