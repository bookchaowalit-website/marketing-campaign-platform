// Package listen says on which address the servers of this program accept connections.
package listen

import (
	"net"
	"os"
	"strings"
)

// Address joins LISTEN_HOST and the port. Without LISTEN_HOST the server accepts connections from
// every network of the machine: right inside a container, wrong for a program that runs directly on
// a machine and is meant for that machine alone (LISTEN_HOST=127.0.0.1).
func Address(port string) string {
	return net.JoinHostPort(strings.TrimSpace(os.Getenv("LISTEN_HOST")), port)
}
