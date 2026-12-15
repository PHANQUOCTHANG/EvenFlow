// Package port dinh nghia cac interface ma tang app can (DIP).
package port

import (
	"context"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

// FeatureStore luu va doc trang thai cua so hanh vi (Redis).
type FeatureStore interface {
	RecordAndFetch(ctx context.Context, in domain.EvaluationInput) (domain.BehaviorState, error)
	MarkUnblocked(ctx context.Context, eventID, identityID string, ttl time.Duration) error
}

// TurnstileVerifier xac minh token thu thach buoc cao (EVF-103).
type TurnstileVerifier interface {
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

// DecisionRepository luu va truy van quyet dinh anti-bot de giai thich/khieu nai (BR-B1).
type DecisionRepository interface {
	Save(ctx context.Context, d domain.Decision) error
	ListByEvent(ctx context.Context, eventID string, limit int) ([]domain.Decision, error)
}

// Metrics ghi nhan so lieu van hanh cua anti-bot.
type Metrics interface {
	ObserveEvaluation(action domain.Action, mode domain.Mode, rules []string, d time.Duration)
}
