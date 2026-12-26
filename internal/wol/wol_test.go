package wol

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestPacket(t *testing.T) {
	hw, err := ParseMAC("52:54:00:12:34:56")
	if err != nil {
		t.Fatal(err)
	}
	p := Packet(hw)
	if len(p) != 102 || !bytes.Equal(p[:6], bytes.Repeat([]byte{0xFF}, 6)) {
		t.Fatalf("packet head = % x", p[:6])
	}
	for i := 0; i < 16; i++ {
		if !bytes.Equal(p[6+i*6:12+i*6], hw) {
			t.Fatalf("copy %d = % x", i, p[6+i*6:12+i*6])
		}
	}
}

func TestParseMAC(t *testing.T) {
	for in, ok := range map[string]bool{
		"52:54:00:12:34:56":       true,
		"52-54-00-12-34-56":       true,
		" 52:54:00:12:34:56\n":    true,
		"00:00:00:00:00:00":       false,
		"01:00:5e:00:00:01":       false, // multicast
		"52:54:00:12:34":          false,
		"00:00:00:00:fe:80:00:00": false, // 8 bytes
		"hello":                   false,
	} {
		if _, err := ParseMAC(in); (err == nil) != ok {
			t.Errorf("ParseMAC(%q) err = %v", in, err)
		}
	}
	if got := MACOf("52:54:00:AB:cd:01\n"); got != "52:54:00:ab:cd:01" {
		t.Errorf("MACOf = %q", got)
	}
	if got := MACOf(""); got != "" {
		t.Errorf("MACOf(empty) = %q", got)
	}
}

// Send puts exactly the magic packet on the wire, here to a local listener.
func TestSend(t *testing.T) {
	ln, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close() //nolint:errcheck // test listener
	if err := Send("52:54:00:12:34:56", ln.LocalAddr().String()); err != nil {
		t.Fatal(err)
	}
	ln.SetReadDeadline(time.Now().Add(2 * time.Second)) //nolint:errcheck,gosec // test
	buf := make([]byte, 200)
	n, _, err := ln.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	hw, _ := ParseMAC("52:54:00:12:34:56")
	if !bytes.Equal(buf[:n], Packet(hw)) {
		t.Errorf("received % x", buf[:n])
	}
	if err := Send("nope", ln.LocalAddr().String()); err == nil {
		t.Error("sent for a bad MAC")
	}
}
