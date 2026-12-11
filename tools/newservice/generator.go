// Package newservice sinh service Go theo layout hexagonal-lite chuan (EVF-8 / EV-108).
package newservice

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

var validNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// Options cau hinh sinh service moi.
type Options struct {
	Name       string
	Port       int
	OutDir     string
	LibsGoRel  string // mac dinh ../../libs/go
}

type tplData struct {
	Name      string
	Pascal    string
	Port      int
	LibsGoRel string
}

// Generate tao toan bo thu muc service theo layout hexagonal-lite.
func Generate(opts Options) error {
	if !validNameRe.MatchString(opts.Name) {
		return fmt.Errorf("ten service khong hop le %q (chi dung [a-z0-9-])", opts.Name)
	}
	if opts.Port <= 0 || opts.Port > 65535 {
		opts.Port = 8089
	}
	if opts.OutDir == "" {
		return fmt.Errorf("thieu OutDir")
	}
	if opts.LibsGoRel == "" {
		opts.LibsGoRel = "../../libs/go"
	}
	if _, err := os.Stat(opts.OutDir); err == nil {
		return fmt.Errorf("thu muc %s da ton tai", opts.OutDir)
	}

	data := tplData{
		Name:      opts.Name,
		Pascal:    toPascal(opts.Name),
		Port:      opts.Port,
		LibsGoRel: filepath.ToSlash(opts.LibsGoRel),
	}

	for relPath, rawTpl := range files {
		t, err := template.New(relPath).Parse(rawTpl)
		if err != nil {
			return fmt.Errorf("parse template %s: %w", relPath, err)
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return fmt.Errorf("render template %s: %w", relPath, err)
		}
		fullPath := filepath.Join(opts.OutDir, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(fullPath, buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func toPascal(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

var files = map[string]string{
	"go.mod": `module github.com/eventflow/eventflow/services/{{.Name}}

go 1.26.0

require github.com/eventflow/eventflow/libs/go v0.0.0

replace github.com/eventflow/eventflow/libs/go => {{.LibsGoRel}}
`,
	"cmd/server/main.go": `package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
	adapterHTTP "github.com/eventflow/eventflow/services/{{.Name}}/internal/adapter/http"
	"github.com/eventflow/eventflow/services/{{.Name}}/internal/app"
	"github.com/eventflow/eventflow/services/{{.Name}}/internal/config"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	repo := adapterHTTP.NewMemoryStore()
	uc := app.NewService(repo)
	handler := adapterHTTP.NewHandler(uc)

	mux := http.NewServeMux()
	httpx.Health(mux)
	handler.Routes(mux)

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := httpx.NewServer(cfg.HTTPAddr, httpx.Chain(mux, httpx.RequestID(), httpx.AccessLog(log), httpx.Recover(log)))
	log.Info("{{.Name}} dang lang nghe", "addr", cfg.HTTPAddr)
	if err := httpx.Run(sigCtx, srv, 10*time.Second); err != nil {
		log.Error("server dung", "err", err)
		os.Exit(1)
	}
}
`,
	"internal/config/config.go": `package config

import "os"

type Config struct {
	HTTPAddr string
}

func Load() Config {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":{{.Port}}"
	}
	return Config{HTTPAddr: addr}
}
`,
	"internal/config/config_test.go": `package config

import "testing"

func TestLoad_DefaultAddr(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	if got := Load().HTTPAddr; got != ":{{.Port}}" {
		t.Fatalf("got %q, want :{{.Port}}", got)
	}
}
`,
	"internal/domain/entity.go": `// Package domain chua nghiep vu thuan tuy cua service {{.Name}}.
// Khong import bat ky package ha tang nao.
package domain

import "errors"

var ErrInvalidName = errors.New("ten khong duoc de trong")

type Item struct {
	ID   string ` + "`json:\"id\"`" + `
	Name string ` + "`json:\"name\"`" + `
}

func NewItem(id, name string) (Item, error) {
	if name == "" {
		return Item{}, ErrInvalidName
	}
	return Item{ID: id, Name: name}, nil
}
`,
	"internal/domain/entity_test.go": `package domain

import "testing"

func TestNewItem(t *testing.T) {
	if _, err := NewItem("1", ""); err != ErrInvalidName {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
	item, err := NewItem("1", "ok")
	if err != nil || item.Name != "ok" {
		t.Fatalf("unexpected result: %+v, err=%v", item, err)
	}
}
`,
	"internal/port/repository.go": `package port

import (
	"context"

	"github.com/eventflow/eventflow/services/{{.Name}}/internal/domain"
)

type Repository interface {
	Save(ctx context.Context, item domain.Item) error
	Get(ctx context.Context, id string) (domain.Item, error)
}
`,
	"internal/app/service.go": `package app

import (
	"context"

	"github.com/eventflow/eventflow/services/{{.Name}}/internal/domain"
	"github.com/eventflow/eventflow/services/{{.Name}}/internal/port"
)

type Service struct {
	repo port.Repository
}

func NewService(repo port.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, id, name string) (domain.Item, error) {
	item, err := domain.NewItem(id, name)
	if err != nil {
		return domain.Item{}, err
	}
	if err := s.repo.Save(ctx, item); err != nil {
		return domain.Item{}, err
	}
	return item, nil
}
`,
	"internal/app/service_test.go": `package app

import (
	"context"
	"testing"

	"github.com/eventflow/eventflow/services/{{.Name}}/internal/domain"
)

type memRepo struct {
	items map[string]domain.Item
}

func (m *memRepo) Save(_ context.Context, it domain.Item) error {
	m.items[it.ID] = it
	return nil
}

func (m *memRepo) Get(_ context.Context, id string) (domain.Item, error) {
	return m.items[id], nil
}

func TestService_Create(t *testing.T) {
	svc := NewService(&memRepo{items: map[string]domain.Item{}})
	if _, err := svc.Create(context.Background(), "1", ""); err != domain.ErrInvalidName {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
	got, err := svc.Create(context.Background(), "1", "alpha")
	if err != nil || got.ID != "1" {
		t.Fatalf("unexpected: %+v, err=%v", got, err)
	}
}
`,
	"internal/adapter/http/handler.go": `package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/{{.Name}}/internal/app"
	"github.com/eventflow/eventflow/services/{{.Name}}/internal/domain"
)

type MemoryStore struct {
	mu    sync.RWMutex
	items map[string]domain.Item
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{items: make(map[string]domain.Item)}
}

func (m *MemoryStore) Save(_ context.Context, item domain.Item) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[item.ID] = item
	return nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (domain.Item, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.items[id], nil
}

type Handler struct {
	svc *app.Service
}

func NewHandler(svc *app.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/{{.Name}}/items", h.create)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string ` + "`json:\"id\"`" + `
		Name string ` + "`json:\"name\"`" + `
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "du lieu JSON khong hop le")
		return
	}
	out, err := h.svc.Create(r.Context(), req.ID, req.Name)
	if errors.Is(err, domain.ErrInvalidName) {
		httpx.WriteProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		httpx.WriteProblem(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(out)
}
`,
	"internal/adapter/http/handler_test.go": `package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eventflow/eventflow/services/{{.Name}}/internal/app"
)

func TestHandler_Create(t *testing.T) {
	h := NewHandler(app.NewService(NewMemoryStore()))
	mux := http.NewServeMux()
	h.Routes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/{{.Name}}/items", bytes.NewBufferString(` + "`" + `{"id":"1","name":"demo"}` + "`" + `)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201", rec.Code)
	}
}
`,
	"test/integration/smoke_test.go": `package integration

import "testing"

func TestPlaceholder(t *testing.T) {
	if testing.Short() {
		t.Skip("bo qua integration trong -short")
	}
}
`,
}
