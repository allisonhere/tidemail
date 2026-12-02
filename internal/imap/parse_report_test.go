package imap

import "testing"

// A bounce carries the machine-readable delivery status and a copy of the
// original's headers next to the explanation. Neither is a file the user was
// sent, so they must not show up as "attachment.bin" files.
func TestParseBodyBounceReportPartsAreNotAttachments(t *testing.T) {
	raw := []byte("From: Mail Delivery Subsystem <mailer-daemon@googlemail.com>\r\n" +
		"Subject: Delivery Status Notification (Failure)\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/report; report-type=delivery-status; boundary=BB\r\n\r\n" +
		"--BB\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n** Message blocked **\r\n" +
		"--BB\r\nContent-Type: message/delivery-status\r\n\r\n" +
		"Reporting-MTA: dns; googlemail.com\r\n\r\nFinal-Recipient: rfc822; a@b.c\r\nAction: failed\r\nStatus: 5.7.1\r\n" +
		"--BB\r\nContent-Type: message/global-headers\r\n\r\nSubject: hi\r\n" +
		"--BB\r\nContent-Type: text/rfc822-headers\r\n\r\nTo: a@b.c\r\n" +
		"--BB--\r\n")
	text, _, atts := parseBody(raw)
	if text != "** Message blocked **" {
		t.Fatalf("text = %q", text)
	}
	if len(atts) != 0 {
		t.Fatalf("report parts became attachments: %+v", atts)
	}
}

// A report part the sender explicitly names as a file is still a file, and a
// returned or attached message is a real attachment named as a message.
func TestParseBodyKeepsNamedReportsAndAttachedMessages(t *testing.T) {
	raw := []byte("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=BB\r\n\r\n" +
		"--BB\r\nContent-Type: text/plain\r\n\r\nsee attached\r\n" +
		"--BB\r\nContent-Type: message/delivery-status\r\n" +
		"Content-Disposition: attachment; filename=\"report.txt\"\r\n\r\nAction: failed\r\n" +
		"--BB\r\nContent-Type: message/rfc822\r\n\r\nSubject: original\r\n\r\nbody\r\n" +
		"--BB--\r\n")
	_, _, atts := parseBody(raw)
	if len(atts) != 2 || atts[0].Filename != "report.txt" || atts[1].Filename != "attachment.eml" {
		t.Fatalf("attachments = %+v", atts)
	}
}
