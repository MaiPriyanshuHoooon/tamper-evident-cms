// Command dialer connects a UDP socket to the address given as its argument.
// A UDP connect sends no packet, so the test makes no real outside traffic,
// but the kernel still sees a connect() to that address.
package main

import (
	"net"
	"os"
)

func main() {
	c, err := net.Dial("udp", os.Args[1])
	if err != nil {
		os.Exit(1)
	}
	c.Close()
}
