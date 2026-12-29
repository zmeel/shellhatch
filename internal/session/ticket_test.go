package session

import (
	"testing"
	"testing/synctest"
	"time"
)

func expectTicket(t *testing.T, what string, got, want bool) {
	t.Helper()
	if got != want {
		t.Errorf("%s: accepted = %v, want %v", what, got, want)
	}
}

// V-24: a ticket works once per terminal, only in its own session.
func TestTicket(t *testing.T) {
	mine, other := newSession("me", testLimits), newSession("me", testLimits)
	expectTicket(t, "before the passkey check", mine.UseTicket("", "one"), false)
	ticket := mine.IssueTicket()
	expectTicket(t, "in another session", other.UseTicket(ticket, "one"), false)
	expectTicket(t, "first terminal", mine.UseTicket(ticket, "one"), true)
	expectTicket(t, "same terminal again", mine.UseTicket(ticket, "one"), false)
	expectTicket(t, "second terminal", mine.UseTicket(ticket, "two"), true)
	replacement := mine.IssueTicket()
	expectTicket(t, "replaced ticket", mine.UseTicket(ticket, "three"), false)
	expectTicket(t, "new ticket", mine.UseTicket(replacement, "three"), true)
}

// V-24: an old passkey check is worth nothing.
func TestTicketExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := newSession("me", testLimits)
		ticket := session.IssueTicket()
		time.Sleep(ticketLifetime)
		expectTicket(t, "expired ticket", session.UseTicket(ticket, "one"), false)
	})
}
