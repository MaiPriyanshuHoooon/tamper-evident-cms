package courtpkg

// The words of the law that certificate.txt repeats (ADR-047). They are copied and must not be edited for style.
// Line breaks are ours.

// The Schedule of the Bharatiya Sakshya Adhiniyam, 2023, "See section 63(4)(c)".
const (
	affirm = "do hereby solemnly affirm and\nsincerely state and submit as follows:—"

	partATaken = "I have produced electronic record/output of the digital record taken from the following\n" +
		"device/digital record source (tick mark):—"
	partBTaken = "The produced electronic record/output of the digital record are obtained from the following\n" +
		"device/digital record source (tick mark):—"

	// Part A only.
	lawfulControl = `The digital device or the digital record source was under the lawful control for regularly
creating, storing or processing information for the purposes of carrying out regular
activities and during this period, the computer or the communication device was working
properly and the relevant information was regularly fed into the computer during the
ordinary course of business. If the computer/digital device at any point of time was not
working properly or out of operation, then it has not affected the electronic/digital
record or its accuracy. The digital device or the source of the digital record is:—`
)

// Section 65B of the Indian Evidence Act, 1872, as the Second Schedule of the Information Technology Act, 2000
// inserted it: sub-section (4), and the conditions of sub-section (2) that its clause (c) names.
const (
	identifying = `(a) identifying the electronic record containing the statement and describing the manner in which it was
produced;`
	particulars = `(b) giving such particulars of any device involved in the production of that electronic record as may be
appropriate for the purpose of showing that the electronic record was produced by a computer;`
	dealing  = `(c) dealing with any of the matters to which the conditions mentioned in sub-section (2) relate,`
	signedBy = `and purporting to be signed by a person occupying a responsible official position in relation to the
operation of the relevant device or the management of the relevant activities (whichever is appropriate)`
	bestOfKnowledge = `shall be evidence of any matter stated in the certificate; and for the purposes of this sub-section it shall be
sufficient for a matter to be stated to the best of the knowledge and belief of the person stating it.`
)

var conditions65B = []string{
	`(a) the computer output containing the information was produced by the computer during the period over which
the computer was used regularly to store or process information for the purposes of any activities regularly
carried on over that period by the person having lawful control over the use of the computer;`,
	`(b) during the said period, information of the kind contained in the electronic record or of the kind from
which the information so contained is derived was regularly fed into the computer in the ordinary course of
the said activities;`,
	`(c) throughout the material part of the said period, the computer was operating properly or, if not, then in
respect of any period in which it was not operating properly or was out of operation during that part of the
period, was not such as to affect the electronic record or the accuracy of its contents; and`,
	`(d) the information contained in the electronic record reproduces or is derived from such information fed
into the computer in the ordinary course of the said activities.`,
}

// ownRecords is what this system calls its own records (FR-CRT-04).
const ownRecords = "A hash-chained, add-only ledger with an independent auditor"
