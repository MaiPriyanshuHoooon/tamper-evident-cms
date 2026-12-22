package dblog_test

// The one structure cms_app makes (SDS §6): the three temporary tables of the
// check on opening a case, in exactly the form the program writes them.

import (
	"strconv"
	"testing"
)

func TestLiveAlert_OnlyTheExactTemporaryTables_FR_ALR_02(t *testing.T) {
	t.Parallel()
	const create = "CREATE TEMPORARY TABLE "
	like := func(table string) string { return " (LIKE public." + table + " INCLUDING ALL) ON COMMIT DROP" }
	quiet := []string{
		create + "cases" + like("cases"),
		create + "case_files" + like("case_files"),
		create + "items" + like("items"),
	}
	alerted := []string{
		create + "users" + like("users"),
		create + "item_secrets" + like("item_secrets"),
		create + "x" + like("cases"),
		create + "cases" + like("items"),
		create + "cases (LIKE public.cases INCLUDING ALL)",
		create + "cases (LIKE public.cases) ON COMMIT DROP",
		create + "cases (LIKE public.cases INCLUDING ALL, x int) ON COMMIT DROP",
		create + "cases (case_ref text) ON COMMIT DROP",
		create + "IF NOT EXISTS cases" + like("cases"),
		create + "cases ON COMMIT DROP AS SELECT * FROM public.cases",
		"CREATE TEMP TABLE cases" + like("cases"),
		"CREATE TABLE cases_copy (LIKE public.cases INCLUDING ALL)",
		create + "cases" + like("cases") + "; DROP TABLE public.cases",
		"DROP TABLE cases",
	}
	dir := t.TempDir()
	s := newSite(t, dir)
	for i, command := range append(append([]string{}, quiet...), alerted...) {
		appendLog(t, dir, day1, record("cms_app", "[local]", "t."+strconv.Itoa(i), 1, command))
	}
	s.forward()
	got := s.commandAlerts()
	if len(got) != len(alerted) {
		t.Fatalf("%d command alerts, want one for each of the %d other forms: %+v", len(got), len(alerted), got)
	}
}
