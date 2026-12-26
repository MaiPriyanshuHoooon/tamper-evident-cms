package main_test

// Finding E2 of the security audit of the whole system: cms-server does not start when the database holds what
// could undo the add-only protection.

import "testing"

func TestStart_RefusesADatabaseWithAFunctionThatIsNotOfTheRelease_FR_LED_03(t *testing.T) {
	s := newSite(t)
	if _, err := s.super.Exec(`CREATE FUNCTION public.repair() RETURNS void LANGUAGE sql SECURITY DEFINER AS 'SELECT 1'`); err != nil {
		t.Fatal(err)
	}
	refusesToStart(t, s, "add-only", "repair()")
}
