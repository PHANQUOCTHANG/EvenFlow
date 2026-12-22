package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type fakeReportStore struct {
	reports map[uuid.UUID]*domain.SaleReport
}

func (f *fakeReportStore) ComputePostSaleMetrics(_ context.Context, eventID uuid.UUID) (*domain.PostSaleMetrics, error) {
	return &domain.PostSaleMetrics{
		EventID: eventID,
		Title:   "Concert",
		Commerce: domain.CommerceMetrics{
			GrossRevenueCents: 1500000,
			Currency:          "VND",
			PaidOrders:        3,
			TicketsSold:       5,
		},
	}, nil
}

func (f *fakeReportStore) SaveReport(_ context.Context, rep *domain.SaleReport) error {
	f.reports[rep.EventID] = rep
	return nil
}

func (f *fakeReportStore) GetLatestReportByEventID(_ context.Context, eventID uuid.UUID) (*domain.SaleReport, error) {
	rep, ok := f.reports[eventID]
	if !ok {
		return nil, domain.ErrSaleReportNotFound
	}
	return rep, nil
}

func TestSaleReportEndpointsAndRBAC(t *testing.T) {
	owner := uuid.New()
	intruder := uuid.New()
	opsID := uuid.New()
	modID := uuid.New()

	router, repo, _, audit := setupModerationTestServer()
	reportStore := &fakeReportStore{reports: make(map[uuid.UUID]*domain.SaleReport)}
	reportUC := app.NewSaleReportUseCase(repo, reportStore, audit)

	evt, _ := domain.NewEvent(owner, "mega-show", "Mega Show", "Live", "My Dinh",
		time.Now().Add(48*time.Hour), time.Now().Add(24*time.Hour), nil)
	evt.Status = domain.StatusOnSale
	_ = repo.Create(context.Background(), evt)

	// Re-mount handler with reportUC wired cleanly using setup helper components.
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	).WithReport(reportUC).WithAudit(audit).WithIdempotency(newMemIdemStore(), nil)
	router = adapterHTTP.NewRouter(h)

	t.Run("internal endpoints tinh metrics va luu sale_reports", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/events/"+evt.ID.String()+"/report-metrics", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET report-metrics=%d, want 200: %s", rec.Code, rec.Body.String())
		}

		body := `{"metrics":{"commerce":{"gross_revenue_cents":1500000}},"narrative":"# Bao cao\nNoi dung 6 phan","model":"gemini-2.0-flash"}`
		saveReq := httptest.NewRequest(http.MethodPost, "/internal/v1/events/"+evt.ID.String()+"/sale-reports", bytes.NewBufferString(body))
		saveRec := httptest.NewRecorder()
		router.ServeHTTP(saveRec, saveReq)
		if saveRec.Code != http.StatusCreated {
			t.Fatalf("POST sale-reports=%d, want 201: %s", saveRec.Code, saveRec.Body.String())
		}
	})

	t.Run("GET report kiem tra ma tran quyen theo role", func(t *testing.T) {
		path := "/api/v1/events/" + evt.ID.String() + "/report"
		cases := []struct {
			name   string
			id     uuid.UUID
			role   string
			status int
		}{
			{"anonymous", uuid.Nil, "", http.StatusUnauthorized},
			{"buyer", uuid.New(), "buyer", http.StatusForbidden},
			{"foreign organizer", intruder, "organizer", http.StatusForbidden},
			{"owner organizer", owner, "organizer", http.StatusOK},
			{"moderator", modID, "moderator", http.StatusOK},
			{"ops", opsID, "ops", http.StatusOK},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			if tc.role != "" {
				as(req, tc.id, tc.role)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("%s: got %d, want %d (body=%s)", tc.name, rec.Code, tc.status, rec.Body.String())
			}
		}
	})

	t.Run("POST close chi cho ops va ghi outbox job report", func(t *testing.T) {
		path := "/api/v1/events/" + evt.ID.String() + "/close"
		reqOrg := withIdemKey(httptest.NewRequest(http.MethodPost, path, nil), "k-close-org-1")
		as(reqOrg, owner, "organizer")
		recOrg := httptest.NewRecorder()
		router.ServeHTTP(recOrg, reqOrg)
		if recOrg.Code != http.StatusForbidden {
			t.Fatalf("organizer close got %d, want 403", recOrg.Code)
		}

		reqOps := withIdemKey(httptest.NewRequest(http.MethodPost, path, nil), "k-close-ops-1")
		as(reqOps, opsID, "ops")
		recOps := httptest.NewRecorder()
		router.ServeHTTP(recOps, reqOps)
		if recOps.Code != http.StatusOK {
			t.Fatalf("ops close got %d, want 200: %s", recOps.Code, recOps.Body.String())
		}
		if repo.events[evt.ID].Status != domain.StatusClosed {
			t.Fatalf("status=%s, want CLOSED", repo.events[evt.ID].Status)
		}
		if len(repo.outbox) == 0 || repo.outbox[len(repo.outbox)-1].RoutingKey != app.ReportRoutingKey {
			t.Fatalf("expected report job in outbox, got %+v", repo.outbox)
		}
	})

	t.Run("POST report tra 202 cho owner/ops va 403 cho intruder", func(t *testing.T) {
		path := "/api/v1/events/" + evt.ID.String() + "/report"
		reqBad := withIdemKey(httptest.NewRequest(http.MethodPost, path, nil), "k-report-bad-1")
		as(reqBad, intruder, "organizer")
		recBad := httptest.NewRecorder()
		router.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusForbidden {
			t.Fatalf("intruder POST report got %d, want 403", recBad.Code)
		}

		reqOK := withIdemKey(httptest.NewRequest(http.MethodPost, path, nil), "k-report-ok-1")
		as(reqOK, owner, "organizer")
		recOK := httptest.NewRecorder()
		router.ServeHTTP(recOK, reqOK)
		if recOK.Code != http.StatusAccepted {
			t.Fatalf("owner POST report got %d, want 202: %s", recOK.Code, recOK.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(recOK.Body.Bytes(), &out); err != nil || out["status"] != "queued" {
			t.Fatalf("unexpected 202 body: %s", recOK.Body.String())
		}
	})
}
