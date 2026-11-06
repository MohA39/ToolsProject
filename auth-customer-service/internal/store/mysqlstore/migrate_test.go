package mysqlstore

import (
	"strings"
	"testing"
)

func TestSplitStatementsOnEmbeddedSchema(t *testing.T) {
	raw, err := migrationFiles.ReadFile("migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	stmts := splitStatements(string(raw))
	if len(stmts) != 3 {
		t.Fatalf("got %d statements, want 3 (users, orders, order_status_history)", len(stmts))
	}
	for i, table := range []string{"users", "orders", "order_status_history"} {
		if !strings.HasPrefix(stmts[i], "CREATE TABLE IF NOT EXISTS "+table+" ") {
			t.Errorf("statement %d should create %s, starts with %q", i, table, stmts[i][:40])
		}
		if strings.Contains(stmts[i], "--") {
			t.Errorf("statement %d still contains a comment", i)
		}
	}
}

func TestSplitStatementsIgnoresCommentsAndBlanks(t *testing.T) {
	got := splitStatements("-- header; with semicolon\n\nSELECT 1;\n  -- mid\nSELECT 2;\n;\n")
	if len(got) != 2 || got[0] != "SELECT 1" || got[1] != "SELECT 2" {
		t.Errorf("got %q", got)
	}
}

// The schema is shared with the courier/admin service, so the columns the SQL in
// queries.go relies on must exist in the migration under exactly these names.
func TestMigrationHasTheColumnsTheQueriesUse(t *testing.T) {
	raw, err := migrationFiles.ReadFile("migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	schema := string(raw)
	for _, col := range []string{
		"password_hash VARCHAR(255) NULL", // the team's demo users have no password
		"is_active BOOLEAN",
		"previous_status ENUM",
		"assignment_status ENUM",
	} {
		if !strings.Contains(schema, col) {
			t.Errorf("migration is missing %q", col)
		}
	}
	if strings.Contains(schema, "old_status") {
		t.Error("the history column is previous_status, not old_status")
	}
	if !strings.Contains(qInsertHistory, "previous_status") || !strings.Contains(qUserByEmail, "is_active") {
		t.Error("queries.go no longer matches the shared schema")
	}
}
