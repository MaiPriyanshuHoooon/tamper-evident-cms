# Asking the keeper, not the carrier

- A report travels from the main server, through a web page, to the officer. Both could be changed by someone who controls that server.
- So the carrier cannot say whether what it carries is right.
- The officer's own program asks a second keeper, the Auditor server, for the fingerprint of the released report.
- It knows the keeper by a certificate fingerprint and a public key put in at installation, not by anything sent over the network.
- The officer proves who he or she is with the DSC inside the TLS connection itself. No password crosses it.
- Only when every file matches does the program put the files in the folder.
- What it does not prove: that the analyst's report is correct. It proves that it is the report that was released.
- Where: `server/internal/signer/report.go`, `server/internal/signer/auditor.go`, `server/internal/auditor/officers.go`.
