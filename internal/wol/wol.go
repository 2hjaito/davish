// Package wol wakes a server with Wake-on-LAN: a "magic packet" (six 0xFF
// bytes, then the server's MAC address sixteen times) broadcast over UDP
// from the machine running Davish. Nothing runs on the server, which is
// off; the packet only reaches it on the same network segment.
package wol

import (
	"fmt"
	"net"
	"strings"

	"davish/internal/apperr"
)

// Port is the discard port Wake-on-LAN packets go to by custom.
const Port = 9

// ParseMAC reads a MAC address such as 52:54:00:12:34:56 (or with dashes)
// and refuses one that cannot wake anything.
func ParseMAC(s string) (net.HardwareAddr, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(hw) != 6 {
		return nil, apperr.New(apperr.InvalidInput, "not a MAC address")
	}
	zero := true
	for _, b := range hw {
		if b != 0 {
			zero = false
		}
	}
	if zero || hw[0]&1 == 1 {
		// All zeros, or a multicast address: no network card has it.
		return nil, apperr.New(apperr.InvalidInput, "not the MAC address of a network card")
	}
	return hw, nil
}

// Packet is the magic packet for mac.
func Packet(mac net.HardwareAddr) []byte {
	p := make([]byte, 0, 6+16*6)
	for range 6 {
		p = append(p, 0xFF)
	}
	for range 16 {
		p = append(p, mac...)
	}
	return p
}

// Send broadcasts the magic packet for mac to addr (host:port); an empty
// addr is the limited broadcast 255.255.255.255:9.
func Send(mac, addr string) error {
	hw, err := ParseMAC(mac)
	if err != nil {
		return err
	}
	if addr == "" {
		addr = fmt.Sprintf("255.255.255.255:%d", Port)
	}
	conn, err := net.Dial("udp4", addr)
	if err != nil {
		return apperr.Wrap(apperr.ConnUnreachable, "cannot send the Wake-on-LAN packet", err)
	}
	defer conn.Close() //nolint:errcheck // a datagram, nothing to flush
	if _, err := conn.Write(Packet(hw)); err != nil {
		return apperr.Wrap(apperr.ConnUnreachable, "cannot send the Wake-on-LAN packet", err)
	}
	return nil
}

// MACCommand prints the MAC address of the card the server's default
// route leaves through, read only. It is a constant: nothing from the user.
const MACCommand = `i=$(ip route show default 2>/dev/null | awk '{print $5; exit}'); [ -n "$i" ] && cat "/sys/class/net/$i/address"`

// MACOf reads MACCommand's output: the address when it is one that can be
// woken, "" otherwise.
func MACOf(out string) string {
	hw, err := ParseMAC(out)
	if err != nil {
		return ""
	}
	return hw.String()
}
