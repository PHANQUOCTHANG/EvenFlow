package newservice

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/eventflow/eventflow/tools/archlint"
)

func TestGenerate_CreatesBuildableArchCleanService(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "services", "billing")
	absLibs, err := filepath.Abs(filepath.Join("..", "..", "libs", "go"))
	if err != nil {
		t.Fatal(err)
	}

	err = Generate(Options{
		Name:      "billing",
		Port:      8099,
		OutDir:    outDir,
		LibsGoRel: absLibs,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	required := []string{
		"go.mod",
		"cmd/server/main.go",
		"internal/config/config.go",
		"internal/domain/entity.go",
		"internal/port/repository.go",
		"internal/app/service.go",
		"internal/adapter/http/handler.go",
		"test/integration/smoke_test.go",
	}
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing generated file %s: %v", rel, err)
		}
	}

	violations, err := archlint.CheckServices(root)
	if err != nil {
		t.Fatalf("archlint: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("generated service has archlint violations: %v", violations)
	}

	for _, args := range [][]string{
		{"vet", "./..."},
		{"test", "-short", "./..."},
	} {
		cmd := exec.Command("go", args...)
		cmd.Dir = outDir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated service `go %v` failed: %v\n%s", args, err, string(out))
		}
	}
}

func TestGenerate_RejectsBadName(t *testing.T) {
	if err := Generate(Options{Name: "Bad_Name", OutDir: t.TempDir()}); err == nil {
		t.Fatal("expected error on invalid name")
	}
}
