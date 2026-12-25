package api_test

// M2 audit S9: the content that a confirmation signs holds the user ID, on the main server's screen.

import (
	"encoding/json"
	"testing"
)

func TestUserChange_TheConfirmationNamesTheUserID_FR_ADM_04(t *testing.T) {
	w := newWorld(t)
	proposal := w.userBlock("user.proposed", uSA, w.userRecord(uIO2))
	p := w.prepareUser(uLM, map[string]any{"action": "user.confirmed", "proposal": proposal})
	var content struct {
		Data struct {
			UserID string `json:"user_id"`
		}
	}
	if err := json.Unmarshal(p.Content, &content); err != nil {
		t.Fatal(err)
	}
	if content.Data.UserID != uIO2 {
		t.Errorf("the confirmation shows the user ID %q, want %q: %s", content.Data.UserID, uIO2, p.Content)
	}
	w.json(w.userCommit(uLM, p, uLM), &struct{}{}, "commit the confirmation")
}
