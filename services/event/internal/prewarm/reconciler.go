// Package prewarm dong bo cua so mo ban tu event-svc len Kubernetes HPA (EV-192).
package prewarm

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

const (
	defaultSATokenPath = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	defaultSACAPath    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	defaultSANamespace = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"
)

// Config cau hinh cho job pre-warm chay dinh ky trong Kubernetes CronJob.
type Config struct {
	EventServiceURL string
	Namespace       string
	K8sBaseURL      string
	K8sBearerToken  string
	HTTPClient      *http.Client
	K8sHTTPClient   *http.Client
	Lead            time.Duration
	Hold            time.Duration
	DryRun          bool
}

// TargetResult ghi lai ket qua doi chieu tung HPA trong mot lan chay CronJob.
type TargetResult struct {
	Name        string `json:"name"`
	PreviousMin int32  `json:"previous_min"`
	DesiredMin  int32  `json:"desired_min"`
	Action      string `json:"action"` // "unchanged", "patched", "dry_run"
}

// ReconcileReport tom tat mot luot doi chieu pre-warm.
type ReconcileReport struct {
	PrewarmActive bool           `json:"prewarm_active"`
	ActiveCount   int            `json:"active_events"`
	UpcomingCount int            `json:"upcoming_events"`
	Results       []TargetResult `json:"results"`
}

// LoadInClusterK8sClient nap bearer token va root CA cua ServiceAccount khi chay trong pod Kubernetes.
func LoadInClusterK8sClient(tokenPath, caPath string, timeout time.Duration) (string, *http.Client, error) {
	if tokenPath == "" {
		tokenPath = defaultSATokenPath
	}
	if caPath == "" {
		caPath = defaultSACAPath
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	tokenBytes, err := os.ReadFile(tokenPath)
	if err != nil {
		return "", nil, fmt.Errorf("read serviceaccount token: %w", err)
	}
	caBytes, err := os.ReadFile(caPath)
	if err != nil {
		return "", nil, fmt.Errorf("read serviceaccount ca: %w", err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caBytes) {
		return "", nil, errors.New("parse serviceaccount ca PEM failed")
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				RootCAs:    pool,
			},
		},
	}
	return strings.TrimSpace(string(tokenBytes)), client, nil
}

// DefaultNamespace doc namespace tu ServiceAccount mount neu chua dat env K8S_NAMESPACE.
func DefaultNamespace() string {
	b, err := os.ReadFile(defaultSANamespace)
	if err != nil {
		return "eventflow"
	}
	ns := strings.TrimSpace(string(b))
	if ns == "" {
		return "eventflow"
	}
	return ns
}

// Reconciler lay ke hoach pre-warm tu event-svc va cap nhat `spec.minReplicas` tren Kubernetes HPA.
type Reconciler struct {
	cfg Config
}

// NewReconciler tao Reconciler voi HTTP client mac dinh neu chua truyen.
func NewReconciler(cfg Config) (*Reconciler, error) {
	if strings.TrimSpace(cfg.EventServiceURL) == "" {
		return nil, errors.New("EventServiceURL is required")
	}
	if strings.TrimSpace(cfg.Namespace) == "" {
		cfg.Namespace = "eventflow"
	}
	if strings.TrimSpace(cfg.K8sBaseURL) == "" && !cfg.DryRun {
		return nil, errors.New("K8sBaseURL is required when DryRun is false")
	}
	if cfg.Lead <= 0 {
		cfg.Lead = domain.DefaultPrewarmLead
	}
	if cfg.Hold < 0 {
		cfg.Hold = domain.DefaultPrewarmHold
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.K8sHTTPClient == nil {
		cfg.K8sHTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Reconciler{cfg: cfg}, nil
}

// Reconcile chay mot chu ky doi chieu: hoi event-svc -> kiem tra tung HPA -> PATCH minReplicas neu lech.
func (r *Reconciler) Reconcile(ctx context.Context) (ReconcileReport, error) {
	plan, err := r.fetchPlan(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}

	names := make([]string, 0, len(plan.Targets))
	for name := range plan.Targets {
		names = append(names, name)
	}
	sort.Strings(names)

	report := ReconcileReport{
		PrewarmActive: plan.PrewarmActive,
		ActiveCount:   len(plan.ActiveEvents),
		UpcomingCount: len(plan.UpcomingEvents),
		Results:       make([]TargetResult, 0, len(names)),
	}

	var errs []error
	for _, name := range names {
		target := plan.Targets[name]
		if r.cfg.DryRun && strings.TrimSpace(r.cfg.K8sBaseURL) == "" {
			report.Results = append(report.Results, TargetResult{
				Name:       name,
				DesiredMin: target.DesiredMinReplicas,
				Action:     "dry_run",
			})
			continue
		}

		currentMin, err := r.getHPAMinReplicas(ctx, name)
		if err != nil {
			errs = append(errs, fmt.Errorf("hpa %s get: %w", name, err))
			continue
		}

		if currentMin == target.DesiredMinReplicas {
			report.Results = append(report.Results, TargetResult{
				Name:        name,
				PreviousMin: currentMin,
				DesiredMin:  target.DesiredMinReplicas,
				Action:      "unchanged",
			})
			continue
		}

		if r.cfg.DryRun {
			report.Results = append(report.Results, TargetResult{
				Name:        name,
				PreviousMin: currentMin,
				DesiredMin:  target.DesiredMinReplicas,
				Action:      "dry_run",
			})
			continue
		}

		if err := r.patchHPAMinReplicas(ctx, name, target.DesiredMinReplicas); err != nil {
			errs = append(errs, fmt.Errorf("hpa %s patch: %w", name, err))
			continue
		}

		report.Results = append(report.Results, TargetResult{
			Name:        name,
			PreviousMin: currentMin,
			DesiredMin:  target.DesiredMinReplicas,
			Action:      "patched",
		})
	}

	return report, errors.Join(errs...)
}

func (r *Reconciler) fetchPlan(ctx context.Context) (domain.PrewarmPlan, error) {
	base := strings.TrimRight(r.cfg.EventServiceURL, "/")
	u := fmt.Sprintf("%s/internal/v1/events/prewarm-schedule?lead_seconds=%d&hold_seconds=%d",
		base, int64(r.cfg.Lead.Seconds()), int64(r.cfg.Hold.Seconds()))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return domain.PrewarmPlan{}, err
	}

	resp, err := r.cfg.HTTPClient.Do(req)
	if err != nil {
		return domain.PrewarmPlan{}, fmt.Errorf("request event-svc prewarm-schedule: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return domain.PrewarmPlan{}, fmt.Errorf("read event-svc response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return domain.PrewarmPlan{}, fmt.Errorf("event-svc returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var plan domain.PrewarmPlan
	if err := json.Unmarshal(body, &plan); err != nil {
		return domain.PrewarmPlan{}, fmt.Errorf("decode prewarm plan: %w", err)
	}
	return plan, nil
}

type hpaObject struct {
	Spec struct {
		MinReplicas *int32 `json:"minReplicas"`
	} `json:"spec"`
}

func (r *Reconciler) hpaURL(name string) string {
	base := strings.TrimRight(r.cfg.K8sBaseURL, "/")
	return fmt.Sprintf("%s/apis/autoscaling/v2/namespaces/%s/horizontalpodautoscalers/%s",
		base, url.PathEscape(r.cfg.Namespace), url.PathEscape(name))
}

func (r *Reconciler) getHPAMinReplicas(ctx context.Context, name string) (int32, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.hpaURL(name), nil)
	if err != nil {
		return 0, err
	}
	if r.cfg.K8sBearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+r.cfg.K8sBearerToken)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := r.cfg.K8sHTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var hpa hpaObject
	if err := json.Unmarshal(body, &hpa); err != nil {
		return 0, fmt.Errorf("decode hpa json: %w", err)
	}
	if hpa.Spec.MinReplicas == nil {
		return 1, nil
	}
	return *hpa.Spec.MinReplicas, nil
}

func (r *Reconciler) patchHPAMinReplicas(ctx context.Context, name string, desired int32) error {
	payload, err := json.Marshal(map[string]any{
		"spec": map[string]any{
			"minReplicas": desired,
		},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, r.hpaURL(name), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if r.cfg.K8sBearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+r.cfg.K8sBearerToken)
	}
	req.Header.Set("Content-Type", "application/merge-patch+json")
	req.Header.Set("Accept", "application/json")

	resp, err := r.cfg.K8sHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
