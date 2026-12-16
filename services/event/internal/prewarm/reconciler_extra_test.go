package prewarm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/prewarm"
)

func planServer(t *testing.T, targets map[string]int32, gotQuery *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotQuery != nil {
			*gotQuery = r.URL.Path + "?" + r.URL.RawQuery
		}
		plan := domain.PrewarmPlan{PrewarmActive: true, Targets: map[string]domain.PrewarmTargetPlan{}}
		for name, min := range targets {
			plan.Targets[name] = domain.PrewarmTargetPlan{Name: name, DesiredMinReplicas: min}
		}
		_ = json.NewEncoder(w).Encode(plan)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// k8sStub tra HPA theo ban do minReplicas (nil = bo truong spec.minReplicas) va ghi lai PATCH.
type k8sStub struct {
	mu       sync.Mutex
	mins     map[string]*int32
	getCode  map[string]int
	getBody  map[string]string
	patchErr bool
	patched  map[string]int32
	auth     string
	ctype    string
}

func newK8sStub(t *testing.T) (*k8sStub, *httptest.Server) {
	t.Helper()
	k := &k8sStub{mins: map[string]*int32{}, getCode: map[string]int{}, getBody: map[string]string{}, patched: map[string]int32{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.auth = r.Header.Get("Authorization")
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		switch r.Method {
		case http.MethodGet:
			if code := k.getCode[name]; code != 0 {
				http.Error(w, "nope", code)
				return
			}
			if body, ok := k.getBody[name]; ok {
				_, _ = w.Write([]byte(body))
				return
			}
			spec := map[string]any{}
			if m := k.mins[name]; m != nil {
				spec["minReplicas"] = *m
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"spec": spec})
		case http.MethodPatch:
			if k.patchErr {
				http.Error(w, "conflict", http.StatusConflict)
				return
			}
			k.ctype = r.Header.Get("Content-Type")
			var b struct {
				Spec struct {
					MinReplicas int32 `json:"minReplicas"`
				} `json:"spec"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			k.patched[name] = b.Spec.MinReplicas
		}
	}))
	t.Cleanup(srv.Close)
	return k, srv
}

func i32(v int32) *int32 { return &v }

func TestNewReconciler_KiemTraCauHinh(t *testing.T) {
	if _, err := prewarm.NewReconciler(prewarm.Config{K8sBaseURL: "http://k"}); err == nil {
		t.Error("thieu EventServiceURL phai loi")
	}
	if _, err := prewarm.NewReconciler(prewarm.Config{EventServiceURL: "http://e"}); err == nil {
		t.Error("thieu K8sBaseURL khi khong dry-run phai loi")
	}
	// Dry-run khong can K8s; cac gia tri mac dinh duoc dien (Lead<=0, Hold<0, namespace rong).
	var q string
	srv := planServer(t, map[string]int32{"hpa-a": 3}, &q)
	r, err := prewarm.NewReconciler(prewarm.Config{EventServiceURL: srv.URL + "/", DryRun: true, Lead: 0, Hold: -time.Second})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := r.Reconcile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantQ := "/internal/v1/events/prewarm-schedule?lead_seconds=" + itoa(int64(domain.DefaultPrewarmLead.Seconds())) +
		"&hold_seconds=" + itoa(int64(domain.DefaultPrewarmHold.Seconds()))
	if q != wantQ {
		t.Fatalf("query = %q, muon %q", q, wantQ)
	}
	if !rep.PrewarmActive || len(rep.Results) != 1 || rep.Results[0].Action != "dry_run" || rep.Results[0].DesiredMin != 3 {
		t.Fatalf("report dry-run: %+v", rep)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestReconcile_LoiEventSvc(t *testing.T) {
	ctx := context.Background()
	cases := map[string]http.HandlerFunc{
		"HTTP 503":  func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) },
		"JSON hong": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{khong phai json")) },
	}
	for name, h := range cases {
		srv := httptest.NewServer(h)
		r, _ := prewarm.NewReconciler(prewarm.Config{EventServiceURL: srv.URL, DryRun: true})
		if _, err := r.Reconcile(ctx); err == nil {
			t.Errorf("%s: phai loi", name)
		} else if name == "HTTP 503" && !strings.Contains(err.Error(), "503") {
			t.Errorf("%s: loi phai neu ma HTTP: %v", name, err)
		}
		srv.Close()
	}
	// Khong ket noi duoc.
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	r, _ := prewarm.NewReconciler(prewarm.Config{EventServiceURL: url, DryRun: true})
	if _, err := r.Reconcile(ctx); err == nil {
		t.Error("mat ket noi phai loi")
	}
	// URL khong hop le (ky tu dieu khien) -> khong tao duoc request.
	r, _ = prewarm.NewReconciler(prewarm.Config{EventServiceURL: "http://a\x7fb", DryRun: true})
	if _, err := r.Reconcile(ctx); err == nil {
		t.Error("URL hong phai loi")
	}
}

func TestReconcile_HPAThieuMinReplicasMacDinhLa1(t *testing.T) {
	plan := planServer(t, map[string]int32{"hpa-same": 1, "hpa-up": 4}, nil)
	k, ks := newK8sStub(t) // khong dat mins -> truong minReplicas vang mat -> coi la 1
	r, _ := prewarm.NewReconciler(prewarm.Config{EventServiceURL: plan.URL, K8sBaseURL: ks.URL + "/", K8sBearerToken: "tok-123"})
	rep, err := r.Reconcile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]prewarm.TargetResult{}
	for _, res := range rep.Results {
		got[res.Name] = res
	}
	if got["hpa-same"].Action != "unchanged" || got["hpa-same"].PreviousMin != 1 {
		t.Fatalf("hpa-same: %+v", got["hpa-same"])
	}
	if got["hpa-up"].Action != "patched" || got["hpa-up"].PreviousMin != 1 || got["hpa-up"].DesiredMin != 4 {
		t.Fatalf("hpa-up: %+v", got["hpa-up"])
	}
	if k.patched["hpa-up"] != 4 || len(k.patched) != 1 {
		t.Fatalf("PATCH = %v", k.patched)
	}
	if k.auth != "Bearer tok-123" || k.ctype != "application/merge-patch+json" {
		t.Fatalf("auth=%q content-type=%q", k.auth, k.ctype)
	}
	if rep.Results[0].Name != "hpa-same" {
		t.Fatalf("ket qua phai theo thu tu ten: %+v", rep.Results)
	}
}

func TestReconcile_LoiK8sGomLoiMaVanXuLyHPAKhac(t *testing.T) {
	plan := planServer(t, map[string]int32{"a-forbidden": 3, "b-badjson": 3, "c-ok": 5, "d-patchfail": 6}, nil)
	k, ks := newK8sStub(t)
	k.getCode["a-forbidden"] = http.StatusForbidden
	k.getBody["b-badjson"] = "{hong"
	k.mins["c-ok"], k.mins["d-patchfail"] = i32(2), i32(2)
	// PATCH hong chi cho d-patchfail: dung mot server bao boc.
	wrapped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "d-patchfail") {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		http.Redirect(w, r, ks.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer wrapped.Close()

	r, _ := prewarm.NewReconciler(prewarm.Config{EventServiceURL: plan.URL, K8sBaseURL: wrapped.URL})
	rep, err := r.Reconcile(context.Background())
	if err == nil {
		t.Fatal("phai tra loi gop")
	}
	for _, want := range []string{"hpa a-forbidden get", "403", "hpa b-badjson get", "hpa d-patchfail patch", "409"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("loi thieu %q: %v", want, err)
		}
	}
	if len(rep.Results) != 1 || rep.Results[0].Name != "c-ok" || rep.Results[0].Action != "patched" || k.patched["c-ok"] != 5 {
		t.Fatalf("HPA tot phai van duoc xu ly: %+v patched=%v", rep.Results, k.patched)
	}
}

func TestReconcile_DryRunCoK8sKhongPatch(t *testing.T) {
	plan := planServer(t, map[string]int32{"hpa-a": 5, "hpa-b": 2}, nil)
	k, ks := newK8sStub(t)
	k.mins["hpa-a"], k.mins["hpa-b"] = i32(2), i32(2)
	r, _ := prewarm.NewReconciler(prewarm.Config{EventServiceURL: plan.URL, K8sBaseURL: ks.URL, DryRun: true})
	rep, err := r.Reconcile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Results[0].Action != "dry_run" || rep.Results[0].PreviousMin != 2 || rep.Results[0].DesiredMin != 5 || rep.Results[1].Action != "unchanged" {
		t.Fatalf("ket qua: %+v", rep.Results)
	}
	if len(k.patched) != 0 {
		t.Fatalf("dry-run khong duoc PATCH: %v", k.patched)
	}
}

func TestLoadInClusterK8sClient_LoiVaMacDinh(t *testing.T) {
	dir := t.TempDir()
	tok := filepath.Join(dir, "token")
	ca := filepath.Join(dir, "ca.crt")
	bad := filepath.Join(dir, "bad.crt")
	_ = os.WriteFile(tok, []byte("  secret-token\n"), 0o600)
	_ = os.WriteFile(bad, []byte("khong phai PEM"), 0o600)

	if _, _, err := prewarm.LoadInClusterK8sClient(filepath.Join(dir, "none"), ca, 0); err == nil {
		t.Error("thieu token phai loi")
	}
	if _, _, err := prewarm.LoadInClusterK8sClient(tok, filepath.Join(dir, "none"), 0); err == nil {
		t.Error("thieu CA phai loi")
	}
	if _, _, err := prewarm.LoadInClusterK8sClient(tok, bad, time.Second); err == nil || !strings.Contains(err.Error(), "PEM") {
		t.Errorf("CA hong phai bao PEM: %v", err)
	}
	// Duong dan rong dung mac dinh /var/run/secrets/...: ngoai cluster khong ton tai -> loi doc token.
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); err != nil {
		if _, _, err := prewarm.LoadInClusterK8sClient("", "", 0); err == nil || !strings.Contains(err.Error(), "token") {
			t.Errorf("mac dinh ngoai cluster phai loi doc token: %v", err)
		}
	}
}

func TestDefaultNamespace_NgoaiClusterLaEventflow(t *testing.T) {
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/namespace"); err == nil {
		if prewarm.DefaultNamespace() == "" {
			t.Fatal("namespace khong duoc rong")
		}
		return
	}
	if got := prewarm.DefaultNamespace(); got != "eventflow" {
		t.Fatalf("DefaultNamespace = %q, muon eventflow", got)
	}
}
