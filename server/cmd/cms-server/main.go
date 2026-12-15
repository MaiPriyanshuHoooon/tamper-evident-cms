// Command cms-server is the main server: API, web UI, workflow and ledger writer.
// It has no features yet; they are added module by module (phases/).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "cms-server: no features built yet")
	os.Exit(1)
}
