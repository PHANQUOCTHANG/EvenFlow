package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// MemoryRepository cung cap kho luu tru in-memory phuc vu chay local va unit test.
type MemoryRepository struct {
	mu          sync.RWMutex
	orders      map[string]domain.OrderView
	payments    map[string]domain.Payment
	outbox      []map[string]any
	inbox       map[int64]domain.PaymentInboxItem
	nextInboxID int64
	clock       func() time.Time
	// eventStatus mo phong cot events.status (EV-154); thieu = su kien chua huy.
	eventStatus map[string]string
	// refundClaims mo phong orders.refund_claimed_until (lease hoan tien, EV-154).
	refundClaims map[string]time.Time
	// refundGatewayTxn, refundAttempts, refundRetryAfter mo phong cac cot cung ten cua orders (EV-154).
	refundGatewayTxn map[string]string
	refundAttempts   map[string]int
	refundRetryAfter map[string]time.Time
}

// memoryRefundClaimLease khop refundClaimLease cua Postgres.
const memoryRefundClaimLease = 2 * time.Minute

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		orders:   make(map[string]domain.OrderView),
		payments: make(map[string]domain.Payment),
		outbox:   make([]map[string]any, 0),
		inbox:    make(map[int64]domain.PaymentInboxItem),
		clock:    func() time.Time { return time.Now().UTC() },

		eventStatus:  make(map[string]string),
		refundClaims: make(map[string]time.Time),

		refundGatewayTxn: make(map[string]string),
		refundAttempts:   make(map[string]int),
		refundRetryAfter: make(map[string]time.Time),
	}
}

// SetClock cho phep inject thoi gian hien tai phuc vu unit test.
func (m *MemoryRepository) SetClock(nowFunc func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clock = nowFunc
}

func (m *MemoryRepository) now() time.Time {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now().UTC()
}

func (m *MemoryRepository) SeedOrder(order domain.OrderView) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.orders[order.ID] = order
}

// RefundAttempts tra ve so lan cong tu choi hoan don (test, EV-154).
func (m *MemoryRepository) RefundAttempts(orderID string) (int, time.Time) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.refundAttempts[orderID], m.refundRetryAfter[orderID]
}

// SeedEventStatus dat trang thai su kien (vd CANCELLED) cho test va chay local (EV-154).
func (m *MemoryRepository) SeedEventStatus(eventID, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eventStatus[eventID] = status
}

// ClaimRefundForTest gia lap mot tien trinh khac dang giu lease hoan tien don (EV-154).
func (m *MemoryRepository) ClaimRefundForTest(orderID string, until time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refundClaims[orderID] = until
}

func (m *MemoryRepository) SeedPayment(payment domain.Payment) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.payments[payment.ID] = payment
}

func (m *MemoryRepository) GetOrder(_ context.Context, orderID string) (domain.OrderView, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	order, exists := m.orders[orderID]
	if !exists {
		return domain.OrderView{}, domain.ErrOrderNotFound
	}
	if st, ok := m.eventStatus[order.EventID]; ok {
		order.EventStatus = st
	}
	return order, nil
}

func (m *MemoryRepository) CreatePaymentAndMarkPending(_ context.Context, p domain.Payment) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	order, exists := m.orders[p.OrderID]
	if !exists {
		return domain.ErrOrderNotFound
	}

	if order.Status != "HELD" {
		return fmt.Errorf("%w: don khong con o trang thai HELD", domain.ErrOrderNotHeld)
	}

	order.Status = "PAYMENT_PENDING"
	m.orders[p.OrderID] = order
	m.payments[p.ID] = p
	return nil
}

func (m *MemoryRepository) GetPayment(_ context.Context, paymentID string) (domain.Payment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	p, exists := m.payments[paymentID]
	if !exists {
		return domain.Payment{}, errors.New("khong tim thay ban ghi payment")
	}
	return p, nil
}

func (m *MemoryRepository) GetPaymentByOrder(_ context.Context, orderID string) (domain.Payment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, p := range m.payments {
		if p.OrderID == orderID {
			return p, nil
		}
	}
	return domain.Payment{}, errors.New("khong tim thay payment cho order")
}

// GetOutboxEvents tra ve danh sach su kien outbox da duoc ghi.
func (m *MemoryRepository) GetOutboxEvents() []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	events := make([]map[string]any, len(m.outbox))
	copy(events, m.outbox)
	return events
}

// ProcessPaymentSuccessTx xu ly giao dich thanh toan thanh cong mot cach atomic (BR-O6 exactly-once).
func (m *MemoryRepository) ProcessPaymentSuccessTx(_ context.Context, params domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 1. Kiem tra xem (provider, provider_txn_id) da tung duoc ghi nhan SUCCEEDED chua (BR-O6)
	for _, p := range m.payments {
		if p.Provider == params.Provider && p.ProviderTxnID == params.ProviderTxnID && p.Status == domain.StatusSucceeded {
			return domain.WebhookProcessResult{
				Success:       true,
				AlreadyDone:   true,
				OrderID:       p.OrderID,
				PaymentID:     p.ID,
				ProviderTxnID: p.ProviderTxnID,
				Status:        domain.StatusSucceeded,
				Message:       "giao dich da duoc ghi nhan thanh cong truoc do (idempotent)",
			}, nil
		}
	}

	// 2. Kiem tra don hang
	order, exists := m.orders[params.OrderID]
	if !exists {
		return domain.WebhookProcessResult{}, domain.ErrOrderNotFound
	}

	// Don da PAID hoac da phat ve (ISSUED): webhook den muon la no-op, ke ca khi so tien sai (EV-200 AC-4b)
	if order.Status == "PAID" || order.Status == "ISSUED" {
		return domain.WebhookProcessResult{
			Success:       true,
			AlreadyDone:   true,
			OrderID:       order.ID,
			PaymentID:     params.PaymentID,
			ProviderTxnID: params.ProviderTxnID,
			Status:        domain.StatusSucceeded,
			Message:       "don hang da o trang thai " + order.Status + " truoc do",
		}, nil
	}

	if order.Status != "HELD" && order.Status != "PAYMENT_PENDING" {
		return domain.WebhookProcessResult{}, fmt.Errorf("%w: don hang o trang thai %s", domain.ErrOrderNotHeld, order.Status)
	}

	// EV-200 (DEF-EXP-001): so tien cong bao da thu phai khop tong don, neu khong thi khong ghi gi
	if err := domain.VerifyPaidAmount(params.AmountCents, order.TotalCents); err != nil {
		return domain.WebhookProcessResult{}, err
	}

	// 3. Cap nhat trang thai don hang -> PAID (REFUNDING neu su kien da huy, EV-154)
	refundRequired := m.eventStatus[order.EventID] == domain.EventStatusCancelled
	order.Status = "PAID"
	if refundRequired {
		order.Status = "REFUNDING"
	}
	m.orders[order.ID] = order

	// 4. Cap nhat hoac them ban ghi thanh toan
	paymentID := params.PaymentID
	var updatedPayment domain.Payment
	found := false
	for id, p := range m.payments {
		if p.OrderID == order.ID {
			p.Status = domain.StatusSucceeded
			p.ProviderTxnID = params.ProviderTxnID
			p.RawPayload = params.RawPayload
			m.payments[id] = p
			updatedPayment = p
			paymentID = id
			found = true
			break
		}
	}

	if !found {
		if paymentID == "" {
			paymentID = fmt.Sprintf("pay-%s", params.ProviderTxnID)
		}
		updatedPayment = domain.Payment{
			ID:            paymentID,
			OrderID:       order.ID,
			Provider:      params.Provider,
			ProviderTxnID: params.ProviderTxnID,
			AmountCents:   order.TotalCents,
			Currency:      order.Currency,
			Status:        domain.StatusSucceeded,
			RawPayload:    params.RawPayload,
			CreatedAt:     time.Now().UTC(),
		}
		m.payments[paymentID] = updatedPayment
	}

	if refundRequired {
		return domain.WebhookProcessResult{
			Success:        true,
			OrderID:        order.ID,
			PaymentID:      paymentID,
			ProviderTxnID:  params.ProviderTxnID,
			Status:         domain.StatusSucceeded,
			Message:        "da thu tien nhung su kien da huy: don sang REFUNDING, cho hoan tien",
			RefundRequired: true,
		}, nil
	}

	// 5. Ghi su kien outbox order.paid
	now := time.Now().UTC()
	outboxEvent := map[string]any{
		"aggregate_type": "order",
		"aggregate_id":   order.ID,
		"routing_key":    "order.paid",
		"payload": domain.OutboxOrderPaidPayload{
			OrderID:       order.ID,
			EventID:       order.EventID,
			IdentityID:    order.IdentityID,
			PaymentID:     paymentID,
			Provider:      string(params.Provider),
			ProviderTxnID: params.ProviderTxnID,
			AmountCents:   order.TotalCents,
			Currency:      order.Currency,
			PaidAt:        now,
		},
		"trace_id":   params.TraceID,
		"created_at": now,
	}
	m.outbox = append(m.outbox, outboxEvent)

	return domain.WebhookProcessResult{
		Success:       true,
		AlreadyDone:   false,
		OrderID:       order.ID,
		PaymentID:     paymentID,
		ProviderTxnID: params.ProviderTxnID,
		Status:        domain.StatusSucceeded,
		Message:       "thanh toan thanh cong, don da sang PAID va ghi outbox",
	}, nil
}

// ProcessPaymentFailedTx xu ly ghi nhan thanh toan that bai.
func (m *MemoryRepository) ProcessPaymentFailedTx(_ context.Context, params domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// EV-200 (DEF-EXP-002), cung thu tu voi Postgres: don -> payment.
	order, exists := m.orders[params.OrderID]
	if !exists {
		// Don chua ton tai: tra ErrOrderNotFound de use case luu payment_inbox (BR-O6), khong tao payment mo coi.
		return domain.WebhookProcessResult{}, domain.ErrOrderNotFound
	}
	alreadyPaid := func(paymentID string) domain.WebhookProcessResult {
		return domain.WebhookProcessResult{
			Success:       true,
			AlreadyDone:   true,
			OrderID:       order.ID,
			PaymentID:     paymentID,
			ProviderTxnID: params.ProviderTxnID,
			Status:        domain.StatusSucceeded,
			Message:       "giao dich da thanh cong truoc do, bo qua webhook FAILED",
		}
	}
	if order.Status == "PAID" || order.Status == "ISSUED" {
		return alreadyPaid(params.PaymentID), nil
	}
	// Khop giong Postgres: cung provider va (ma giao dich HOAC payment_id), khong khop theo order_id
	// (challenge EV-200 muc 3). Dong SUCCEEDED duoc uu tien -> no-op.
	matches := func(p domain.Payment) bool {
		return p.Provider == params.Provider &&
			(p.ProviderTxnID == params.ProviderTxnID || (params.PaymentID != "" && p.ID == params.PaymentID))
	}
	for _, p := range m.payments {
		if matches(p) && p.Status == domain.StatusSucceeded {
			return alreadyPaid(p.ID), nil
		}
	}

	for id, p := range m.payments {
		if matches(p) {
			p.Status = domain.StatusFailed
			p.RawPayload = params.RawPayload
			m.payments[id] = p
			return domain.WebhookProcessResult{
				Success:       false,
				AlreadyDone:   false,
				OrderID:       p.OrderID,
				PaymentID:     p.ID,
				ProviderTxnID: params.ProviderTxnID,
				Status:        domain.StatusFailed,
				Message:       "da ghi nhan thanh toan that bai",
			}, nil
		}
	}

	paymentID := params.PaymentID
	if paymentID == "" {
		paymentID = fmt.Sprintf("pay-fail-%s", params.ProviderTxnID)
	}
	m.payments[paymentID] = domain.Payment{
		ID:            paymentID,
		OrderID:       params.OrderID,
		Provider:      params.Provider,
		ProviderTxnID: params.ProviderTxnID,
		AmountCents:   params.AmountCents,
		Currency:      params.Currency,
		Status:        domain.StatusFailed,
		RawPayload:    params.RawPayload,
		CreatedAt:     time.Now().UTC(),
	}

	return domain.WebhookProcessResult{
		Success:       false,
		AlreadyDone:   false,
		OrderID:       params.OrderID,
		PaymentID:     paymentID,
		ProviderTxnID: params.ProviderTxnID,
		Status:        domain.StatusFailed,
		Message:       "da ghi nhan thanh toan that bai",
	}, nil
}

// SavePaymentInbox luu webhook vao payment_inbox khi don chua ton tai (BR-O6).
// Neu ban ghi (provider, provider_txn_id) da ton tai, tra ve ID cu ma khong gay loi (idempotent).
func (m *MemoryRepository) SavePaymentInbox(_ context.Context, item domain.PaymentInboxItem) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for id, it := range m.inbox {
		if it.Provider == item.Provider && it.ProviderTxnID == item.ProviderTxnID {
			return id, nil
		}
	}

	m.nextInboxID++
	item.ID = m.nextInboxID
	if item.ReceivedAt.IsZero() {
		item.ReceivedAt = time.Now().UTC()
	}
	m.inbox[item.ID] = item
	return item.ID, nil
}

// GetPendingPaymentInbox lay danh sach ban ghi chua xu ly (processed_at IS NULL) voi so lan thu < maxAttempts.
func (m *MemoryRepository) GetPendingPaymentInbox(_ context.Context, limit int, maxAttempts int) ([]domain.PaymentInboxItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []domain.PaymentInboxItem
	for _, it := range m.inbox {
		if it.ProcessedAt == nil && (maxAttempts <= 0 || it.Attempts < maxAttempts) {
			result = append(result, it)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ReceivedAt.Before(result[j].ReceivedAt)
	})

	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}

	return result, nil
}

// MarkPaymentInboxProcessed danh dau ban ghi inbox da duoc xu ly thanh cong (processed_at = now()).
func (m *MemoryRepository) MarkPaymentInboxProcessed(_ context.Context, id int64, processedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	it, exists := m.inbox[id]
	if !exists {
		return errors.New("khong tim thay ban ghi payment_inbox")
	}

	if processedAt.IsZero() {
		processedAt = time.Now().UTC()
	}
	it.ProcessedAt = &processedAt
	m.inbox[id] = it
	return nil
}

// IncrementPaymentInboxAttempts tang so lan thu attempts sau khi replay chua thanh cong.
func (m *MemoryRepository) IncrementPaymentInboxAttempts(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	it, exists := m.inbox[id]
	if !exists {
		return errors.New("khong tim thay ban ghi payment_inbox")
	}

	it.Attempts++
	m.inbox[id] = it
	return nil
}

// GetStalePaymentInbox tim cac ban ghi chua xu ly co thoi gian ton vuot qua nguong cho phep de canh bao.
func (m *MemoryRepository) GetStalePaymentInbox(_ context.Context, olderThan time.Duration, limit int) ([]domain.StaleInboxRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := m.now()
	var records []domain.StaleInboxRecord

	for _, it := range m.inbox {
		if it.ProcessedAt == nil && it.IsStale(now, olderThan) {
			records = append(records, domain.StaleInboxRecord{
				ID:            it.ID,
				Provider:      it.Provider,
				ProviderTxnID: it.ProviderTxnID,
				ReceivedAt:    it.ReceivedAt,
				Age:           now.Sub(it.ReceivedAt),
				Attempts:      it.Attempts,
			})
		}
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].ReceivedAt.Before(records[j].ReceivedAt)
	})

	if limit > 0 && len(records) > limit {
		records = records[:limit]
	}

	return records, nil
}

// GetStalePendingOrders quet cac don hang o trang thai PAYMENT_PENDING ton tai qua nguong olderThan.
func (m *MemoryRepository) GetStalePendingOrders(_ context.Context, olderThan time.Duration, limit int) ([]domain.StaleOrderInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := m.now()
	threshold := now.Add(-olderThan)
	var results []domain.StaleOrderInfo

	for _, order := range m.orders {
		if order.Status == "PAYMENT_PENDING" {
			orderTime := order.CreatedAt
			if !order.UpdatedAt.IsZero() {
				orderTime = order.UpdatedAt
			}
			if !orderTime.After(threshold) {
				info := domain.StaleOrderInfo{
					OrderID:    order.ID,
					EventID:    order.EventID,
					IdentityID: order.IdentityID,
					Status:     order.Status,
					TotalCents: order.TotalCents,
					Currency:   order.Currency,
					ExpiresAt:  order.ExpiresAt,
					UpdatedAt:  order.UpdatedAt,
					CreatedAt:  order.CreatedAt,
				}

				// Tim payment gan nhat cua order nay neu co
				for _, p := range m.payments {
					if p.OrderID == order.ID {
						info.PaymentID = p.ID
						info.Provider = p.Provider
						info.ProviderTxnID = p.ProviderTxnID
						break
					}
				}

				results = append(results, info)
			}
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.Before(results[j].CreatedAt)
	})

	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

// ProcessOrderCancellationTx huy don hang treo va ghi su kien hold.released.
func (m *MemoryRepository) ProcessOrderCancellationTx(_ context.Context, params domain.CancelOrderParams) (domain.CancelOrderResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	order, exists := m.orders[params.OrderID]
	if !exists {
		return domain.CancelOrderResult{}, domain.ErrOrderNotFound
	}

	if order.Status == "CANCELLED" || order.Status == "EXPIRED" {
		return domain.CancelOrderResult{
			OrderID:     order.ID,
			AlreadyDone: true,
			Status:      order.Status,
			Message:     fmt.Sprintf("don hang da o trang thai %s truoc do", order.Status),
		}, nil
	}

	if order.Status == "PAID" || order.Status == "ISSUED" {
		return domain.CancelOrderResult{
			OrderID:     order.ID,
			AlreadyDone: true,
			Status:      order.Status,
			Message:     "don hang da thanh toan thanh cong (PAID), khong the huy",
		}, nil
	}

	order.Status = "CANCELLED"
	m.orders[order.ID] = order

	for id, p := range m.payments {
		if p.OrderID == order.ID {
			p.Status = domain.StatusFailed
			m.payments[id] = p
		}
	}

	now := time.Now().UTC()
	outboxEvent := map[string]any{
		"aggregate_type": "order",
		"aggregate_id":   order.ID,
		"routing_key":    "hold.released",
		"payload": domain.OutboxHoldReleasedPayload{
			OrderID:    order.ID,
			EventID:    order.EventID,
			Reason:     params.Reason,
			ReleasedAt: now,
		},
		"trace_id":   params.TraceID,
		"created_at": now,
	}
	m.outbox = append(m.outbox, outboxEvent)

	return domain.CancelOrderResult{
		OrderID:         order.ID,
		AlreadyDone:     false,
		HoldsReleased:   1,
		TicketsReturned: 1,
		Status:          "CANCELLED",
		Message:         "huy don thanh cong, da tra kho ve va phat outbox",
	}, nil
}

// GetOutbox tra ve ban sao danh sach su kien outbox da duoc ghi nhan (ho tro kiem thu).
func (m *MemoryRepository) GetOutbox() []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	res := make([]map[string]any, len(m.outbox))
	copy(res, m.outbox)
	return res
}

// ListCancelledEventsWithRefundableOrders khop Postgres (EV-154).
func (m *MemoryRepository) ListCancelledEventsWithRefundableOrders(_ context.Context, limit int) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := map[string]bool{}
	var ids []string
	for _, o := range m.orders {
		if m.eventStatus[o.EventID] != domain.EventStatusCancelled || seen[o.EventID] {
			continue
		}
		if !m.sweepableLocked(o.ID) {
			continue
		}
		if o.Status == "PAID" || o.Status == "ISSUED" || o.Status == "REFUNDING" {
			seen[o.EventID] = true
			ids = append(ids, o.EventID)
		}
	}
	sort.Strings(ids)
	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

// sweepableLocked: don chua vuot so lan tu dong va da qua moc thu lai (khop dieu kien SQL cua Postgres).
func (m *MemoryRepository) sweepableLocked(orderID string) bool {
	if m.refundAttempts[orderID] >= domain.MaxAutoRefundAttempts {
		return false
	}
	ra, ok := m.refundRetryAfter[orderID]
	return !ok || !ra.After(m.now())
}

// GetPaidOrdersByEvent lay danh sach cac don hang o trang thai PAID, ISSUED hoac REFUNDING cua mot su kien de hoan tien (EV-154 / EVF-74).
func (m *MemoryRepository) GetPaidOrdersByEvent(_ context.Context, eventID string, limit int) ([]domain.RefundOrderInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var results []domain.RefundOrderInfo
	for _, order := range m.orders {
		if order.EventID == eventID && (order.Status == "PAID" || order.Status == "ISSUED" || order.Status == "REFUNDING") {
			info := domain.RefundOrderInfo{
				OrderID:    order.ID,
				EventID:    order.EventID,
				IdentityID: order.IdentityID,
				Status:     order.Status,
				TotalCents: order.TotalCents,
				Currency:   order.Currency,
				CreatedAt:  order.CreatedAt,
				UpdatedAt:  order.UpdatedAt,

				RefundAttempts:   m.refundAttempts[order.ID],
				RefundRetryAfter: m.refundRetryAfter[order.ID],
			}

			// Tim payment tuong ung neu co
			for _, p := range m.payments {
				if p.OrderID == order.ID {
					info.PaymentID = p.ID
					info.Provider = p.Provider
					info.ProviderTxnID = p.ProviderTxnID
					break
				}
			}

			results = append(results, info)
		}
	}

	// Khop ORDER BY cua Postgres: don REFUNDING (da thu, cong loi) xep sau PAID/ISSUED de mot lo
	// toan don loi khong chan cac don chua thu phia sau (EV-154).
	sort.SliceStable(results, func(i, j int) bool {
		ri, rj := results[i].Status == "REFUNDING", results[j].Status == "REFUNDING"
		if ri != rj {
			return !ri
		}
		xi := results[i].RefundAttempts >= domain.MaxAutoRefundAttempts
		xj := results[j].RefundAttempts >= domain.MaxAutoRefundAttempts
		if xi != xj {
			return !xi
		}
		if !results[i].RefundRetryAfter.Equal(results[j].RefundRetryAfter) {
			return results[i].RefundRetryAfter.Before(results[j].RefundRetryAfter)
		}
		return results[i].CreatedAt.Before(results[j].CreatedAt)
	})

	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	return results, nil
}

// MarkOrderRefundingTx gianh quyen hoan tien don (lease), khop Postgres (EV-154).
func (m *MemoryRepository) MarkOrderRefundingTx(_ context.Context, orderID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	order, exists := m.orders[orderID]
	if !exists {
		return "", domain.ErrOrderNotFound
	}

	if order.Status == "REFUNDED" {
		return "", domain.ErrAlreadyRefunded
	}
	if order.Status != "PAID" && order.Status != "ISSUED" && order.Status != "REFUNDING" {
		return "", domain.ErrOrderNotRefundable
	}
	now := m.now()
	if until, held := m.refundClaims[orderID]; held && until.After(now) {
		return "", domain.ErrRefundInProgress
	}

	order.Status = "REFUNDING"
	order.UpdatedAt = now
	m.orders[orderID] = order
	m.refundClaims[orderID] = now.Add(memoryRefundClaimLease)
	return m.refundGatewayTxn[orderID], nil
}

// RecordRefundGatewaySuccess khop Postgres (EV-154).
func (m *MemoryRepository) RecordRefundGatewaySuccess(_ context.Context, orderID, refundTxnID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.orders[orderID]; ok && o.Status == "REFUNDING" {
		m.refundGatewayTxn[orderID] = refundTxnID
	}
	return nil
}

// ProcessRefundSuccessTx cap nhat trang thai orders -> REFUNDED, payments -> REFUNDED trong mot transaction (Quy tac 1).
func (m *MemoryRepository) ProcessRefundSuccessTx(_ context.Context, params domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	order, exists := m.orders[params.OrderID]
	if !exists {
		return domain.ProcessRefundResult{}, domain.ErrOrderNotFound
	}

	// Idempotent: neu don da o trang thai REFUNDED truoc do
	if order.Status == "REFUNDED" {
		return domain.ProcessRefundResult{
			OrderID:         order.ID,
			PaymentID:       params.PaymentID,
			AlreadyDone:     true,
			TicketsRefunded: 1,
			Status:          "REFUNDED",
			Message:         "don hang da duoc hoan tien truoc do (idempotent)",
		}, nil
	}

	now := m.now()
	order.Status = "REFUNDED"
	delete(m.refundClaims, order.ID)
	order.UpdatedAt = now
	m.orders[order.ID] = order

	// Cap nhat payment
	for id, p := range m.payments {
		if p.OrderID == order.ID || (params.PaymentID != "" && p.ID == params.PaymentID) {
			p.Status = domain.StatusRefunded
			if p.RawPayload == nil {
				p.RawPayload = make(map[string]any)
			}
			p.RawPayload["refund_txn_id"] = params.RefundTxnID
			p.RawPayload["refund_reason"] = params.Reason
			p.RawPayload["refunded_at"] = now.Format(time.RFC3339)
			m.payments[id] = p
		}
	}

	// Ghi nhan outbox event payment.refunded
	outboxEvent := map[string]any{
		"aggregate_type": "payment",
		"aggregate_id":   order.ID,
		"routing_key":    "payment.refunded",
		"payload": domain.OutboxPaymentRefundedPayload{
			OrderID:     order.ID,
			EventID:     order.EventID,
			IdentityID:  order.IdentityID,
			PaymentID:   params.PaymentID,
			Provider:    string(params.Provider),
			RefundTxnID: params.RefundTxnID,
			AmountCents: params.AmountCents,
			Currency:    order.Currency,
			Reason:      params.Reason,
			RefundedAt:  now,
		},
		"trace_id":   params.TraceID,
		"created_at": now,
	}
	m.outbox = append(m.outbox, outboxEvent)

	return domain.ProcessRefundResult{
		OrderID:         order.ID,
		PaymentID:       params.PaymentID,
		AlreadyDone:     false,
		TicketsRefunded: 1,
		Status:          "REFUNDED",
		Message:         "hoan tien thanh cong, da cap nhat trang thai va phat outbox",
	}, nil
}

// ProcessRefundFailedTx ghi nhan trang thai hoan tien that bai hoac can retry.
func (m *MemoryRepository) ProcessRefundFailedTx(_ context.Context, orderID string, paymentID string, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.refundClaims, orderID)
	if o, ok := m.orders[orderID]; ok && o.Status == "REFUNDING" {
		// Khop Postgres: 2, 4, 8... phut, toi da 1 gio (EV-154).
		n := m.refundAttempts[orderID]
		backoff := time.Hour
		if n < 5 {
			backoff = (2 * time.Minute) << n
		}
		m.refundAttempts[orderID] = n + 1
		m.refundRetryAfter[orderID] = m.now().Add(backoff)
	}

	for id, p := range m.payments {
		if p.OrderID == orderID || (paymentID != "" && p.ID == paymentID) {
			if p.RawPayload == nil {
				p.RawPayload = make(map[string]any)
			}
			p.RawPayload["refund_last_error"] = reason
			p.RawPayload["refund_attempt_at"] = m.now().Format(time.RFC3339)
			m.payments[id] = p
		}
	}
	return nil
}
