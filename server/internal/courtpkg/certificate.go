package courtpkg

// certificate.txt (FR-CRT-02, FR-CRT-03, FR-CRT-04): the certificate, pre-filled from the signed records and left
// for people to complete and sign. Like every text here it is written by the export and written again by the
// verifier, and compared.
//
// The words of the form are those of the Schedule of the Bharatiya Sakshya Adhiniyam, 2023, and of section 65B of
// the Indian Evidence Act (certificate_words.go, ADR-047). Each blank of the form is a line "words before it:
// value". What this system adds stands under its own line and is said to be no part of the form. No law officer has
// looked at it, so the certificate says that it is a draft.
//
// Names are taken from h only for an officer at a block that he or she signed: the verifier has the user blocks of
// signers only, and must write the same text.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// CertificateFile is the certificate's name in a package.
const CertificateFile = "certificate.txt"

// personStates marks what no record states.
const personStates = "To be filled in by the person signing"

type fingerprint struct {
	SHA256 string `json:"sha256"`
}

type certDocument struct {
	Kind, Name, Mark string
	SHA256           string `json:"sha256"`
}

type certItem struct {
	Mark, Type, Make, Model, Colour, IMEI, UIN, UID, MAC string
	SerialNo                                             string `json:"serial_no"`
	CloudID                                              string `json:"cloud_id"`

	// From the later blocks. analyst is the signer of the item's newest report. seal says what was found on a
	// broken seal and decided (FR-WF-05).
	hash, hashFrom, analyst, seal string
}

type certCase struct {
	ref           string
	pendingBefore bool
	acceptedBy    string // who accepted the case, in the words of the block; empty when not accepted
	items         []*certItem
	documents     []certDocument
	labManager    string // who released the reports
	labManagerFor string // whom that officer acted for, when not the Lab Manager (FR-AUTH-06)
	released      []releasedReport
	// versions are the reports of every release. reopenings are the lines that say when the case was reopened
	// (FR-WF-16), and notReleased that the last one has no amended release yet.
	versions             []workflow.Version
	reopenings           []string
	corrected            []string // the legal details corrected after registration (D-76)
	notReleased          bool
	analystName, lmNames map[string]string
}

type releasedReport struct {
	Mark   string
	Report *fingerprint
}

// Certificate is certificate.txt of the case whose blocks are given, in case order.
func Certificate(caseRef string, blocks []ledger.Block, h users.History) ([]byte, error) {
	c, err := readCertCase(caseRef, blocks, h)
	if err != nil {
		return nil, fmt.Errorf("courtpkg: certificate: %w", err)
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "Certificate for electronic records of case %s\n%s\n", Clean(caseRef),
		"Draft, to be looked at by a law officer")
	fmt.Fprintf(&out, "This is a draft to be completed and signed. It is not a certificate until it is signed.\n"+
		"What the records of this system do not state is marked \"%s\".\n", personStates)
	c.reopened(&out)
	if len(c.corrected) > 0 {
		fmt.Fprintf(&out, "\nLegal details of the case corrected after its acceptance\n  %s\n", strings.Join(c.corrected, "\n  "))
	}
	if err := endedHolds(&out, blocks); err != nil {
		return nil, fmt.Errorf("courtpkg: certificate: %w", err)
	}
	if c.pendingBefore {
		c.section65B(&out)
	} else {
		c.section63(&out)
	}
	if err := erasureStatement(&out, blocks); err != nil {
		return nil, fmt.Errorf("courtpkg: certificate: %w", err)
	}
	return out.Bytes(), nil
}

func readCertCase(caseRef string, blocks []ledger.Block, h users.History) (*certCase, error) {
	c := &certCase{ref: Clean(caseRef), analystName: map[string]string{}, lmNames: map[string]string{}}
	log := &cases.Log{}
	var registration int64
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", raw.N, err)
		}
		log.Add(b)
		if a := b.Content.Action; a == "case.registered" || a == "case.resubmitted" {
			registration = b.N
		}
	}
	record, ok, err := log.Current(registration)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("the case has no registration block")
	}
	var reg struct {
		Case struct {
			Pending *bool `json:"pending_before_2024_07_01"`
		}
		Documents []certDocument
		Items     []*certItem
	}
	if err := json.Unmarshal(record.Data, &reg); err != nil {
		return nil, fmt.Errorf("the registration: %w", err)
	}
	if reg.Case.Pending == nil {
		return nil, fmt.Errorf("the registration does not say whether the matter was pending before 1 July 2024")
	}
	c.pendingBefore, c.documents, c.items = *reg.Case.Pending, reg.Documents, reg.Items

	byMark := map[string]*certItem{}
	for _, it := range c.items {
		byMark[it.Mark] = it
		// An uploaded file's fingerprint is recorded at registration; a receipt below confirms it.
		for _, d := range c.documents {
			if it.Type == "digital_files" && d.Kind == "other" && d.Mark == it.Mark {
				it.hash, it.hashFrom = d.SHA256, "the file as registered"
			}
		}
	}
	if c.versions, err = workflow.Versions(blocks); err != nil {
		return nil, err
	}
	// The expert of an item is the signer of the report that was released, not of a later one not yet released.
	signers := map[string]string{}
	prior := &cases.Log{}
	for _, b := range log.Blocks {
		if b.Content.Action == "record.corrected" {
			lines, err := legalCorrections(b.Content.Data, prior)
			if err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, line := range lines {
				c.corrected = append(c.corrected, fmt.Sprintf("%s (block %d of the case)", line, b.CaseSeq))
			}
		}
		prior.Add(b)
		var d struct {
			Items    []json.RawMessage
			Imaged   *fingerprint
			Receipts []struct {
				Mark        string
				Fingerprint *struct{ Computed fingerprint }
				Seal        struct {
					Intact *bool
					Note   string
				}
			}
			Reasons []struct{ Mark string }
		}
		by := b.Content.Actor
		name := ""
		if u, ok := h.At(b.Envelope.N, by); ok {
			name = Clean(u.Name)
		}
		switch b.Content.Action {
		case "case.accepted":
			c.acceptedBy = officer(b.Content, name)
		case "item.seal_accepted":
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, r := range d.Reasons {
				if it := byMark[r.Mark]; it != nil {
					it.seal += fmt.Sprintf(" %s decided that work on the item went on (block %d of the case).",
						officer(b.Content, name), b.CaseSeq)
				}
			}
		case "item.imaged", "items.received", "report.signed":
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, r := range d.Receipts {
				if it := byMark[r.Mark]; it != nil && r.Seal.Intact != nil && !*r.Seal.Intact {
					// A later analyst can find it broken again: what was found and decided before stays.
					it.seal = strings.TrimSpace(it.seal + fmt.Sprintf(" Seal found broken at receipt, with the registered number "+
						"(block %d of the case). Note of the analyst: %s.", b.CaseSeq, strings.TrimSuffix(Clean(r.Seal.Note), ".")))
				}
				if it := byMark[r.Mark]; it != nil && r.Fingerprint != nil {
					it.hash = r.Fingerprint.Computed.SHA256
					it.hashFrom = fmt.Sprintf("the file as received, block %d of the case", b.CaseSeq)
				}
			}
			for _, raw := range d.Items {
				var mark string
				if json.Unmarshal(raw, &mark) != nil || byMark[mark] == nil {
					continue
				}
				it := byMark[mark]
				if d.Imaged != nil {
					it.hash = d.Imaged.SHA256
					it.hashFrom = fmt.Sprintf("the image of the item, block %d of the case; worked out on the analyst's computer, this system never received the image", b.CaseSeq)
				}
				if b.Content.Action == "report.signed" {
					signers[mark], c.analystName[by] = by, name
				}
			}
		case "report.released":
			var list struct{ Items []releasedReport }
			if err := json.Unmarshal(b.Content.Data, &list); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			c.released, c.labManager, c.lmNames[by] = list.Items, by, name
			c.notReleased = false
			c.labManagerFor = b.Content.For
			for mark, signer := range signers {
				byMark[mark].analyst = signer
			}
		case "item.not_examined":
			// Whoever signed a report of the item before is not the expert of an item that was not examined.
			var d struct{ Items []string }
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, mark := range d.Items {
				delete(signers, mark)
				if it := byMark[mark]; it != nil {
					it.analyst = ""
					if it.seal != "" {
						it.seal += fmt.Sprintf(" %s decided to send the item back (block %d of the case).",
							officer(b.Content, name), b.CaseSeq)
					}
				}
			}
		case "case.reopened":
			var d struct{ Items []string }
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for i, mark := range d.Items {
				d.Items[i] = Clean(mark)
			}
			c.reopenings = append(c.reopenings, fmt.Sprintf("block %d of the case, %s, item %s.",
				b.CaseSeq, inIST(b.Envelope.SavedAt), strings.Join(d.Items, ", ")))
			c.notReleased = true
		}
	}
	return c, nil
}

// officer begins a sentence about who did what a block records: the role of the block, and for an acting officer
// (FR-AUTH-06) also who it was and for whom. name is the officer's, or empty.
func officer(c cases.Content, name string) string {
	s := "The " + words(roleWords, c.Role)
	if c.For != "" {
		s += ", " + who(map[string]string{c.Actor: name}, c.Actor) + ", acting for " + Clean(c.For) + ","
	}
	return s
}

// reopened says, only of a case that was reopened, when and for which items.
func (c *certCase) reopened(out *bytes.Buffer) {
	if len(c.reopenings) == 0 {
		return
	}
	out.WriteString("\n")
	for _, r := range c.reopenings {
		fmt.Fprintf(out, "Reopened for an amended report: %s\n", r)
	}
	if c.notReleased {
		out.WriteString("The amended report is not released. The current version of each item below is the one released last.\n")
	}
}

// endedHolds says, only of a case with a hold that ended by itself, that no release of the two officers followed
// (D-74). It reads the blocks alone, as the verifier writes the certificate again from them.
func endedHolds(out *bytes.Buffer, blocks []ledger.Block) error {
	unsigned := map[int64]bool{} // by alert number
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return fmt.Errorf("block %d: %w", raw.N, err)
		}
		action := b.Content.Action
		if action != "hold.ended" && action != "hold.released" {
			continue
		}
		var d struct {
			Alert int64 `json:"alert_no"`
		}
		if err := json.Unmarshal(b.Content.Data, &d); err != nil {
			return fmt.Errorf("block %d: %w", raw.N, err)
		}
		unsigned[d.Alert] = action == "hold.ended"
	}
	for _, alert := range slices.Sorted(maps.Keys(unsigned)) {
		if unsigned[alert] {
			fmt.Fprintf(out, "\nThe hold of incident %d on this case ended by itself after the records were put back. "+
				"The Auditor and the Lab Manager had not both signed when this was written: it is not a release.\n", alert)
		}
	}
	return nil
}

// part is one line of a certificate: words of the form as they are, or a blank of the form with what stands before
// it. A blank with no value is what only the person signing can state.
type part struct {
	label, value string
	words        string
}

// formWords are the lines of a passage that stands in the certificate as it is.
func formWords(passage string) []part {
	var out []part
	for _, line := range strings.Split(passage, "\n") {
		out = append(out, part{words: line})
	}
	return out
}

func blank(label, value string) []part { return []part{{label: label, value: value}} }

func section(out *bytes.Buffer, heading string, parts ...[]part) {
	fmt.Fprintf(out, "\n%s\n", heading)
	for _, p := range slices.Concat(parts...) {
		value := p.value
		if strings.TrimSpace(value) == "" {
			value = personStates
		}
		if p.words != "" {
			fmt.Fprintf(out, "  %s\n", p.words)
		} else {
			fmt.Fprintf(out, "  %s: %s\n", p.label, value)
		}
	}
}

// boxes writes each choice, ticked when it is the one the record says.
func boxes(ticked string, names ...string) string {
	out := make([]string, len(names))
	for i, n := range names {
		mark := "[ ] "
		if n == ticked {
			mark = "[x] "
		}
		out[i] = mark + n
	}
	return strings.Join(out, "  ")
}

// sources are the kinds of source of the Schedule, and the one each item type of this system is.
var itemSource = map[string]string{"mobile": "Mobile", "computer": "Computer / Storage Media",
	"storage_media": "Computer / Storage Media", "cctv": "DVR"}

// who is an officer by name, where the records give one, and by user ID.
func who(names map[string]string, id string) string {
	if id == "" {
		return ""
	}
	if names[id] == "" {
		return Clean(id)
	}
	return names[id] + " (" + Clean(id) + ")"
}

// device is what the record says of the device or digital record source.
func device(it certItem) []part {
	var ids []string
	for _, id := range []struct{ name, value string }{{"IMEI", it.IMEI}, {"UIN", it.UIN}, {"UID", it.UID},
		{"MAC", it.MAC}, {"Cloud ID", it.CloudID}} {
		if id.value != "" {
			ids = append(ids, id.name+" "+Clean(id.value))
		}
	}
	return slices.Concat(
		blank("Make & Model", Clean(strings.TrimSpace(it.Make+" "+it.Model))),
		blank("Color", Clean(it.Colour)),
		blank("Serial Number", Clean(it.SerialNo)),
		blank("IMEI/UIN/UID/MAC/Cloud ID (as applicable)", strings.Join(ids, ", ")))
}

// shown is a fingerprint of a record with where it was recorded from.
type shown struct{ sha, from string }

func (it certItem) fingerprints() []shown {
	if it.hash == "" {
		return nil
	}
	return []shown{{Clean(it.hash), it.hashFrom}}
}

// reportFingerprints are those of the released reports, which stand for this system's own records. Of a case that
// was reopened every released version is listed, with its number.
func (c *certCase) reportFingerprints() []shown {
	var out []shown
	if len(c.reopenings) > 0 {
		latest := map[string]int{}
		for _, v := range c.versions {
			latest[v.Mark] = v.Number
		}
		for _, v := range c.versions {
			standing := "replaced"
			if v.Number == latest[v.Mark] {
				standing = "current"
			}
			out = append(out, shown{hex.EncodeToString(v.SHA256[:]), fmt.Sprintf("the released report of item %s, version %d, %s, released %s",
				Clean(v.Mark), v.Number, standing, inIST(v.At))})
		}
		return out
	}
	for _, r := range c.released {
		if r.Report != nil {
			out = append(out, shown{Clean(r.Report.SHA256), "the released report of item " + Clean(r.Mark)})
		}
	}
	return out
}

func (c *certCase) sourceParts(mark string) []part {
	var out []part
	for _, d := range c.documents {
		if d.Kind == "source_part_a" && d.Mark == mark {
			out = append(out, blank("Part A signed by the source, as attached to the case",
				Clean(d.Name)+", SHA-256 "+Clean(d.SHA256))...)
		}
	}
	return out
}

// signing is how each certificate ends, under the name that the form gives the signature.
func signing(signature string) []part {
	return slices.Concat(blank(signature, ""), blank("Date (DD/MM/YYYY)", ""), blank("Time (IST)", ""),
		formWords("hours (In 24 hours format)"), blank("Place", ""))
}

// added is what the system says beside the form: who is to sign, and where each fingerprint comes from.
func added(signer string, prints []shown, algorithm string, more ...[]part) []part {
	out := slices.Concat(formWords("Added by this system. Not part of the form."), blank("To be signed by", signer))
	for _, p := range prints {
		out = append(out, blank("HASH value recorded from", p.from+", "+ledger.Alg+" "+p.sha)...)
	}
	return slices.Concat(out, blank("Algorithm", algorithm),
		blank("Hash report", "fingerprints.txt of the court package of this case"), slices.Concat(more...))
}

func (c *certCase) otherOfItem(it certItem) string {
	other := "Item " + Clean(it.Mark) + ", case " + c.ref
	if it.seal != "" {
		other += ". " + it.seal
	}
	return other
}

func (c *certCase) labManagerSigns() string {
	if c.labManager == "" {
		return "Lab Manager"
	}
	signs := "Lab Manager, " + who(c.lmNames, c.labManager)
	if c.labManagerFor != "" {
		signs += ", acting for " + Clean(c.labManagerFor)
	}
	return signs
}

func (c *certCase) law(out *bytes.Buffer, law, pending string) {
	fmt.Fprintf(out, "\nLaw that applies: %s\n", law)
	fmt.Fprintf(out, "The case records that the matter %s already pending before 1 July 2024. The date of the FIR is not used.\n", pending)
	if c.acceptedBy != "" {
		fmt.Fprintf(out, "%s accepted the case on this record.\n", c.acceptedBy)
	}
}

// schedule is one Part of the form in the Schedule, about one source.
func schedule(expert bool, name string, ticked string, it certItem, other string, prints []shown) []part {
	heading, taken := "PART A\n(To be filled by the Party)", partATaken
	if expert {
		heading, taken = "PART B\n(To be filled by the Expert)", partBTaken
	}
	out := slices.Concat(formWords(heading),
		blank("I, (Name)", name), blank("Son/daughter/spouse of", ""), blank("residing/employed at", ""),
		formWords(affirm), formWords(taken),
		formWords(boxes(ticked, "Computer / Storage Media", "DVR", "Mobile", "Flash Drive")),
		formWords(boxes(ticked, "CD/DVD", "Server", "Cloud", "Other")),
		blank("Other", ""),
		device(it),
		blank("and any other relevant information, if any, about the device/digital record (specify)", other))
	if !expert {
		out = slices.Concat(out, formWords(lawfulControl), formWords(boxes("", "Owned", "Maintained", "Managed", "Operated")),
			formWords("by me (select as applicable)."))
	}
	const hashIs = "I state that the HASH value/s of the electronic/digital record/s is"
	var values []string
	for _, p := range prints {
		values = append(values, p.sha)
	}
	algorithm := "SHA256"
	if len(prints) == 0 {
		algorithm = ""
	}
	out = append(out, blank(hashIs, strings.Join(values, ", "))...)
	signature := "Name and signature"
	if expert {
		signature = "Name, designation and signature"
	}
	return slices.Concat(out, formWords("obtained through the following algorithm:—"),
		formWords(boxes(algorithm, "SHA1", "SHA256", "MD5", "Other (Legally acceptable standard)")),
		formWords("(Hash report to be enclosed with the certificate)"), signing(signature))
}

func algorithmOf(prints []shown) string {
	if len(prints) == 0 {
		return ""
	}
	return ledger.Alg
}

func (c *certCase) section63(out *bytes.Buffer) {
	c.law(out, `Section 63(4) of the Bharatiya Sakshya Adhiniyam, 2023`, "was not")
	out.WriteString("Part A is by the person in charge of the source of the record. Part B is by the expert.\n")
	out.WriteString("\nTHE SCHEDULE\n[See section 63(4)(c)]\nCERTIFICATE\n")
	for _, it := range c.items {
		mark, prints := Clean(it.Mark), it.fingerprints()
		section(out, "Part A, item "+mark,
			schedule(false, "", itemSource[it.Type], *it, c.otherOfItem(*it), prints),
			added("The party: the person in charge of the device or of the source of the record", prints,
				algorithmOf(prints), c.sourceParts(it.Mark)))
		expert := "The expert"
		if it.analyst != "" {
			expert += ", " + who(c.analystName, it.analyst)
		}
		section(out, "Part B, item "+mark,
			schedule(true, c.analystName[it.analyst], itemSource[it.Type], *it, c.otherOfItem(*it), prints),
			added(expert, prints, algorithmOf(prints)))
	}
	own, prints := "This system's own records of case "+c.ref, c.reportFingerprints()
	description := blank("Description of the record", ownRecords)
	section(out, "Part A, this system's own records",
		schedule(false, c.lmNames[c.labManager], "", certItem{}, own, prints),
		added(c.labManagerSigns(), prints, ledger.Alg, description))
	section(out, "Part B, this system's own records",
		schedule(true, "", "", certItem{}, own, prints),
		added("The expert", prints, ledger.Alg, description))
}

// section65B asks the signer for what sub-sections (4) and (2) require, in their words, and confirms nothing.
func (c *certCase) section65B(out *bytes.Buffer) {
	c.law(out, "Section 65B of the Indian Evidence Act, 1872", "was")
	out.WriteString("The words of the section below are those that the Information Technology Act, 2000 inserted. " +
		"Whether they were amended later was not checked.\n" +
		"Under sub-section (4) a certificate does any of the things (a) to (c) below.\n")
	confirm := formWords("[ ] Confirmed")
	certificate := func(heading, name, signer string, it certItem, other string, prints []shown, more ...[]part) {
		record := formWords(identifying)
		for _, p := range prints {
			record = append(record, blank("HASH value", p.sha)...)
		}
		if len(prints) == 0 {
			record = append(record, blank("HASH value", "")...)
		}
		conditions := slices.Concat(formWords(dealing), formWords("Those conditions, in the words of sub-section (2), each to be confirmed or struck out"))
		for _, condition := range conditions65B {
			conditions = slices.Concat(conditions, formWords(condition), confirm)
		}
		section(out, heading, blank("Name", name), record, blank("Manner in which it was produced", ""),
			formWords(particulars), device(it), blank("Other information", other),
			conditions, formWords(signedBy), blank("Responsible official position", ""),
			formWords(bestOfKnowledge), confirm, signing("Signature"),
			added(signer, prints, algorithmOf(prints), slices.Concat(more...)))
	}
	for _, it := range c.items {
		certificate("Certificate for item "+Clean(it.Mark), "", "", *it, c.otherOfItem(*it), it.fingerprints(),
			c.sourceParts(it.Mark))
	}
	certificate("Certificate for this system's own records", c.lmNames[c.labManager], c.labManagerSigns(), certItem{},
		"This system's own records of case "+c.ref, c.reportFingerprints(),
		blank("Description of the record", ownRecords))
}
