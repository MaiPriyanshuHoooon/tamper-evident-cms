package signer

// The calls to the Auditor server's address for signing programs, and the checks of its answer. The token signs
// the TLS handshake, which shows the Auditor who asks.

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/pin"
)

const (
	auditorTime = 30 * time.Second
	// maxRelease bounds the answer: a release and its report blocks, of at most 1 MiB of content each.
	maxRelease = 64 << 20
)

// AuditorLink is the installed setting for the Auditor server. Nothing in it can be given by the web page or the
// main server.
type AuditorLink struct {
	URL         string           // https://host:port, the Auditor's address for signing programs
	Fingerprint [32]byte         // SHA-256 of that server's TLS certificate, the only one accepted
	Key         *ecdsa.PublicKey // checks the receipts and the signed count
	Folder      string           // full path; checked reports are saved here
}

func (l *AuditorLink) check() error {
	u, err := url.Parse(l.URL)
	switch {
	case err != nil || u.Scheme != "https" || u.Host == "" || l.URL != "https://"+u.Host:
		return fmt.Errorf("signer: the Auditor's address %q must look like https://auditor.lab.example:8446", l.URL)
	case l.Fingerprint == [32]byte{}:
		return errors.New("signer: the fingerprint of the Auditor's certificate is required")
	case l.Key == nil:
		return errors.New("signer: the Auditor's public key is required")
	case !filepath.IsAbs(l.Folder):
		return fmt.Errorf("signer: the reports folder %q must be a full path", l.Folder)
	}
	return nil
}

// pssSigner is a token that can make the RSA-PSS signature TLS 1.3 asks of an RSA key.
type pssSigner interface {
	SignPSS(msg []byte) ([]byte, error)
}

// handshakeKey lets the token sign the TLS handshake and nothing else.
type handshakeKey struct {
	token  Token
	public crypto.PublicKey
	failed error // why the token did not sign
}

func (k *handshakeKey) Public() crypto.PublicKey { return k.public }

// Sign is not used: a token takes a whole message and hashes it itself, so TLS calls SignMessage.
func (k *handshakeKey) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("signer: the token signs a whole message only")
}

func (k *handshakeKey) SignMessage(_ io.Reader, msg []byte, opts crypto.SignerOpts) (sig []byte, err error) {
	if _, pss := opts.(*rsa.PSSOptions); !pss {
		sig, err = k.token.Sign(msg)
	} else if signs, ok := k.token.(pssSigner); ok {
		sig, err = signs.SignPSS(msg)
	} else {
		err = errors.New("this token cannot make the signature that the connection to the Auditor needs")
	}
	k.failed = err
	return sig, err
}

// call makes one request to the Auditor with the officer's certificate. tokenErr is set when the token did not
// sign; err is every other failure to get an answer.
func (p *Program) call(method, path string, body []byte, chain []*x509.Certificate) (status int, answer []byte, tokenErr, err error) {
	key := &handshakeKey{token: p.cfg.Token, public: chain[0].PublicKey}
	scheme := tls.ECDSAWithP256AndSHA256
	switch public := chain[0].PublicKey.(type) {
	case *rsa.PublicKey:
		scheme = tls.PSSWithSHA256
	case *ecdsa.PublicKey:
		// limit: the token signs with SHA-256 only, which TLS 1.3 takes with a P-256 key; a longer curve would
		// need the token to sign with a longer hash.
		if public.Curve != elliptic.P256() {
			return 0, nil, errors.New("the key on this token cannot be used for the connection to the Auditor server"), nil
		}
	}
	cert := tls.Certificate{Certificate: der(chain), PrivateKey: key, Leaf: chain[0],
		SupportedSignatureAlgorithms: []tls.SignatureScheme{scheme}}
	client := &http.Client{
		Timeout: auditorTime,
		// No proxy, and a new handshake each time.
		Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			// The installed fingerprint is the only trust: VerifyConnection checks it, before anything is sent.
			InsecureSkipVerify:   true,
			VerifyConnection:     pin.Verify(p.cfg.Auditor.Fingerprint),
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	r, err := http.NewRequest(method, p.cfg.Auditor.URL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, nil, err
	}
	res, err := client.Do(r)
	if err != nil {
		return 0, nil, key.failed, err
	}
	defer res.Body.Close() // read below; nothing is lost if closing fails
	answer, err = io.ReadAll(io.LimitReader(res.Body, maxRelease+1))
	if err != nil {
		return 0, nil, nil, err
	}
	if len(answer) > maxRelease {
		return 0, nil, nil, errors.New("the answer is too large")
	}
	return res.StatusCode, answer, nil, nil
}

func (p *Program) alertAuditor(caseRef, mark, expected, computed string, chain []*x509.Certificate) error {
	body, err := json.Marshal(map[string]string{"case": caseRef, "mark": mark, "expected": expected, "computed": computed})
	if err != nil {
		return err
	}
	status, _, tokenErr, err := p.call(http.MethodPost, "/alerts/report-mismatch", body, chain)
	if err := errors.Join(tokenErr, err); err != nil {
		return err
	}
	if status/100 != 2 {
		return fmt.Errorf("the Auditor answered %d", status)
	}
	return nil
}

// released is what the Auditor's answer proved.
type released struct {
	block       int64
	files       []reportFile
	notExamined []string
}

// fetchRelease asks for the release of a case and checks the answer. reason is why the download is refused; an
// error is a fault of the token.
func (p *Program) fetchRelease(caseRef string, chain []*x509.Certificate) (out released, reason string, err error) {
	nonce := rand.Text()
	status, body, tokenErr, err := p.call(http.MethodGet, "/releases/"+url.PathEscape(caseRef)+"?nonce="+nonce, nil, chain)
	switch {
	case tokenErr != nil:
		return out, "", tokenErr
	case err != nil:
		slog.Error("signer: the Auditor was not reached", "err", err)
		return out, reasonNoAuditor, nil
	case status == http.StatusForbidden || status == http.StatusNotFound:
		return out, reasonNotYours, nil
	case status == http.StatusConflict:
		return out, reasonNotReleased, nil
	case status == http.StatusLocked:
		return out, reasonHeld, nil
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return out, reasonNoAuditor, nil
	case status != http.StatusOK:
		return out, reasonBadAnswer, nil
	}
	keys, err := p.auditorKeys()
	var held bool
	if err == nil {
		out, held, err = checkRelease(body, keys, caseRef, nonce)
	}
	if err != nil { // the Auditor may have changed its key
		learnedKeys, learned := p.learnKeys(chain)
		switch {
		case learned == nil:
			out, held, err = checkRelease(body, learnedKeys, caseRef, nonce)
		case errors.Is(learned, ledger.ErrNewKeyNeeded):
			slog.Error("signer: the Auditor's key was replaced after a loss or theft", "err", learned)
			return released{}, reasonNewKey, nil
		}
	}
	switch {
	case err != nil:
		slog.Error("signer: the Auditor's answer was refused", "case", caseRef, "err", err)
		return released{}, reasonBadAnswer, nil
	case held:
		return released{}, reasonHeld, nil
	}
	return out, "", nil
}

type sentBlock struct {
	Envelope []byte         `json:"envelope"`
	Receipt  ledger.Receipt `json:"receipt"`
}

// checkRelease accepts an answer only if the signed count is the one asked for now, every block has the
// Auditor's receipt and its officers' signatures, one block releases the case, and every report it names is
// signed by a report block of the same case before it (SDS 5.2 step 4).
func checkRelease(body []byte, keys ledger.Keys, caseRef, nonce string) (out released, held bool, err error) {
	var answer struct {
		Count   ledger.CaseCount `json:"count"`
		Release sentBlock        `json:"release"`
		Reports []sentBlock      `json:"reports"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return out, false, err
	}
	count := answer.Count
	if err := count.Verify(keys.Last()); err != nil {
		return out, false, err
	}
	if count.CaseRef != caseRef || count.Nonce != nonce {
		return out, false, errors.New("the signed count is not the answer to this question")
	}
	if count.Held {
		return out, true, nil
	}
	check := func(b sentBlock, action string) (ledger.Envelope, []byte, error) {
		none := ledger.Envelope{}
		e, block, err := receipted(b, keys.At(b.Receipt.N))
		if err != nil {
			return none, nil, err
		}
		if b.Receipt.CaseRef != caseRef || block.CaseRef != caseRef || e.CaseSeq > count.Count {
			return none, nil, fmt.Errorf("block %d is not of this case", e.N)
		}
		said, _, data, err := ledger.Said(e.Content)
		if err != nil {
			return none, nil, err
		}
		if said != action {
			return none, nil, fmt.Errorf("block %d is %q, not %q", e.N, said, action)
		}
		if len(e.Signatures) == 0 {
			return none, nil, fmt.Errorf("block %d has no signature", e.N)
		}
		for _, s := range e.Signatures {
			if err := checkSignature(s, e.Content); err != nil {
				return none, nil, fmt.Errorf("block %d: %w", e.N, err)
			}
		}
		return e, data, nil
	}

	release, data, err := check(answer.Release, "report.released")
	if err != nil {
		return out, false, err
	}
	list, err := ledger.ReleasedReports(data)
	if err != nil {
		return out, false, err
	}
	signedBy := map[reportFile]string{}
	for _, b := range answer.Reports {
		e, data, err := check(b, "report.signed")
		if err != nil {
			return out, false, err
		}
		if e.CaseSeq >= release.CaseSeq {
			return out, false, fmt.Errorf("report block %d is after the release", e.N)
		}
		reports, err := ledger.SignedReports(data)
		if err != nil {
			return out, false, err
		}
		for mark, sha := range reports {
			signedBy[reportFile{Mark: mark, SHA256: hex.EncodeToString(sha[:])}] = e.Signatures[0].By
		}
	}
	out.block = release.N
	for mark, sha := range list {
		if sha == nil {
			out.notExamined = append(out.notExamined, mark)
			continue
		}
		f := reportFile{Mark: mark, SHA256: hex.EncodeToString(sha[:])}
		by, ok := signedBy[f]
		if !ok {
			return out, false, fmt.Errorf("no report block signs the released report of item %q", mark)
		}
		f.By = by
		out.files = append(out.files, f)
	}
	slices.SortFunc(out.files, func(a, b reportFile) int { return strings.Compare(a.Mark, b.Mark) })
	slices.Sort(out.notExamined)
	return out, false, nil
}

// checkSignature checks one DSC signature of a block with the certificate the block holds. Whether that
// certificate may sign was checked by the Auditor before it gave the receipt.
func checkSignature(s ledger.Signature, content []byte) error {
	if len(s.Certs) == 0 {
		return errors.New("a signature has no certificate")
	}
	raw, err := base64.StdEncoding.DecodeString(s.Certs[0])
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(raw)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil {
		return err
	}
	return auth.VerifySignature(cert, content, sig)
}
