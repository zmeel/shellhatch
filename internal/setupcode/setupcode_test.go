package setupcode

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func redeem(codes *Codes, code string) (string, error) {
	ticket, _, err := codes.Redeem(code, "me")
	return ticket, err
}

// V-10: a code works once, also when typed a little differently.
func TestCodeWorksOnce(t *testing.T) {
	codes := New()
	code := codes.Issue()
	ticket, err := redeem(codes, " "+strings.ToLower(strings.ReplaceAll(code, "-", " "))+" ")
	if err != nil || !codes.Check(ticket) {
		t.Fatalf("ticket %q, error %v", ticket, err)
	}
	if _, err := redeem(codes, code); !errors.Is(err, ErrInvalid) {
		t.Errorf("reused code: %v", err)
	}
	if codes.Check(ticket+"x") || codes.Check("") {
		t.Error("another ticket was accepted")
	}
	codes.Finish()
	if codes.Check(ticket) {
		t.Error("the ticket still works after setup")
	}
}

// V-10: without a code, and with an empty one, nothing opens.
func TestNoCodeIssued(t *testing.T) {
	codes := New()
	for _, code := range []string{"", "AAAA-BBBB"} {
		if _, err := redeem(codes, code); !errors.Is(err, ErrInvalid) {
			t.Errorf("code %q: %v", code, err)
		}
	}
	if codes.Check("") {
		t.Error("an empty ticket was accepted")
	}
}

// V-10: codes and tickets both end 15 minutes after the code was made.
func TestExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codes := New()
		code := codes.Issue()
		time.Sleep(Lifetime)
		if _, err := redeem(codes, code); !errors.Is(err, ErrInvalid) {
			t.Errorf("expired code: %v", err)
		}
		code = codes.Issue()
		time.Sleep(Lifetime - time.Second)
		ticket, err := redeem(codes, code)
		if err != nil || !codes.Check(ticket) {
			t.Fatalf("just in time: %v", err)
		}
		time.Sleep(time.Second)
		if codes.Check(ticket) {
			t.Error("the ticket outlived the code")
		}
	})
}

// V-10: a new code cancels the old code and its ticket.
func TestNewCodeReplacesOld(t *testing.T) {
	codes := New()
	first := codes.Issue()
	second := codes.Issue()
	if _, err := redeem(codes, first); !errors.Is(err, ErrInvalid) {
		t.Errorf("replaced code: %v", err)
	}
	ticket, err := redeem(codes, second)
	if err != nil {
		t.Fatal(err)
	}
	codes.Issue()
	if codes.Check(ticket) {
		t.Error("the old ticket still works")
	}
}

// V-11: guessing is slowed down, but never blocks another client.
func TestGuessingIsLimited(t *testing.T) {
	codes := New()
	code := codes.Issue()
	var err error
	for range wrongBurst + 1 {
		_, _, err = codes.Redeem("wrong", "attacker")
	}
	if !errors.Is(err, ErrTooMany) {
		t.Errorf("after many guesses: %v", err)
	}
	if _, err := redeem(codes, code); err != nil {
		t.Errorf("the user is blocked by an attacker: %v", err)
	}
}
