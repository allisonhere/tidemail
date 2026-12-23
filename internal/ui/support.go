package ui

const githubSponsorsURL = "https://github.com/sponsors/allisonhere"

// sponsorOnceURL opens GitHub Sponsors on its one-time amounts. Support on the
// About page leads there.
const sponsorOnceURL = githubSponsorsURL + "?frequency=one-time&sponsor=allisonhere"

// showSupportPage lists the Support page in Settings. While it is off the page
// is only hidden: About and the Support command open sponsorOnceURL instead.
var showSupportPage = false

// SupportLink is the single source of truth for support providers shown in the
// app.
type SupportLink struct {
	Name        string
	Description string
	URL         string
	Icon        string
	// Button is the open button's label.
	Button string
	// Pitch is a line or two shown above the link, for one that needs a
	// word of introduction.
	Pitch string
	// NoCopy leaves out the "Copy link" button: there is nothing to paste.
	NoCopy bool
}

var supportLinks = []SupportLink{
	{
		Name:        "GitHub Sponsors",
		Description: "One-time or monthly support",
		URL:         githubSponsorsURL,
		Icon:        "☕",
		Button:      cafeBuyLabel,
	},
	{
		Name:        "Star on GitHub",
		Description: "Free, and it helps other people find Tidemail",
		URL:         tideRepoURL,
		Icon:        "★",
		Button:      "Star on GitHub",
		Pitch:       "Not able to sponsor? A free GitHub star helps too.",
		NoCopy:      true,
	},
}
