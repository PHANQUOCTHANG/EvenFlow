// Package archlint kiem tra quy tac phu thuoc kien truc hexagonal-lite (EVF-8 / EV-108):
//
//   - domain KHONG import adapter, app, port, config hay bat ky package ha tang nao.
//   - port KHONG import adapter, app hay driver DB/MQ/HTTP.
//   - app KHONG import adapter hay driver DB/MQ/HTTP (di qua port).
package archlint

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Violation mo ta mot loi vi pham ranh gioi phu thuoc.
type Violation struct {
	File   string
	Layer  string
	Import string
	Reason string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s [%s] imports %q: %s", v.File, v.Layer, v.Import, v.Reason)
}

var forbiddenInfraExact = map[string]bool{
	"database/sql": true,
	"net/http":     true,
	"net/smtp":     true,
}

var forbiddenInfraPrefixes = []string{
	"github.com/jackc/pgx",
	"github.com/redis/",
	"github.com/rabbitmq/",
	"github.com/lib/pq",
	"github.com/eventflow/eventflow/libs/go/httpx",
	"github.com/eventflow/eventflow/libs/go/mq",
	"github.com/eventflow/eventflow/libs/go/redisx",
	"github.com/eventflow/eventflow/libs/go/idem",
	"github.com/eventflow/eventflow/libs/go/otelx",
}

// No ky thuat cu truoc khi co archlint (khong them file moi vao day).
var legacyAppAllowlist = map[string]bool{
	"services/identity/internal/app/forgot_password.go": true,
	"services/identity/internal/app/register.go":        true,
	"services/identity/internal/app/vneid.go":           true,
}

// CheckServices quet tat ca service Go duoi `<root>/services`.
func CheckServices(root string) ([]Violation, error) {
	servicesDir := filepath.Join(root, "services")
	entries, err := os.ReadDir(servicesDir)
	if err != nil {
		return nil, fmt.Errorf("doc thu muc services %s: %w", servicesDir, err)
	}
	var all []Violation
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		v, err := CheckServiceDir(root, filepath.Join(servicesDir, e.Name()))
		if err != nil {
			return nil, err
		}
		all = append(all, v...)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].File != all[j].File {
			return all[i].File < all[j].File
		}
		return all[i].Import < all[j].Import
	})
	return all, nil
}

// CheckServiceDir kiem tra mot service Go don le.
func CheckServiceDir(root, serviceDir string) ([]Violation, error) {
	if _, err := os.Stat(filepath.Join(serviceDir, "go.mod")); err != nil {
		// Bo qua service khong phai Go (vi du ai-worker Python).
		return nil, nil
	}
	internalDir := filepath.Join(serviceDir, "internal")
	if _, err := os.Stat(internalDir); err != nil {
		return nil, nil
	}

	var violations []Violation
	fset := token.NewFileSet()
	err := filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		relFromRoot, err := filepath.Rel(root, path)
		if err != nil {
			relFromRoot = path
		}
		relSlash := filepath.ToSlash(relFromRoot)

		layer := detectLayer(path, internalDir)
		if layer == "" {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", relSlash, err)
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if reason := checkImport(layer, imp, relSlash); reason != "" {
				violations = append(violations, Violation{
					File:   relSlash,
					Layer:  layer,
					Import: imp,
					Reason: reason,
				})
			}
		}
		return nil
	})
	return violations, err
}

func detectLayer(path, internalDir string) string {
	rel, err := filepath.Rel(internalDir, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) == 0 {
		return ""
	}
	switch parts[0] {
	case "domain", "port", "app":
		return parts[0]
	default:
		return ""
	}
}

func checkImport(layer, imp, relSlash string) string {
	infra := isInfraImport(imp)
	switch layer {
	case "domain":
		if strings.Contains(imp, "/internal/adapter") ||
			strings.Contains(imp, "/internal/app") ||
			strings.Contains(imp, "/internal/port") ||
			strings.Contains(imp, "/internal/config") ||
			strings.Contains(imp, "/internal/worker") {
			return "domain khong duoc import tang ngoai/ha tang"
		}
		if infra {
			return "domain khong duoc import package ha tang (" + imp + ")"
		}
	case "port":
		if strings.Contains(imp, "/internal/adapter") || strings.Contains(imp, "/internal/app") {
			return "port khong duoc import adapter hoac app"
		}
		if infra {
			return "port khong duoc import package cong nghe cu the"
		}
	case "app":
		if legacyAppAllowlist[relSlash] {
			return ""
		}
		if strings.Contains(imp, "/internal/adapter") {
			return "app chi giao tiep qua port, khong import truc tiep adapter"
		}
		if infra {
			return "app khong duoc import driver/HTTP ha tang (" + imp + ")"
		}
	}
	return ""
}

func isInfraImport(imp string) bool {
	if forbiddenInfraExact[imp] {
		return true
	}
	for _, prefix := range forbiddenInfraPrefixes {
		if strings.HasPrefix(imp, prefix) {
			return true
		}
	}
	return false
}
