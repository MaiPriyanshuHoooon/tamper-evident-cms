// Command cms-auditor runs on the separate Auditor server: it keeps its own copy
// of every block and checks the ledger. It has no features yet (phases/).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "cms-auditor: no features built yet")
	os.Exit(1)
}
