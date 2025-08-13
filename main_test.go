package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	tmpfile := filepath.Join(os.TempDir(), fmt.Sprintf("tt_test_%d.db", os.Getpid()))
	db, err := sql.Open("sqlite3", tmpfile)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	cleanup := func() { db.Close(); os.Remove(tmpfile) }
	return db, cleanup
}

func TestCmdStartAndStop(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	// Start a timer
	err := cmdStart(db, []string{"testalias", "desc"})
	if err != nil {
		t.Fatalf("cmdStart failed: %v", err)
	}
	// Stop the timer
	err = cmdStop(db, []string{})
	if err != nil {
		t.Fatalf("cmdStop failed: %v", err)
	}
}

func TestCmdCancel(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_ = cmdStart(db, []string{"testalias"})
	err := cmdCancel(db, []string{})
	if err != nil {
		t.Fatalf("cmdCancel failed: %v", err)
	}
}

func TestCmdLog(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	err := cmdLog(db, []string{"testalias", "09:00", "10:00", "desc"})
	if err != nil {
		t.Fatalf("cmdLog failed: %v", err)
	}
}

func TestCmdList(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_ = cmdLog(db, []string{"testalias", "09:00", "10:00", "desc"})
	err := cmdList(db, []string{})
	if err != nil {
		t.Fatalf("cmdList failed: %v", err)
	}
}

func TestCmdEdit(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_ = cmdLog(db, []string{"testalias", "09:00", "10:00", "desc"})
	// Edit entry 1
	err := cmdEdit(db, []string{"1", "--desc", "newdesc"})
	if err != nil {
		t.Fatalf("cmdEdit failed: %v", err)
	}
}

func TestCmdAliasAndAliases(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	err := cmdAlias(db, []string{"a", "aliasname"})
	if err != nil {
		t.Fatalf("cmdAlias failed: %v", err)
	}
	err = cmdAliases(db)
	if err != nil {
		t.Fatalf("cmdAliases failed: %v", err)
	}
}

func TestCmdStatus(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_ = cmdStart(db, []string{"testalias"})
	err := cmdStatus(db, []string{})
	if err != nil {
		t.Fatalf("cmdStatus failed: %v", err)
	}
}

func TestCmdReport(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_ = cmdLog(db, []string{"testalias", "09:00", "10:00", "desc"})
	err := cmdReport(db, []string{"today"})
	if err != nil {
		t.Fatalf("cmdReport failed: %v", err)
	}
}
