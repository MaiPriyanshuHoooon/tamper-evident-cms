# ADR-047: The certificate is in the words of the Act
**Status:** Proposed 2026-12-26 (decision D-79, Q21). **No law officer has looked at it.**

## Context
- Until now the statements of the certificate were marked blanks, because the repository held no wording of the Act.
- Priyanshu Malik decided for the MVP that the certificate takes the wording of the Schedule of the Act itself (D-79).

## Sources
| Text | Copy read | SHA-256 of the file |
|---|---|---|
| Bharatiya Sakshya Adhiniyam, 2023, the Schedule | Gazette of India, `https://www.mha.gov.in/files/documents/250882_english_01042024_0.pdf` | `13e2b6eb66add222c7262ccaa0b08d58e48ca22cdf0953f6541123ef039de239` |
| The same | India Code, `https://indiacode.gov.in/server/api/core/bitstreams/ef80c869-f239-41fb-a9ff-f7336a2e485a/content` | `100c6173fc451d9099274d53bf73b6384bac8ac02ea1971f6e18bbef94979a60` |
| Section 65B of the Indian Evidence Act, 1872, as inserted by the Second Schedule of the Information Technology Act, 2000 | Gazette of India, `https://cca.gov.in/sites/files/pdf/ACT/ACT2000.pdf` | `4e0dd7be87cebd3e5f8cb966a5f973361a4f37f49073ad8aa3436cba501f5514` |

- **The two copies of the Schedule were compared** after folding white space. The only difference is 28 characters in the India Code copy: pieces of the word "IndiaCode" that the text extraction picks up from the mark printed across its pages. The words of the Schedule are the same. Both copies show the same Gazette print, so they are two publishers but not two separate typings.
- **Section 65B** was read in one copy only, in the text as inserted in 2000. **Whether it was amended later was not checked.** The certificate says so.

## Decision
- **Section 63:** Part A and Part B for each item and for the system's own records, with the words of the Schedule in its order. Where the form has a blank, the line breaks: the words before the blank, a colon, and the value. Line breaks are ours.
- **Filled in only from records:** the name of the analyst (Part B) and of the Lab Manager (Part A of the system's records), the kind of source, make and model, serial number, identifiers, the hash value, and the tick at SHA256. The blank for "any other relevant information" names the item and the case.
- **Left to the signer:** every other blank, "Owned / Maintained / Managed / Operated", and every signature.
- **Section 65B** has no form. The certificate asks for what sub-section (4) lists under (a), (b) and (c) and for each condition of sub-section (2), in the words of the section, each with an unticked box. The signer confirms or strikes out. Sub-section (3), several computers, is not asked.
- **Beside the form:** who is to sign, where each hash value was recorded, the algorithm (SHA-256) and the hash report stand under "Added by this system. Not part of the form."
- **It stays a draft.** The second line says "Draft, to be looked at by a law officer", and it is no certificate until it is signed.
- **One function** (`courtpkg.Certificate`) writes it for the export, the print and `cms-verify`.

## Consequences
- **A package made by an earlier version fails `cms-verify` of this version at `certificate.txt`.** No package has left the system, so no format version is added (ADR-028). The next change of wording after a package has left needs one.
- A law officer must check the wording, the layout and the 65B statements before a certificate is used in a court.
