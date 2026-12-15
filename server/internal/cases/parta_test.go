package cases_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
)

func partAItem(mark, typ string) cases.Item { return cases.Item{Mark: mark, Type: typ} }

func partADoc(kind, mark string) cases.Document { return cases.Document{Kind: kind, Mark: mark} }

func TestMissingPartA_FlagsDigitalFilesWithoutPartA_FR_CRT_03(t *testing.T) {
	got := cases.MissingPartA([]cases.Item{partAItem("A1", "digital_files")}, nil)
	if !reflect.DeepEqual(got, []string{"A1"}) {
		t.Fatalf("got %v, want [A1]", got)
	}
}

func TestMissingPartA_NotFlaggedWhenPartAPresent_FR_CRT_03(t *testing.T) {
	got := cases.MissingPartA(
		[]cases.Item{partAItem("A1", "digital_files")},
		[]cases.Document{partADoc("source_part_a", "A1")})
	if len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestMissingPartA_PartAForAnotherMarkDoesNotCount_FR_CRT_03(t *testing.T) {
	got := cases.MissingPartA(
		[]cases.Item{partAItem("A1", "digital_files"), partAItem("A2", "digital_files")},
		[]cases.Document{partADoc("source_part_a", "A2")})
	if !reflect.DeepEqual(got, []string{"A1"}) {
		t.Fatalf("got %v, want [A1]", got)
	}
}

func TestMissingPartA_OtherDocumentKindDoesNotCount_FR_CRT_03(t *testing.T) {
	got := cases.MissingPartA(
		[]cases.Item{partAItem("A1", "digital_files")},
		[]cases.Document{partADoc("other", "A1")})
	if !reflect.DeepEqual(got, []string{"A1"}) {
		t.Fatalf("got %v, want [A1]", got)
	}
}

func TestMissingPartA_OtherTypesNeverFlagged_FR_CRT_03(t *testing.T) {
	for _, typ := range []string{"mobile", "computer", "storage_media", "cctv", "drone", "sim", "online_account"} {
		if got := cases.MissingPartA([]cases.Item{partAItem("A1", typ)}, nil); len(got) != 0 {
			t.Errorf("type %s flagged: %v", typ, got)
		}
	}
}

func TestMissingPartA_SeveralItemsSorted_FR_CRT_03(t *testing.T) {
	items := []cases.Item{
		partAItem("C3", "digital_files"), partAItem("M1", "mobile"),
		partAItem("A1", "digital_files"), partAItem("B2", "digital_files"),
	}
	got := cases.MissingPartA(items, []cases.Document{partADoc("source_part_a", "B2")})
	if !reflect.DeepEqual(got, []string{"A1", "C3"}) {
		t.Fatalf("got %v, want [A1 C3]", got)
	}
}

func TestMissingPartA_EmptyInputs_FR_CRT_03(t *testing.T) {
	if got := cases.MissingPartA(nil, nil); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
	if got := cases.MissingPartA(nil, []cases.Document{partADoc("source_part_a", "A1")}); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestCheckDocumentMarks_AcceptsKnownAndEmptyMarks_FR_CRT_03(t *testing.T) {
	items := []cases.Item{partAItem("A1", "digital_files"), partAItem("M-2", "mobile")}
	docs := []cases.Document{partADoc("source_part_a", "A1"), partADoc("other", ""), partADoc("other", "M-2")}
	if err := cases.CheckDocumentMarks(items, docs); err != nil {
		t.Fatal(err)
	}
	if err := cases.CheckDocumentMarks(nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDocumentMarks_RefusesUnknownMark_FR_CRT_03(t *testing.T) {
	items := []cases.Item{partAItem("A1", "digital_files")}
	docs := []cases.Document{partADoc("other", "A1"), partADoc("source_part_a", "Z9")}
	err := cases.CheckDocumentMarks(items, docs)
	if !errors.Is(err, cases.ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if !strings.Contains(err.Error(), "documents[1]") || !strings.Contains(err.Error(), "Z9") {
		t.Fatalf("message must name documents[1] and Z9: %v", err)
	}
}

func TestCheckDocumentMarks_RefusesMarkDifferingOnlyInCase_FR_CRT_03(t *testing.T) {
	err := cases.CheckDocumentMarks(
		[]cases.Item{partAItem("A1", "digital_files")},
		[]cases.Document{partADoc("source_part_a", "a1")})
	if !errors.Is(err, cases.ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}
