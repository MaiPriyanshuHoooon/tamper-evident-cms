# ADR-033: A list of cancelled certificates is imported by the Super Admin and a Lab Manager
**Status:** Proposed 2026-12-23

## Context
- A new list must be accepted on removable media as a recorded two-person step (FR-SIG-03). The requirement does not say who.
- The list decides who may sign. So the list judges the people who bring it.
- When the list held has run out, nobody can sign with a DSC of that authority.

## Decision
- **Who:** the Super Admin brings the list and signs; a Lab Manager confirms. They are the same two persons who change users. The Super Admin gets no access to case data.
- **One block of no case**, signed by both, holding the fingerprint, issuer and dates of the list, and its number when it has one. The list is stored in the same transaction.
- **The signers are judged with the new list in addition to the lists held.** A list that cancels a signer refuses that signer.
- **The list is accepted** only with a good signature of a trusted authority, right dates and a time of issue newer than the list held. The number is compared too when both lists have one (changed 2026-12-26, below).
- **A cancelled authority:** every certificate between the signer and the root is held to the list of the authority above it, where that list is held. So a list of the root that cancels an issuing authority refuses sign-in, signing and the import of that authority's lists, on both servers and in `cms-verify`. A missing list of the root refuses nobody: the sites already installed hold only the lists of the issuing authorities. Both servers warn of it in their log.
- **The folder stays** for installation and for the case that nobody can sign in. It is not recorded in the ledger. The documents say so.
- **The Auditor** records the block and still reads its lists from its own folder. It does not trust a list because the main server has it.

## Consequences
- A site needs both officers present, and both must be good by the lists held. If the held list of **their own** authority has run out and the new list is of another authority, only the folder can help.
- The list must be carried to the Auditor server separately. A recorded step on the Auditor server is left open.
- A list put into the folder leaves no record in the ledger. The server log names the file.
- **Only a list of all the certificates of its authority is taken.** The system takes the newest list as the whole of what an authority has cancelled, so a shorter list would make cancelled certificates good again. These are refused by the import, by the folder, when a list is stored or read, and by `cms-verify`:
  - a delta list (only the changes since a full list);
  - a list whose Issuing Distribution Point limits it in another way than by kind (below): only attribute certificates, only some reasons, an indirect list, or both kinds at once;
  - a list with any other critical field that the program does not know, in the list or in one of its entries.
- **A list for one kind of certificate** (changed 2026-12-25, below) is taken and counts for that kind only.
- **A list that names a distribution point** may be one part of a split list. It is taken only when no list of that authority and key is held, or when the one held names the same point. A list without a point is always taken.
- **Lists stored before these rules** are judged the same way each time they are read. One that is refused stays stored and does not count. A refused file in the folder stops the start of the server; take it out.
- **Limits:** if the first list of an authority is one part of a split list, the system cannot tell. If an authority that names a point changes its address, its new lists are refused until a list without a point is brought. No real list of an authority has been tried.
- The warning and the page group lists by the name of the authority and its key identifier. An authority that takes a new key has two lists.
- The list of an old key is warned about like any other, although no officer may have a certificate of it any more. The system keeps no officer's certificate to tell.
- **Records signed with a DSC that a later list cancels from an earlier date** are genuine but doubtful. They give an alert that names them and no hold, because nothing can be restored (D-62, Q23; the Lab Manager decides with the law officer). Importing such a list does not ask about them first. The main server judges a saved record by the list that the record names, so its cases still open (SDS §3.6).

## Changed 2026-12-25: lists for one kind of certificate (D-79, Q31)
- **Decision:** a list marked `onlyContainsUserCerts` is taken for checking officers' certificates, and one marked `onlyContainsCACerts` for the certificates of authorities (RFC 5280, 5.2.5 and 6.3.3). Each is never used for the other kind. A full list serves both. The newest counts for each kind. The kind of a certificate is told by its basic constraints.
- **Split lists and import** are judged for each kind by itself. A new list must be newer in time than the one held for every kind that it speaks of, and newer in number where both speak of the same kinds.
- **Only the wrong kind held:** an officer is then as if no list were held, so sign-in and signing are refused. An authority is the same when the only list of the authority above it is for user certificates. With no list at all of the authority above, nobody is refused, as before.
- **Sources:** when this was built, neither the Interoperability Guidelines nor the Certificate Policy of the Controller of Certifying Authorities could be read. The guidelines were read on 2026-12-26 (below). The Certificate Policy and RFC 5280 were not read again.

## Changed 2026-12-26: the number of a list is optional
**Source:** Interoperability Guidelines of the Controller of Certifying Authorities, version 4.1 of 16.06.2026, `https://cca.gov.in/sites/files/pdf/guidelines/CCA-IOG.pdf`, "CRL Profile", pages 94 and 95 (SHA-256 of the file `ecb6abc3cad4a233992753d4668f367140ffa77f879068f762c63c2f7175ccb4`).

- **Decision:** the profile marks the CRL number optional. A list without one is taken and judged by its time of issue alone: it must be later than the list held. The number is compared only when both lists have one. The signed block and the page then give no number.
- **The profile names no Issuing Distribution Point,** and the guidelines say nothing of split or delta lists. The rules above for such lists stay, for a list that carries the field.

| Profile | What the system does |
|---|---|
| Version 2 | Only version 2 is read |
| Signature with SHA-256 and RSA, or SHA-256 and ECDSA | Both are checked |
| Issuer: the name of the authority, each value a printable string | The name must be the same, byte for byte, as in the authority's certificate. A list that writes the name in another string type than the certificate is refused |
| thisUpdate and nextUpdate required | A list without a next update, or past it, is refused at import |
| Entries: serial number and date | Read in either form of the date |
| CRL number optional, not critical | As above |
| Authority key identifier required | Used to tell two keys of one authority apart. A list without it is still taken, and is then listed apart from the lists that have it |
| Entry reason code, optional | Read over; a cancellation counts whatever the reason |
| No other field is named | Another field that is not critical is passed over. A critical one refuses the list |

By this reading, a list that follows the profile is refused only in the case in the "Issuer" row. No real list of an authority has been tried.
