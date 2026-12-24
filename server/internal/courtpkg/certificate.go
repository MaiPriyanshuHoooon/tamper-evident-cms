package courtpkg

// certificate.txt (FR-CRT-02, FR-CRT-03, FR-CRT-04): the certificate, pre-filled from the signed records and left
// for people to complete and sign. Like every text here it is written by the export and written again by the
// verifier, and compared.
//
// The wording is limited to what the requirements, the glossary and the screen mockup give. The repository holds no
// statutory wording, so it is a marked blank, and the certificate says that it is a draft.
//
// Names are taken from h only for an officer at a block that he or she signed: the verifier has the user blocks of
// signers only, and must write the same text.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

	// From the later blocks. analyst is the signer of the item's newest report.
	hash, hashFrom, analyst string
}

type certCase struct {
	ref           string
	pendingBefore bool
	accepted      bool
	items         []*certItem
	documents     []certDocument
	labManager    string // who released the reports
	labManagerFor string // whom that officer acted for, when not the Lab Manager (FR-AUTH-06)
	released      []releasedReport
	// versions are the reports of every release. reopenings are the lines that say when the case was reopened
	// (FR-WF-16), and notReleased that the last one has no amended release yet.
	versions             []workflow.Version
	reopenings           []string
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
		"Draft wording, to be approved by the law officer")
	fmt.Fprintf(&out, "This is a draft to be completed and signed. It is not a certificate until it is signed.\n"+
		"What the records of this system do not state is marked \"%s\".\n", personStates)
	c.reopened(&out)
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
	for _, b := range log.Blocks {
		var d struct {
			Items    []json.RawMessage
			Imaged   *fingerprint
			Receipts []struct {
				Mark        string
				Fingerprint *struct{ Computed fingerprint }
			}
		}
		by := b.Content.Actor
		name := ""
		if u, ok := h.At(b.Envelope.N, by); ok {
			name = Clean(u.Name)
		}
		switch b.Content.Action {
		case "case.accepted":
			c.accepted = true
		case "item.imaged", "items.received", "report.signed":
			if err := json.Unmarshal(b.Content.Data, &d); err != nil {
				return nil, fmt.Errorf("block %d: %w", b.N, err)
			}
			for _, r := range d.Receipts {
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
					it.hashFrom = fmt.Sprintf("the image of the item, block %d of the case", b.CaseSeq)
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

// field is one line of a certificate. A field with no value is what only the person signing can state.
type field struct{ label, value string }

func section(out *bytes.Buffer, heading string, fields []field) {
	fmt.Fprintf(out, "\n%s\n", heading)
	for _, f := range fields {
		value := f.value
		if strings.TrimSpace(value) == "" {
			value = personStates
		}
		fmt.Fprintf(out, "  %s: %s\n", f.label, value)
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
var (
	sources    = []string{"Computer / storage media", "DVR", "Mobile", "Flash drive", "CD / DVD", "Server", "Cloud", "Other"}
	itemSource = map[string]string{"mobile": "Mobile", "computer": "Computer / storage media",
		"storage_media": "Computer / storage media", "cctv": "DVR"}
)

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

// device are the fields that describe the source of the record.
func device(it certItem, other string) []field {
	var ids []string
	for _, id := range []struct{ name, value string }{{"IMEI", it.IMEI}, {"UIN", it.UIN}, {"UID", it.UID},
		{"MAC", it.MAC}, {"Cloud ID", it.CloudID}} {
		if id.value != "" {
			ids = append(ids, id.name+" "+Clean(id.value))
		}
	}
	return []field{
		{"Digital record source", boxes(itemSource[it.Type], sources...)},
		{"Make and model", Clean(strings.TrimSpace(it.Make + " " + it.Model))},
		{"Colour", Clean(it.Colour)},
		{"Serial number", Clean(it.SerialNo)},
		{"IMEI / UIN / UID / MAC / Cloud ID", strings.Join(ids, ", ")},
		{"Other information", other},
	}
}

// statements are the choices that no record makes.
var statements = []field{
	{"Lawful control", "[ ] The device was under lawful control, in regular use and working properly"},
	{"The device is, by me", boxes("", "Owned", "Maintained", "Managed", "Operated")},
}

func hashFields(it certItem) []field {
	out := []field{{"Hash value", Clean(it.hash)}, {"Algorithm", ""}}
	if it.hash != "" {
		out[1].value = ledger.Alg
		out = append(out, field{"Hash value recorded from", it.hashFrom})
	}
	return append(out, field{"Hash report", "fingerprints.txt of the court package of this case"})
}

// reportFields are the fingerprints of the released reports, which stand for this system's own records. Of a
// case that was reopened every released version is listed, with its number.
func (c *certCase) reportFields() []field {
	var out []field
	add := func(sha, from string) {
		out = append(out, field{"Hash value", sha}, field{"Hash value recorded from", from})
	}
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
			add(hex.EncodeToString(v.SHA256[:]), fmt.Sprintf("the released report of item %s, version %d, %s, released %s",
				Clean(v.Mark), v.Number, standing, inIST(v.At)))
		}
	} else {
		for _, r := range c.released {
			if r.Report != nil {
				add(Clean(r.Report.SHA256), "the released report of item "+Clean(r.Mark))
			}
		}
	}
	return append(out, field{"Algorithm", ledger.Alg},
		field{"Hash report", "fingerprints.txt of the court package of this case"},
		field{"Description of the record", "A hash-chained, add-only ledger with an independent auditor"})
}

func (c *certCase) sourceParts(mark string) []field {
	var out []field
	for _, d := range c.documents {
		if d.Kind == "source_part_a" && d.Mark == mark {
			out = append(out, field{"Part A signed by the source, as attached to the case",
				Clean(d.Name) + ", SHA-256 " + Clean(d.SHA256)})
		}
	}
	return out
}

// signing is how each section ends.
func signing(signer string) []field {
	return []field{{"To be signed by", signer}, {"Signature", ""}, {"Date", ""}, {"Time (IST)", ""}, {"Place", ""}}
}

// person are the fields about who signs.
func person(name string) []field {
	return []field{{"Name", name}, {"Son/daughter/spouse of", ""}, {"Residing/employed at", ""}}
}

func (c *certCase) otherOfItem(mark string) string { return "Item " + Clean(mark) + ", case " + c.ref }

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
	if c.accepted {
		out.WriteString("The Lab Manager accepted the case on this record.\n")
	}
}

func (c *certCase) section63(out *bytes.Buffer) {
	c.law(out, `Section 63(4) of the Bharatiya Sakshya Adhiniyam, 2023`, "was not")
	out.WriteString("Part A is by the person in charge of the source of the record. Part B is by the expert.\n")
	statement := field{"Statutory statement of the person signing", ""}
	for _, it := range c.items {
		mark := Clean(it.Mark)
		body := slices.Concat(device(*it, c.otherOfItem(it.Mark)), statements, hashFields(*it))
		section(out, "Part A, item "+mark, slices.Concat(person(""), body, c.sourceParts(it.Mark), []field{statement},
			signing("The party: the person in charge of the device or of the source of the record")))
		expert := "The expert"
		if it.analyst != "" {
			expert += ", " + who(c.analystName, it.analyst)
		}
		section(out, "Part B, item "+mark, slices.Concat(person(c.analystName[it.analyst]), body, []field{statement},
			signing(expert)))
	}
	body := slices.Concat(device(certItem{}, "This system's own records of case "+c.ref), statements, c.reportFields(),
		[]field{statement})
	section(out, "Part A, this system's own records",
		slices.Concat(person(c.lmNames[c.labManager]), body, signing(c.labManagerSigns())))
	section(out, "Part B, this system's own records", slices.Concat(person(""), body, signing("The expert")))
}

// section65B leaves every statement of the Act to the signer: the repository holds none of its wording.
func (c *certCase) section65B(out *bytes.Buffer) {
	c.law(out, "Section 65B of the Indian Evidence Act, 1872", "was")
	statement := field{"Statements required by Section 65B", ""}
	for _, it := range c.items {
		section(out, "Certificate for item "+Clean(it.Mark), slices.Concat(person(""),
			device(*it, c.otherOfItem(it.Mark)), hashFields(*it), c.sourceParts(it.Mark), []field{statement},
			signing("")))
	}
	section(out, "Certificate for this system's own records", slices.Concat(person(c.lmNames[c.labManager]),
		device(certItem{}, "This system's own records of case "+c.ref), c.reportFields(), []field{statement},
		signing(c.labManagerSigns())))
}
