package main

import "time"

// showcase is the fictional mailbox behind the marketing screenshots
// (-showcase): realistic subjects, senders and bodies, plus triage marks so
// the rows carry reply, urgent, important and category tags. Every name,
// address and link is made up and uses a reserved example domain.

func showcasePersonal() []seedMessage {
	return []seedMessage{
		{
			from: "Maya Chen <maya@example.org>", to: "alex@example.com", subject: "Saturday hike?", ago: 25 * time.Minute,
			needsReply: true, category: "personal",
			text: "Hey Alex,\n\nThe forecast looks perfect for Saturday. Want to try the ridge trail? I can drive, leaving around 8.\n\nBring the good camera!\n\nMaya\n\n> On Tuesday, Alex wrote:\n> I'm free this weekend if anyone wants to get outside.\n> Somewhere with a view, ideally.",
		},
		{
			from: "Northwind Bank <alerts@northwind-bank.example>", to: "alex@example.com", subject: "Action needed: verify your account", ago: 80 * time.Minute,
			urgent: true, category: "suspicious",
			text: "We noticed unusual activity on your account. Verify your account: https://secure-verify.example/login",
			html: `<html><body><p>We noticed unusual activity on your account.</p>
<p><a href="https://secure-verify.example/login">https://northwind-bank.example/verify</a></p></body></html>`,
		},
		{
			from: "The Weekly Tide <news@tidenews.example>", to: "alex@example.com", subject: "This week in terminal software", ago: 3 * time.Hour,
			starred: true, category: "newsletter",
			text: "This week in terminal software\n\nFive tools worth your time, and one worth skipping.\n\nRead the full issue: https://tidenews.example/issue/42",
		},
		{
			from: "Parcel Express <noreply@parcel.example>", to: "alex@example.com", subject: "Your package is out for delivery", ago: 5 * time.Hour,
			category: "shipping",
			text:     "Good news! Your package is out for delivery today. Track it: https://parcel.example/track?n=8841",
		},
		{
			from: "Harbor Coffee <receipts@harborcoffee.example>", to: "alex@example.com", subject: "Your receipt from Harbor Coffee", ago: 8 * time.Hour, read: true,
			category: "receipt",
			text:     "Thanks for stopping by. Flat white, almond croissant: $9.40.",
		},
		{
			from: "Sam Okafor <sam@example.net>", to: "alex@example.com", subject: "Re: Dinner on the 14th", ago: 30 * time.Hour, read: true,
			text: "Works for me! 7pm at the usual place. I'll book the corner table.\n\n> Are you free on the 14th?\n> Thinking Italian.",
		},
		{
			from: "Calendar <calendar@example.com>", to: "alex@example.com", subject: "Invitation: Dentist appointment, Thu 9:30", ago: 52 * time.Hour, read: true,
			category: "calendar",
			text:     "Dr. Ruiz has invited you to Dentist appointment on Thursday at 9:30.",
		},
		{
			from: "Lena Park <lena@example.com>", to: "alex@example.com", subject: "Photos from last weekend", ago: 76 * time.Hour, read: true, attachment: true,
			category: "personal",
			text:     "Here are the photos from the lake. The sunset ones came out great!",
		},
	}
}

func showcaseWork() []seedMessage {
	return []seedMessage{
		{
			from: "Priya Nair <priya@acme.example>", to: "alex@acme.example", subject: "Q3 planning: your section", ago: 40 * time.Minute,
			starred: true, needsReply: true, important: true,
			text: "Hi Alex,\n\nCould you fill in the infrastructure section of the Q3 plan by Thursday? Draft is here: https://docs.acme.example/q3-plan\n\nThanks!\nPriya",
		},
		{
			from: "Build Bot <ci@acme.example>", to: "alex@acme.example", subject: "[acme/api] Pipeline failed on main", ago: 95 * time.Minute,
			urgent: true, category: "github",
			text: "Pipeline #4822 failed on main: 2 tests failed in 6m 12s.\n\nhttps://ci.acme.example/pipelines/4822",
		},
		{
			from: "Acme Security <security@acme.example>", to: "alex@acme.example", subject: "New sign-in from a Linux device", ago: 4 * time.Hour,
			category: "security",
			text:     "We noticed a new sign-in to your Acme account from a Linux device in Austin, TX. If this was you, no action is needed.",
		},
		{
			from: "Jordan Lee <jordan@acme.example>", to: "alex@acme.example", subject: "Design review notes", ago: 7 * time.Hour,
			important: true,
			text:      "Notes from this morning:\n\n1. Ship the new onboarding behind a flag\n2. Revisit the empty states\n3. Accessibility pass before launch\n\nI'll send the full deck tomorrow.",
		},
		{
			from: "Acme Support <help@acme.example>", to: "alex@acme.example", subject: "Ticket #4821 was updated", ago: 28 * time.Hour, read: true,
			category: "support",
			text:     "A teammate replied to your ticket. Open it to read the response.",
		},
		{
			from: "Finance <finance@acme.example>", to: "alex@acme.example", subject: "Expense report approved", ago: 55 * time.Hour, read: true,
			category: "billing",
			text:     "Your expense report for September has been approved and will be paid in the next cycle.",
		},
	}
}
