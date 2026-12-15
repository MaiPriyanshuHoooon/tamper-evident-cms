package cases

import (
	"fmt"
	"sort"
)

// MissingPartA returns the sorted marks of digital_files items that have no
// source_part_a document with the same mark (FR-CRT-03).
func MissingPartA(items []Item, docs []Document) []string {
	have := map[string]bool{}
	for _, d := range docs {
		if d.Kind == "source_part_a" {
			have[d.Mark] = true
		}
	}
	var missing []string
	for _, it := range items {
		if it.Type == "digital_files" && !have[it.Mark] {
			missing = append(missing, it.Mark)
		}
	}
	sort.Strings(missing)
	return missing
}

// CheckDocumentMarks refuses a document whose non-empty mark is not exactly an item mark.
func CheckDocumentMarks(items []Item, docs []Document) error {
	known := map[string]bool{}
	for _, it := range items {
		known[it.Mark] = true
	}
	for i, d := range docs {
		if d.Mark != "" && !known[d.Mark] {
			return invalid(fmt.Sprintf("documents[%d]", i), "mark %q matches no item", d.Mark)
		}
	}
	return nil
}
