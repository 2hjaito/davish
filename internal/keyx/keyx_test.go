package keyx

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func pair(t *testing.T) (*Offer, *Receiver, Claim) {
	t.Helper()
	o, err := NewOffer("MacBook", nil)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := ParseTicket(o.Ticket().Encode())
	if err != nil {
		t.Fatal(err)
	}
	r, c, err := NewReceiver(tk, "iPhone", nil)
	if err != nil {
		t.Fatal(err)
	}
	return o, r, c
}

func TestTransferEndToEnd(t *testing.T) {
	o, r, c := pair(t)
	if err := o.Accept(c); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Seal([]byte("key"), nil); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("sealed before the digits were typed: %v", err)
	}
	if err := o.Confirm(r.Digits()); err != nil {
		t.Fatal(err)
	}
	key := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----\n")
	sealed, err := o.Seal(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("PRIVATE KEY")) {
		t.Fatal("the sealed key is readable")
	}
	got, err := r.Open(sealed)
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("open = %q, %v", got, err)
	}
	o.Spend()
	if _, err := o.Seal(key, nil); err == nil {
		t.Fatal("a spent offer sealed again")
	}
}

func TestTicketCarriesNoKeyAndRoundTrips(t *testing.T) {
	o, _, _ := pair(t)
	s := o.Ticket().Encode()
	if !strings.HasPrefix(s, qrPrefix) {
		t.Fatal(s)
	}
	tk, err := ParseTicket(s)
	if err != nil || tk.Name != "MacBook" || !bytes.Equal(tk.Secret, o.Ticket().Secret) {
		t.Fatalf("%+v %v", tk, err)
	}
	for _, bad := range []string{"", "davish-key1:", "davish-key1:abc.def", "davish:" + s[len(qrPrefix):], s + "x"} {
		if _, err := ParseTicket(bad); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

// A device that never read the code cannot claim it, even with a key of its own.
func TestClaimWithoutTheSecretIsRefused(t *testing.T) {
	o, _, _ := pair(t)
	forged := o.Ticket()
	forged.Secret = bytes.Repeat([]byte{1}, idLen)
	_, c, err := NewReceiver(forged, "Attacker", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Accept(c); !errors.Is(err, ErrBadClaim) {
		t.Fatalf("accepted a forged claim: %v", err)
	}
	// A claim whose name was changed on the way does not check either.
	_, _, good := pair(t)
	good.Name = "Other"
	if err := o.Accept(good); !errors.Is(err, ErrBadClaim) {
		t.Fatalf("accepted a changed claim: %v", err)
	}
}

// The code was read by two devices: the second claim ends the transfer.
func TestSecondClaimIsRefused(t *testing.T) {
	o, _, c := pair(t)
	if err := o.Accept(c); err != nil {
		t.Fatal(err)
	}
	tk := o.Ticket()
	_, c2, err := NewReceiver(tk, "Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Accept(c2); !errors.Is(err, ErrSecondClaim) {
		t.Fatalf("second claim: %v", err)
	}
}

// A man in the middle that swapped the phone's key shows other digits.
func TestDigitsDifferForAnotherPhone(t *testing.T) {
	o, r, _ := pair(t)
	_, c2, err := NewReceiver(o.Ticket(), "Other", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Accept(c2); err != nil {
		t.Fatal(err)
	}
	if err := o.Confirm(r.Digits()); !errors.Is(err, ErrWrongDigits) {
		t.Fatalf("the phone in hand's digits confirmed another phone: %v", err)
	}
}

func TestThreeWrongCodesSpendTheOffer(t *testing.T) {
	o, r, c := pair(t)
	if err := o.Accept(c); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < Attempts; i++ {
		if err := o.Confirm("000000x"); !errors.Is(err, ErrWrongDigits) {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if err := o.Confirm("999999x"); !errors.Is(err, ErrTooManyTries) {
		t.Fatalf("last try: %v", err)
	}
	if err := o.Confirm(r.Digits()); !errors.Is(err, ErrTooManyTries) {
		t.Fatalf("the right code after three wrong ones: %v", err)
	}
	if _, err := o.Seal([]byte("k"), nil); err == nil {
		t.Fatal("sealed after three wrong codes")
	}
}

func TestDigitsAcceptSpacesAndAreSix(t *testing.T) {
	o, r, c := pair(t)
	if err := o.Accept(c); err != nil {
		t.Fatal(err)
	}
	d := r.Digits()
	if len(d) != 6 {
		t.Fatal(d)
	}
	if err := o.Confirm(d[:3] + " " + d[3:]); err != nil {
		t.Fatal(err)
	}
}

func TestTamperedSealDoesNotOpen(t *testing.T) {
	o, r, c := pair(t)
	_ = o.Accept(c)
	_ = o.Confirm(r.Digits())
	sealed, err := o.Seal([]byte("key"), nil)
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := r.Open(sealed); !errors.Is(err, ErrBadSeal) {
		t.Fatalf("opened a tampered seal: %v", err)
	}
	if _, err := r.Open([]byte("DKX1")); !errors.Is(err, ErrBadSeal) {
		t.Fatal("opened a short seal")
	}
}

func TestNamesAreChecked(t *testing.T) {
	for _, n := range []string{"", strings.Repeat("a", MaxName+1), "a\nb", string([]byte{0xff})} {
		if _, err := NewOffer(n, nil); err == nil {
			t.Errorf("offer named %q", n)
		}
	}
}

func TestOversizeKeyIsRefused(t *testing.T) {
	o, r, c := pair(t)
	_ = o.Accept(c)
	_ = o.Confirm(r.Digits())
	if _, err := o.Seal(make([]byte, MaxKey+1), nil); err == nil {
		t.Fatal("sealed an oversize key")
	}
}

// ADR 0058: the computer shows an Up code and receives; the phone scans it,
// types the computer's digits, and sends.
func TestUpDirection(t *testing.T) {
	host, err := NewAwait("MacBook", nil)
	if err != nil {
		t.Fatal(err)
	}
	code := host.Ticket().Encode()
	if !strings.HasPrefix(code, upPrefix) {
		t.Fatalf("code %q", code)
	}
	tk, err := ParseTicket(code)
	if err != nil || !tk.Up {
		t.Fatalf("parse %+v %v", tk, err)
	}
	phone, claim, err := NewReceiver(tk, "Pixel", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Accept(claim); err != nil {
		t.Fatal(err)
	}
	shown := host.Digits()
	if len(shown) != 6 || shown != phone.Digits() {
		t.Fatalf("digits %q %q", shown, phone.Digits())
	}
	// The down direction's operations refuse an Up transfer.
	if host.Confirm(shown) == nil {
		t.Error("the receiving side confirmed")
	}
	if _, err := phone.Open([]byte("DKX1")); err == nil {
		t.Error("the sending side opened")
	}
	if _, err := phone.Seal([]byte("key"), nil); err == nil {
		t.Error("sealed before the digits were typed")
	}
	if err := phone.Confirm("000000"); err == nil && shown != "000000" {
		t.Error("wrong digits accepted")
	}
	if err := phone.Confirm(shown[:3] + " " + shown[3:]); err != nil {
		t.Fatalf("right digits: %v", err)
	}
	sealed, err := phone.Seal([]byte("-----BEGIN OPENSSH PRIVATE KEY-----"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := host.Open(sealed)
	if err != nil || string(got) != "-----BEGIN OPENSSH PRIVATE KEY-----" {
		t.Fatalf("open %q %v", got, err)
	}
	// The same shared secret in the other direction derives other keys.
	if _, err := open(false, host.shared, host.ticket.Pub, host.peer, sealed); err == nil {
		t.Error("an Up seal opens as a down one")
	}
	if digits(false, host.shared, host.ticket.Pub, host.peer) == shown {
		t.Error("the two directions share their digits")
	}
}

func TestUpWrongDigitsSpend(t *testing.T) {
	host, _ := NewAwait("MacBook", nil)
	tk, _ := ParseTicket(host.Ticket().Encode())
	phone, claim, _ := NewReceiver(tk, "Pixel", nil)
	_ = host.Accept(claim)
	wrong := "999999"
	if host.Digits() == wrong {
		wrong = "888888"
	}
	for i := 1; i < Attempts; i++ {
		if err := phone.Confirm(wrong); !errors.Is(err, ErrWrongDigits) {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if err := phone.Confirm(wrong); !errors.Is(err, ErrTooManyTries) {
		t.Fatalf("last try: %v", err)
	}
	if err := phone.Confirm(host.Digits()); err == nil {
		t.Error("right digits accepted after the transfer was spent")
	}
	if _, err := phone.Seal([]byte("k"), nil); err == nil {
		t.Error("sealed after the transfer was spent")
	}
}

// An older Davish reads only davish-key1: codes, so it never takes an Up
// code for a code to receive from.
func TestUpCodeIsNotADownCode(t *testing.T) {
	host, _ := NewAwait("MacBook", nil)
	code := host.Ticket().Encode()
	if _, ok := strings.CutPrefix(code, qrPrefix); ok {
		t.Error("an Up code starts like a down one")
	}
}
