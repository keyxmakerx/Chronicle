package smtp

import (
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// The address is judged when mail is sent, not only when the settings are
// saved, because the name can point somewhere new by then.
func TestDial_RefusesAnInternalAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	reached := make(chan struct{}, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			reached <- struct{}{}
			_ = c.Close()
		}
	}()
	for _, enc := range []string{"none", "starttls", "ssl"} {
		_, err := dial(&smtpRow{Host: "localhost", Port: ln.Addr().(*net.TCPAddr).Port, Encryption: enc})
		if !errors.Is(err, errInternalAddr) || !strings.Contains(explainSendError(err), "public mail server") {
			t.Errorf("%s: err = %v", enc, err)
		}
	}
	select {
	case <-reached:
		t.Error("the internal server was reached")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestInternalAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "::ffff:10.0.0.4": true, "10.0.0.4": true, "192.168.1.2": true, "fd00::1": true,
		"169.254.169.254": true, "0.0.0.0": true, "203.0.113.9": false, "2606:4700::1111": false,
	} {
		if got := internalAddr(net.ParseIP(addr)); got != want {
			t.Errorf("%s = %v, want %v", addr, got, want)
		}
	}
}
