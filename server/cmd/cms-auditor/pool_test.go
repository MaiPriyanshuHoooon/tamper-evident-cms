package main

// The Auditor server too holds a limited number of database connections: anyone can call the officers' address
// (M7 security audit, A2).

import "testing"

func TestOpenPool_LimitsOpenConnections(t *testing.T) {
	for _, limit := range []int{auditorConns, mainConns} {
		conn, err := openPool("postgres://nobody@127.0.0.1:1/none", limit)
		if err != nil {
			t.Fatal(err)
		}
		if got := conn.Stats().MaxOpenConnections; got != limit || got < 1 || got > 40 {
			t.Fatalf("limit %d, want %d", got, limit)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
