package httpadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	httpadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

const waitlistEventUUID = "55555555-5555-4555-8555-555555555555"

type fakeWaitlist struct {
	entry domain.WaitlistEntry
	err   error
	calls int
	ev    string
	id    string
}

func (f *fakeWaitlist) Join(_ context.Context, eventID, identityID string) (domain.WaitlistEntry, error) {
	f.calls++
	f.ev = eventID
	f.id = identityID
	if f.err != nil {
		return domain.WaitlistEntry{}, f.err
	}
	return f.entry, nil
}

func newWaitlistMux(wl httpadapter.WaitlistJoiner) *http.ServeMux {
	mux := http.NewServeMux()
	h := httpadapter.New(&fakeStore{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if wl != nil {
		h.WithWaitlist(wl)
	}
	h.Routes(mux)
	return mux
}

func TestWaitlistJoin_AuthAndValidation(t *testing.T) {
	cases := []struct {
		name string
		path string
		hdr  map[string]string
		want int
		typ  string
	}{
		{"thieu danh tinh", "/v1/events/" + waitlistEventUUID + "/queue/waitlist", nil, http.StatusUnauthorized, ""},
		{"chua xac thuc OTP", "/v1/events/" + waitlistEventUUID + "/queue/waitlist", verifiedBuyer(map[string]string{"X-Identity-Verified": "false"}), http.StatusForbidden, httpadapter.ProblemOTPRequired},
		{"eventID khong phai UUID", "/v1/events/not-a-uuid/queue/waitlist", verifiedBuyer(nil), http.StatusBadRequest, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wl := &fakeWaitlist{}
			rec := do(newWaitlistMux(wl), http.MethodPost, c.path, c.hdr)
			if rec.Code != c.want {
				t.Fatalf("status %d, muon %d: %s", rec.Code, c.want, rec.Body)
			}
			if c.typ != "" && problemType(rec) != c.typ {
				t.Fatalf("type %q, muon %q", problemType(rec), c.typ)
			}
			if wl.calls != 0 {
				t.Fatalf("bi tu choi nhung van goi waitlist %d lan", wl.calls)
			}
		})
	}
}

func TestWaitlistJoin_Responses(t *testing.T) {
	joinedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

	t.Run("chua bat waitlist tra 503", func(t *testing.T) {
		rec := do(newWaitlistMux(nil), http.MethodPost, "/v1/events/"+waitlistEventUUID+"/queue/waitlist", verifiedBuyer(nil))
		if rec.Code != http.StatusServiceUnavailable || problemType(rec) != httpadapter.ProblemWaitlistUnavailable {
			t.Fatalf("status %d type %q: %s", rec.Code, problemType(rec), rec.Body)
		}
	})

	t.Run("su kien chua sold out tra 409", func(t *testing.T) {
		wl := &fakeWaitlist{err: domain.ErrWaitlistNotSoldOut}
		rec := do(newWaitlistMux(wl), http.MethodPost, "/v1/events/"+waitlistEventUUID+"/queue/waitlist", verifiedBuyer(nil))
		if rec.Code != http.StatusConflict || problemType(rec) != httpadapter.ProblemNotSoldOut {
			t.Fatalf("status %d type %q: %s", rec.Code, problemType(rec), rec.Body)
		}
	})

	t.Run("loi ha tang tra 503", func(t *testing.T) {
		wl := &fakeWaitlist{err: errors.New("postgres down")}
		rec := do(newWaitlistMux(wl), http.MethodPost, "/v1/events/"+waitlistEventUUID+"/queue/waitlist", verifiedBuyer(nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status %d, muon 503: %s", rec.Code, rec.Body)
		}
	})

	t.Run("dang ky lan dau tra 201", func(t *testing.T) {
		wl := &fakeWaitlist{entry: domain.WaitlistEntry{
			EventID: waitlistEventUUID, IdentityID: userID, JoinedAt: joinedAt, AlreadyJoined: false,
		}}
		rec := do(newWaitlistMux(wl), http.MethodPost, "/v1/events/"+waitlistEventUUID+"/queue/waitlist", verifiedBuyer(nil))
		if rec.Code != http.StatusCreated {
			t.Fatalf("status %d, muon 201: %s", rec.Code, rec.Body)
		}
		var body struct {
			EventID       string `json:"event_id"`
			Status        string `json:"status"`
			AlreadyJoined bool   `json:"already_joined"`
			JoinedAt      string `json:"joined_at"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.EventID != waitlistEventUUID || body.Status != "WAITLISTED" || body.AlreadyJoined || body.JoinedAt != "2026-12-21T09:00:00Z" {
			t.Fatalf("body = %+v", body)
		}
	})

	t.Run("dang ky trung tra 200 idempotent", func(t *testing.T) {
		wl := &fakeWaitlist{entry: domain.WaitlistEntry{
			EventID: waitlistEventUUID, IdentityID: userID, JoinedAt: joinedAt, AlreadyJoined: true,
		}}
		rec := do(newWaitlistMux(wl), http.MethodPost, "/v1/events/"+waitlistEventUUID+"/queue/waitlist", verifiedBuyer(nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, muon 200: %s", rec.Code, rec.Body)
		}
		var body struct {
			AlreadyJoined bool `json:"already_joined"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.AlreadyJoined {
			t.Fatal("muon already_joined = true")
		}
	})
}
