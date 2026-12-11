package archlint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckServiceDir_DetectsDomainInfraImport(t *testing.T) {
	root := t.TempDir()
	svcDir := filepath.Join(root, "services", "badsvc")
	writeTestFile(t, filepath.Join(svcDir, "go.mod"), "module example.com/badsvc\ngo 1.26.0\n")
	writeTestFile(t, filepath.Join(svcDir, "internal", "domain", "bad.go"), `package domain

import (
	"database/sql"
	"net/http"
)

var _ = sql.ErrNoRows
var _ = http.StatusOK
`)

	violations, err := CheckServices(root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(violations) != 2 {
		t.Fatalf("got %d violations %v, want 2 (database/sql + net/http)", len(violations), violations)
	}
}

func TestCheckServiceDir_DetectsAppAdapterImport(t *testing.T) {
	root := t.TempDir()
	svcDir := filepath.Join(root, "services", "badapp")
	writeTestFile(t, filepath.Join(svcDir, "go.mod"), "module example.com/badapp\ngo 1.26.0\n")
	writeTestFile(t, filepath.Join(svcDir, "internal", "app", "uc.go"), `package app

import _ "github.com/eventflow/eventflow/services/badapp/internal/adapter/postgres"
`)

	violations, err := CheckServices(root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(violations) != 1 {
		t.Fatalf("got %d violations %v, want 1", len(violations), violations)
	}
}

func TestCheckServices_RepoClean(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	violations, err := CheckServices(repoRoot)
	if err != nil {
		t.Fatalf("CheckServices(repoRoot): %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("repo has architecture violations:\n%v", violations)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
