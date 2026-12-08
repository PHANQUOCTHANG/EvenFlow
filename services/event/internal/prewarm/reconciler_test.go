package prewarm_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/prewarm"
	"github.com/google/uuid"
)

type fakeK8sServer struct {
	mu      sync.Mutex
	minReps map[string]int32
	patches map[string]int
	failGet map[string]bool
	lastTok string
}

func newFakeK8sServer() *fakeK8sServer {
	return &fakeK8sServer{
		minReps: map[string]int32{
			"eventflow-gateway":     2,
			"eventflow-waitingroom": 2,
			"eventflow-ticketing":   2,
			"eventflow-ai-worker":   2,
			"eventflow-web":         2,
		},
		patches: make(map[string]int),
		failGet: make(map[string]bool),
	}
}

func (f *fakeK8sServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastTok = r.Header.Get("Authorization")

	// Path: /apis/autoscaling/v2/namespaces/{ns}/horizontalpodautoscalers/{name}
	const prefix = "/apis/autoscaling/v2/namespaces/eventflow/horizontalpodautoscalers/"
	if len(r.URL.Path) <= len(prefix) || r.URL.Path[:len(prefix)] != prefix {
		http.NotFound(w, r)
		return
	}
	name := r.URL.Path[len(prefix):]

	switch r.Method {
	case http.MethodGet:
		if f.failGet[name] {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		cur, ok := f.minReps[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"apiVersion": "autoscaling/v2",
			"kind":       "HorizontalPodAutoscaler",
			"metadata":   map[string]any{"name": name},
			"spec":       map[string]any{"minReplicas": cur},
		})
	case http.MethodPatch:
		var body struct {
			Spec struct {
				MinReplicas int32 `json:"minReplicas"`
			} `json:"spec"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.minReps[name] = body.Spec.MinReplicas
		f.patches[name]++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"spec": map[string]any{"minReplicas": body.Spec.MinReplicas},
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func TestReconcilerEndToEnd(t *testing.T) {
	var active bool
	eventSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/events/prewarm-schedule" {
			http.NotFound(w, r)
			return
		}
		var candidates []domain.PrewarmEventCandidate
		if active {
			candidates = append(candidates, domain.PrewarmEventCandidate{
				ID:          uuid.New(),
				Title:       "Peak Drop",
				Status:      domain.StatusScheduled,
				SaleStartAt: time.Now().UTC().Add(25 * time.Minute),
			})
		}
		plan := domain.BuildPrewarmPlan(time.Now().UTC(), 30*time.Minute, 15*time.Minute, candidates, nil)
		_ = json.NewEncoder(w).Encode(plan)
	}))
	defer eventSrv.Close()

	k8sFake := newFakeK8sServer()
	k8sSrv := httptest.NewServer(k8sFake)
	defer k8sSrv.Close()

	rec, err := prewarm.NewReconciler(prewarm.Config{
		EventServiceURL: eventSrv.URL,
		Namespace:       "eventflow",
		K8sBaseURL:      k8sSrv.URL,
		K8sBearerToken:  "test-sa-token",
	})
	if err != nil {
		t.Fatalf("NewReconciler: %v", err)
	}

	// 1. Khi T0 - 30m: scale toan bo 5 HPA len dinh va gui dung Bearer token.
	active = true
	rep1, err := rec.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile scale-up err: %v", err)
	}
	if !rep1.PrewarmActive || len(rep1.Results) != 5 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	for _, res := range rep1.Results {
		if res.Action != "patched" {
			t.Fatalf("expected patched for %s, got %s", res.Name, res.Action)
		}
	}
	if k8sFake.minReps["eventflow-gateway"] != 10 || k8sFake.minReps["eventflow-web"] != 6 {
		t.Fatalf("unexpected peak minReps: %+v", k8sFake.minReps)
	}
	if k8sFake.lastTok != "Bearer test-sa-token" {
		t.Fatalf("expected bearer token, got %q", k8sFake.lastTok)
	}

	// 2. Chay lan nua khi dang pre-warm -> idempotent (unchanged, khong PATCH thua).
	rep2, err := rec.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile idempotent err: %v", err)
	}
	for _, res := range rep2.Results {
		if res.Action != "unchanged" {
			t.Fatalf("expected unchanged for %s, got %s", res.Name, res.Action)
		}
	}
	if k8sFake.patches["eventflow-gateway"] != 1 {
		t.Fatalf("expected 1 total patch for gateway, got %d", k8sFake.patches["eventflow-gateway"])
	}

	// 3. Doi lich ra xa / het cua so hold -> ha ve baseline = 2 de HPA tu thu nho sau do.
	active = false
	rep3, err := rec.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile scale-down err: %v", err)
	}
	if rep3.PrewarmActive {
		t.Fatal("expected PrewarmActive=false")
	}
	for _, res := range rep3.Results {
		if res.Action != "patched" || res.DesiredMin != 2 {
			t.Fatalf("expected scale back to 2 for %s, got %+v", res.Name, res)
		}
	}
}

func TestReconcilerErrorsAndDryRun(t *testing.T) {
	eventSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plan := domain.BuildPrewarmPlan(time.Now().UTC(), 30*time.Minute, 15*time.Minute, []domain.PrewarmEventCandidate{
			{ID: uuid.New(), Title: "Show", Status: domain.StatusScheduled, SaleStartAt: time.Now().UTC().Add(10 * time.Minute)},
		}, nil)
		_ = json.NewEncoder(w).Encode(plan)
	}))
	defer eventSrv.Close()

	t.Run("dry-run khong PATCH len K8s", func(t *testing.T) {
		k8sFake := newFakeK8sServer()
		k8sSrv := httptest.NewServer(k8sFake)
		defer k8sSrv.Close()

		rec, err := prewarm.NewReconciler(prewarm.Config{
			EventServiceURL: eventSrv.URL,
			Namespace:       "eventflow",
			K8sBaseURL:      k8sSrv.URL,
			DryRun:          true,
		})
		if err != nil {
			t.Fatalf("NewReconciler: %v", err)
		}
		rep, err := rec.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("Reconcile dry-run: %v", err)
		}
		for _, res := range rep.Results {
			if res.Action != "dry_run" {
				t.Fatalf("expected dry_run, got %s", res.Action)
			}
		}
		if len(k8sFake.patches) != 0 {
			t.Fatalf("dry-run must not send PATCH, got %+v", k8sFake.patches)
		}
	})

	t.Run("loi mot HPA van xu ly cac HPA khac va bao loi tong hop", func(t *testing.T) {
		k8sFake := newFakeK8sServer()
		k8sFake.failGet["eventflow-gateway"] = true
		k8sSrv := httptest.NewServer(k8sFake)
		defer k8sSrv.Close()

		rec, err := prewarm.NewReconciler(prewarm.Config{
			EventServiceURL: eventSrv.URL,
			Namespace:       "eventflow",
			K8sBaseURL:      k8sSrv.URL,
		})
		if err != nil {
			t.Fatalf("NewReconciler: %v", err)
		}
		rep, err := rec.Reconcile(context.Background())
		if err == nil {
			t.Fatal("expected partial error when gateway HPA GET fails")
		}
		if len(rep.Results) != 4 {
			t.Fatalf("expected other 4 HPAs to still succeed, got %d", len(rep.Results))
		}
	})
}

func TestLoadInClusterK8sClient(t *testing.T) {
	dir := t.TempDir()
	tokFile := filepath.Join(dir, "token")
	caFile := filepath.Join(dir, "ca.crt")

	if err := os.WriteFile(tokFile, []byte("  sa-secret-jwt \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test-ca"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(caFile, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	tok, client, err := prewarm.LoadInClusterK8sClient(tokFile, caFile, 5*time.Second)
	if err != nil {
		t.Fatalf("LoadInClusterK8sClient: %v", err)
	}
	if tok != "sa-secret-jwt" || client == nil {
		t.Fatalf("unexpected token/client: %q %v", tok, client)
	}
}
