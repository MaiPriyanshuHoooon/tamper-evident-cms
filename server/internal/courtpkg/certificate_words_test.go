package courtpkg_test

// F8.8 (D-79): the certificate is in the words of the Act. The words below are copied from the Gazette of India
// print of the Schedule of the Bharatiya Sakshya Adhiniyam, 2023, and of section 65B of the Indian Evidence Act as
// the Information Technology Act, 2000 inserted it (ADR-047).

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// inOrder asks that every passage stands in the text, one after the other. Line breaks do not count.
func inOrder(t *testing.T, what, text string, passages []string) {
	t.Helper()
	rest := strings.Join(strings.Fields(text), " ")
	for _, p := range passages {
		i := strings.Index(rest, p)
		if i < 0 {
			t.Errorf("%s lacks, or has out of order: %q", what, p)
			continue
		}
		rest = rest[i+len(p):]
	}
}

const (
	device   = "Computer / Storage Media"
	specify  = "and any other relevant information, if any, about the device/digital record (specify)"
	hashIs   = "I state that the HASH value/s of the electronic/digital record/s is"
	through  = "obtained through the following algorithm:—"
	enclosed = "(Hash report to be enclosed with the certificate)"
	affirm   = "do hereby solemnly affirm and sincerely state and submit as follows:—"
)

func TestCertificate_HasTheWordsOfTheScheduleInItsOrder_F8_8(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	cert := certificate(t, caseA, caseBlocks(s, caseA))
	middle := []string{device, "DVR", "Mobile", "Flash Drive", "CD/DVD", "Server", "Cloud", "Other",
		"Make & Model", "Color", "Serial Number", "IMEI/UIN/UID/MAC/Cloud ID", "(as applicable)", specify}
	hash := []string{hashIs, through, "SHA1", "SHA256", "MD5", "Other", "(Legally acceptable standard)", enclosed}
	end := []string{"Date (DD/MM/YYYY)", "Time (IST)", "(In 24 hours format)", "Place"}
	join := func(parts ...[]string) (out []string) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	partA := join([]string{"(To be filled by the Party)", "I,", "(Name)", "Son/daughter/spouse of", "residing/employed at",
		affirm, "I have produced electronic record/output of the digital record taken from the following " +
			"device/digital record source (tick mark):—"}, middle, []string{
		"The digital device or the digital record source was under the lawful control for regularly creating, storing " +
			"or processing information for the purposes of carrying out regular activities and during this period, the " +
			"computer or the communication device was working properly and the relevant information was regularly fed " +
			"into the computer during the ordinary course of business. If the computer/digital device at any point of " +
			"time was not working properly or out of operation, then it has not affected the electronic/digital record " +
			"or its accuracy. The digital device or the source of the digital record is:—",
		"Owned", "Maintained", "Managed", "Operated", "by me (select as applicable)."}, hash,
		[]string{"Name and signature"}, end)
	partB := join([]string{"(To be filled by the Expert)", "I,", "(Name)", "Son/daughter/spouse of", "residing/employed at",
		affirm, "The produced electronic record/output of the digital record are obtained from the following " +
			"device/digital record source (tick mark):—"}, middle, hash, []string{"Name, designation and signature"}, end)
	for _, mark := range []string{"item M-1", "item M-2", "this system's own records"} {
		a, b := section(t, cert, "Part A, "+mark), section(t, cert, "Part B, "+mark)
		inOrder(t, "Part A, "+mark, a, partA)
		inOrder(t, "Part B, "+mark, b, partB)
		for _, not := range []string{"lawful control", "Owned"} {
			if strings.Contains(b, not) {
				t.Errorf("Part B, %s: the Schedule does not have %q there", mark, not)
			}
		}
	}
	// Only the algorithm of the records is ticked.
	a := section(t, cert, "Part A, item M-1")
	if !strings.Contains(a, "[x] SHA256") || !strings.Contains(a, "[ ] SHA1") || !strings.Contains(a, "[ ] MD5") {
		t.Errorf("the algorithm boxes:\n%s", a)
	}
}

func TestCertificate_AsksTheSignerForWhatSection65BRequires_F8_8(t *testing.T) {
	t.Parallel()
	_, blocks := registered(t, "401/2026", func(c, _, _ map[string]any) { c["pending_before_2024_07_01"] = true })
	cert := certificate(t, "401/2026", blocks)
	inOrder(t, "the certificate under section 65B", cert, []string{
		"identifying the electronic record containing the statement and describing the manner in which it was produced",
		"giving such particulars of any device involved in the production of that electronic record as may be " +
			"appropriate for the purpose of showing that the electronic record was produced by a computer",
		"dealing with any of the matters to which the conditions mentioned in sub-section (2) relate",
		"the computer output containing the information was produced by the computer during the period over which the " +
			"computer was used regularly to store or process information for the purposes of any activities regularly " +
			"carried on over that period by the person having lawful control over the use of the computer;",
		"during the said period, information of the kind contained in the electronic record or of the kind from which " +
			"the information so contained is derived was regularly fed into the computer in the ordinary course of the " +
			"said activities;",
		"throughout the material part of the said period, the computer was operating properly or, if not, then in " +
			"respect of any period in which it was not operating properly or was out of operation during that part of " +
			"the period, was not such as to affect the electronic record or the accuracy of its contents; and",
		"the information contained in the electronic record reproduces or is derived from such information fed into " +
			"the computer in the ordinary course of the said activities.",
		"a person occupying a responsible official position in relation to the operation of the relevant device or the " +
			"management of the relevant activities (whichever is appropriate)",
		"to the best of the knowledge and belief of the person stating it",
	})
	if strings.Contains(cert, "[x] Confirmed") || !strings.Contains(cert, "[ ] Confirmed") {
		t.Errorf("each statement is for the signer to confirm:\n%s", cert)
	}
}
