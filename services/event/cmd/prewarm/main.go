// Command prewarm la CronJob reconciler cap nhat Kubernetes HPA theo lich mo ban tu event-svc (EV-192).
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/prewarm"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	eventURL := strings.TrimSpace(os.Getenv("EVENT_SERVICE_URL"))
	if eventURL == "" {
		eventURL = "http://eventflow-event:8084"
	}

	ns := strings.TrimSpace(os.Getenv("K8S_NAMESPACE"))
	if ns == "" {
		ns = prewarm.DefaultNamespace()
	}

	lead := domain.DefaultPrewarmLead
	if raw := strings.TrimSpace(os.Getenv("PREWARM_LEAD_SECONDS")); raw != "" {
		if sec, err := strconv.ParseInt(raw, 10, 64); err == nil && sec > 0 {
			lead = time.Duration(sec) * time.Second
		}
	}

	hold := domain.DefaultPrewarmHold
	if raw := strings.TrimSpace(os.Getenv("PREWARM_HOLD_SECONDS")); raw != "" {
		if sec, err := strconv.ParseInt(raw, 10, 64); err == nil && sec >= 0 {
			hold = time.Duration(sec) * time.Second
		}
	}

	timeout := 10 * time.Second
	if raw := strings.TrimSpace(os.Getenv("REQUEST_TIMEOUT_SECONDS")); raw != "" {
		if sec, err := strconv.ParseInt(raw, 10, 64); err == nil && sec > 0 {
			timeout = time.Duration(sec) * time.Second
		}
	}

	dryRun := strings.EqualFold(strings.TrimSpace(os.Getenv("PREWARM_DRY_RUN")), "true") ||
		strings.TrimSpace(os.Getenv("PREWARM_DRY_RUN")) == "1"

	k8sBaseURL := strings.TrimSpace(os.Getenv("K8S_API_URL"))
	k8sToken := strings.TrimSpace(os.Getenv("K8S_BEARER_TOKEN"))
	var k8sClient *http.Client

	if k8sBaseURL == "" {
		if host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT"); host != "" && port != "" {
			k8sBaseURL = "https://" + host + ":" + port
		}
	}

	if k8sBaseURL != "" && k8sToken == "" && strings.HasPrefix(k8sBaseURL, "https://") {
		tok, cli, err := prewarm.LoadInClusterK8sClient("", "", timeout)
		if err != nil {
			log.Error("khong nap duoc cau hinh Kubernetes in-cluster", "err", err)
			os.Exit(1)
		}
		k8sToken = tok
		k8sClient = cli
	}

	rec, err := prewarm.NewReconciler(prewarm.Config{
		EventServiceURL: eventURL,
		Namespace:       ns,
		K8sBaseURL:      k8sBaseURL,
		K8sBearerToken:  k8sToken,
		HTTPClient:      &http.Client{Timeout: timeout},
		K8sHTTPClient:   k8sClient,
		Lead:            lead,
		Hold:            hold,
		DryRun:          dryRun,
	})
	if err != nil {
		log.Error("cau hinh prewarm khong hop le", "err", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout*3)
	defer cancel()

	report, err := rec.Reconcile(ctx)
	summary, _ := json.Marshal(report)
	if err != nil {
		log.Error("doi chieu pre-warm gap loi", "err", err, "report", string(summary))
		os.Exit(1)
	}

	log.Info("hoan tat doi chieu pre-warm", "report", string(summary))
}
