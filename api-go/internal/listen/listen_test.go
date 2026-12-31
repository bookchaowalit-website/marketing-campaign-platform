package listen

import (
	"net"
	"testing"
)

func TestAddress(t *testing.T) {
	for host, want := range map[string]string{
		"":            ":8080",
		"127.0.0.1":   "127.0.0.1:8080",
		" 127.0.0.1 ": "127.0.0.1:8080",
		"::1":         "[::1]:8080",
	} {
		t.Setenv("LISTEN_HOST", host)
		if got := Address("8080"); got != want {
			t.Errorf("LISTEN_HOST=%q: got %q, want %q", host, got, want)
		}
	}
}

func TestLoopbackIsNotOpenToOtherNetworks(t *testing.T) {
	t.Setenv("LISTEN_HOST", "127.0.0.1")
	listener, err := net.Listen("tcp", Address("0"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if ip := listener.Addr().(*net.TCPAddr).IP; !ip.IsLoopback() {
		t.Errorf("listens on %s", ip)
	}
}
