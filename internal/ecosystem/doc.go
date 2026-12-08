// Package ecosystem connects TideMail to the other Tide applications over the
// Tide Ecosystem Protocol (TEP, module github.com/allisonhere/tidewire).
//
// It has two independent halves, and TideMail works without either:
//
//   - A service (Service, Runtime) that lets other applications read mail
//     headers, find messages, fetch calendar invitation parts and create
//     drafts. It is read-only apart from drafts, never syncs and never sends.
//     It runs headless (tidemail ecosystem serve) or inside the interactive
//     client when [ecosystem] serve is true, and is off otherwise.
//   - A client (Calendar) that the interactive client uses to show
//     invitations, an agenda and free times from a TideCal that is already
//     running. It never starts TideCal and never blocks when it is missing.
//
// Text that arrives from another application, and text parsed out of mail,
// is untrusted: Clean and CleanBlock make it safe to draw, and references are
// always checked with tidewire.ParseRef before use.
package ecosystem

// App is this application's name on the protocol.
const App = "tidemail"
