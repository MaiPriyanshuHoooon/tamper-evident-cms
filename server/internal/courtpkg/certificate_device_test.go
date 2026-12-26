package courtpkg_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

// FR-ITEM-04: each device field the BSA s.63 certificate asks for can be recorded at registration and is then
// on the certificate, in the line of the Schedule that asks for it, in Part A and in Part B.
func TestCertificate_EveryDeviceFieldHasASource_FR_ITEM_04(t *testing.T) {
	t.Parallel()
	device := map[string]any{"make": "Samsung", "model": "SM-A525F", "colour": "Awesome Violet",
		"serial_no": "R58N12ABCDE", "imei": "356938035643809", "uin": "UIN-7741", "uid": "UID-5582",
		"mac": "00:1A:2B:3C:4D:5E", "cloud_id": "account-9921"}
	var data map[string]any
	_, blocks := registered(t, caseA, func(_, item, d map[string]any) {
		for k, v := range device {
			item[k] = v
		}
		data = d
	})
	// The registration check accepts these keys, so the officer can record them.
	raw, err := json.Marshal(data["items"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cases.ParseItems(raw, audittest.Time.Add(time.Hour)); err != nil {
		t.Fatalf("registration refuses the device fields: %v", err)
	}
	cert := certificate(t, caseA, blocks)
	for _, part := range []string{"Part A, item M-1", "Part B, item M-1"} {
		sec := section(t, cert, part)
		for label, want := range map[string]string{
			"Make & Model":  "Samsung SM-A525F",
			"Color":         "Awesome Violet",
			"Serial Number": "R58N12ABCDE",
			"IMEI/UIN/UID/MAC/Cloud ID (as applicable)": "IMEI 356938035643809, UIN UIN-7741, UID UID-5582, " +
				"MAC 00:1A:2B:3C:4D:5E, Cloud ID account-9921",
		} {
			if got := value(t, sec, label); got != want {
				t.Errorf("%s: %s is %q, want %q", part, label, got, want)
			}
		}
	}
}
