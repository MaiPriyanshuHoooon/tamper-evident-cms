package courtpkg

// The package of a case whose files were ordered to be erased (FR-RET-02, ADR-037): it holds the record and the
// fingerprints, no file of the case, and says so.

import (
	"fmt"
	"io"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// erasureOf is the erasure order among the blocks of a case, or nil.
func erasureOf(blocks []ledger.Block) (*workflow.ErasureOrder, error) {
	for _, b := range blocks {
		o, err := workflow.ReadErasure(b)
		if o != nil || err != nil {
			return o, err
		}
	}
	return nil, nil
}

func erasureGround(ground, orderNo string) string {
	if ground == "court_order" {
		return "court order " + Clean(orderNo)
	}
	return "the retention period is over"
}

// erasureStatement writes into the certificate that the files are ordered to be erased. It writes nothing for other cases.
func erasureStatement(out io.Writer, blocks []ledger.Block) error {
	o, err := erasureOf(blocks)
	if err != nil || o == nil {
		return err
	}
	fmt.Fprintf(out, "\nThe files of this case are ordered to be erased\n"+
		"Two officers ordered that the files of this case be erased. Ground: %s.\n"+
		"Reason: %s\nMethod ordered for the media: %s, by %s.\n"+
		"This package holds no file of the case. The record of the case and the fingerprints of the files stay.\n"+
		"A fingerprint above can be compared with a file held elsewhere.\n",
		erasureGround(o.Ground, o.OrderNo), Clean(o.Reason), Clean(o.Method), Clean(o.MediaBy))
	return nil
}
