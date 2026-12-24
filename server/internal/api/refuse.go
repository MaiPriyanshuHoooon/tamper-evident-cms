package api

// Every refusal of the case endpoints: a fixed code in the header Cms-Error and plain words as text. Nothing
// from inside the server is sent.

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type refusal struct {
	status      int
	code, words string
}

func (e refusal) Error() string { return "api: refused: " + e.code }

var (
	badRequest     = refusal{http.StatusBadRequest, "bad_request", "The server could not read the request."}
	badType        = refusal{http.StatusUnsupportedMediaType, "bad_request", "The server could not read the request."}
	tooLarge       = refusal{http.StatusRequestEntityTooLarge, "too_large", "What was sent is too large."}
	notAllowed     = refusal{http.StatusForbidden, "not_allowed", "You may not take this action."}
	notFound       = refusal{http.StatusNotFound, "not_found", "There is no such record for you."}
	notPrepared    = refusal{http.StatusNotFound, "not_prepared", "This action is no longer waiting. Start it again."}
	tooManyWaiting = refusal{http.StatusTooManyRequests, "too_many", "Too many actions are waiting for your signature. Try again in a few minutes."}
	outOfOrder     = refusal{http.StatusConflict, "out_of_order", "The case is not in a state for this action. Open the page again."}
	caseOnHold     = refusal{http.StatusConflict, "held", "The case is on hold. No action can be taken on it."}
	inMaintenance  = refusal{http.StatusConflict, "maintenance", "A maintenance window is open. No action can be saved until it ends."}
	caseExists     = refusal{http.StatusConflict, "case_exists", "A case with this reference is already registered."}
	signerChanged  = refusal{http.StatusConflict, "signer_changed", "An officer named in this action no longer has that role or an active account. Start it again."}
	userRules      = refusal{http.StatusUnprocessableEntity, "user_rules", "The rules for changing users do not allow this."}
	fileNoIssuer   = refusal{http.StatusUnprocessableEntity, "certificate_chain", "The certificate file does not lead to an installed root. Choose a file that holds the officer's certificate and the certificate of the authority that issued it."}
	useReveal      = refusal{http.StatusConflict, "use_reveal", "A lock PIN is revealed from its own button."}
	unknownName    = refusal{http.StatusUnprocessableEntity, "unknown_action", "The server does not know this action."}
	notYourFile    = refusal{http.StatusUnprocessableEntity, "file", "A file named here is not one you uploaded. Upload it again."}
	wrongPrint     = refusal{http.StatusUnprocessableEntity, "fingerprint", "The file arrived changed: its fingerprint is not the one your computer made. Upload it again."}
	fileType       = refusal{http.StatusUnsupportedMediaType, "file_type", "Only PDF, JPEG, PNG and raw image files are taken."}
	fileHeld       = refusal{http.StatusConflict, "file_stored", "The server holds a different record of this file and cannot take it. Tell your administrator."}
	tooManyDrafts  = refusal{http.StatusTooManyRequests, "too_many", "Too many cases are waiting as drafts. Register one of them first."}
	checkFailed    = refusal{http.StatusConflict, "check_failed", "This case did not pass its check, so nothing is shown or released. The refusal has been recorded. Tell the Lab Manager."}
	noAuditor      = refusal{http.StatusConflict, "no_auditor", "The Auditor server cannot be reached, so a report cannot be released or downloaded and a court package cannot be made. Try again later."}
	awaitingRecord = refusal{http.StatusConflict, "awaiting_auditor", "A record of this case has not reached the Auditor server yet. Try again in a few minutes."}
	caseChanged    = refusal{http.StatusConflict, "case_changed", "A record was added while the case was being checked. Open the page again."}
	notReleased    = refusal{http.StatusConflict, "not_released", "The reports of this case are not released, so no court package or certificate can be made."}
	notChecked     = refusal{http.StatusConflict, "not_checked", "The Auditor server has not yet checked the newest record of this case. A check has been asked for. Try again in a few minutes."}
	invalidData    = refusal{http.StatusUnprocessableEntity, "invalid", "Something in the record is missing or not in the expected form."}
	mismatch       = refusal{http.StatusUnprocessableEntity, "mismatch", "The evidence does not match what was registered. Do not sign. Tell the Lab Manager."}
	badSignature   = refusal{http.StatusUnprocessableEntity, "signature", "The signature was not accepted. Sign with your own registered DSC."}
	noIssuer       = refusal{http.StatusUnprocessableEntity, "signature", "The signature was not accepted: your certificate does not lead to an installed root. " + auth.NoIssuerWords}
	listUnreadable = refusal{http.StatusUnprocessableEntity, "list_unreadable", "This file is not a list of cancelled certificates that the system can use."}
	listIssuer     = refusal{http.StatusUnprocessableEntity, "list_issuer", "The list is not signed by the authority whose certificate was given, or the system does not trust that authority."}
	listOld        = refusal{http.StatusUnprocessableEntity, "list_old", "The list is not newer than the one the system already has."}
	listDates      = refusal{http.StatusUnprocessableEntity, "list_dates", "The dates of the list are not right: it is issued in the future, or its next update has passed."}
	listLimited    = refusal{http.StatusUnprocessableEntity, "list_limited", "The list covers only some of the certificates of the authority, so it cannot be used. Get the full list of the authority."}
	listPart       = refusal{http.StatusUnprocessableEntity, "list_part", "The list may be only one part of the list of the authority: it is for another distribution point than the list the system has. Get the full list of the authority."}
	needsManager   = refusal{http.StatusConflict, "needs_lab_manager", "This list has the Super Admin's signature. A Lab Manager must confirm it."}
	filesErased    = refusal{http.StatusConflict, "out_of_order", "The files of this case are ordered to be erased, so there is no file to give. The record of the case stays."}
	noList         = refusal{http.StatusUnprocessableEntity, "revocation_list", "The list of cancelled certificates is out of date, so nobody can sign. Tell your administrator."}
)

// refusals maps the errors of the case packages to a refusal. The first that matches counts, so a signature
// that is not accepted is named before the wider refusal that wraps it.
var refusals = []struct {
	err error
	as  refusal
}{
	{workflow.ErrCheckFailed, checkFailed},
	{workflow.ErrHeld, caseOnHold},
	{workflow.ErrWindow, inMaintenance},
	{workflow.ErrNoAuditor, noAuditor},
	{workflow.ErrAwaitingReceipt, awaitingRecord},
	{workflow.ErrCaseChanged, caseChanged},
	{workflow.ErrErased, filesErased},
	{workflow.ErrOutOfOrder, outOfOrder},
	{workflow.ErrStale, outOfOrder},
	{ledger.ErrIDUsed, notPrepared},
	{ledger.ErrTooLarge, tooLarge},
	{auth.ErrNoCurrentList, noList},
	{auth.ErrListLimited, listLimited}, // before ErrListUnreadable, which wraps it
	{auth.ErrListPart, listPart},
	{auth.ErrListUnreadable, listUnreadable},
	{auth.ErrListIssuer, listIssuer},
	{auth.ErrListOld, listOld},
	{auth.ErrListDates, listDates},
	{users.ErrRefused, userRules}, // before ErrSigner, which it may wrap; signatures are judged before the rules
	{auth.ErrSigner, badSignature},
	{workflow.ErrWrongKind, badSignature},
	{workflow.ErrRole, notAllowed},
	{workflow.ErrNotAssigned, notAllowed},
	{workflow.ErrNotIO, notAllowed},
	{workflow.ErrSelfReview, notAllowed},
	{workflow.ErrUnknownAction, unknownName},
	{workflow.ErrNotBuilt, unknownName},
	{workflow.ErrMismatch, mismatch},
	{workflow.ErrInvalid, invalidData},
	{workflow.ErrUnknownItem, invalidData},
	{cases.ErrInvalid, invalidData},
	{cases.ErrRefused, invalidData},
}

// refuse answers with the refusal that err stands for. An error that is none of them is a fault of the server:
// its cause goes to the log only.
func refuse(w http.ResponseWriter, err error) {
	var r refusal
	if !errors.As(err, &r) {
		found := false
		for _, m := range refusals {
			if errors.Is(err, m.err) {
				r, found = m.as, true
				break
			}
		}
		if !found {
			fail(w, "request", err)
			return
		}
	}
	w.Header().Set("Cms-Error", r.code)
	http.Error(w, r.words, r.status)
}

// utf8NoNUL reports whether the database can hold s as text.
func utf8NoNUL(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }
