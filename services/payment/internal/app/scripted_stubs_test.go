package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

var errInfra = errors.New("infra down")

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// scriptRepo is a port.PaymentRepository whose behaviour is set per test via function fields.
// Calling a method a test did not script panics (nil embedded interface), which flags unexpected I/O.
type scriptRepo struct {
	port.PaymentRepository

	getOrder          func(string) (domain.OrderView, error)
	getPayment        func(string) (domain.Payment, error)
	getPaymentByOrder func(string) (domain.Payment, error)
	createPending     func(domain.Payment) error
	success           func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error)
	failed            func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error)
	saveInbox         func(domain.PaymentInboxItem) (int64, error)
	pendingInbox      func(limit, maxAttempts int) ([]domain.PaymentInboxItem, error)
	markProcessed     func(id int64) error
	incAttempts       func(id int64) error
	staleInbox        func(olderThan time.Duration, limit int) ([]domain.StaleInboxRecord, error)
	staleOrders       func(olderThan time.Duration, limit int) ([]domain.StaleOrderInfo, error)
	cancelTx          func(domain.CancelOrderParams) (domain.CancelOrderResult, error)
	paidByEvent       func(eventID string, limit int) ([]domain.RefundOrderInfo, error)
	markRefunding     func(orderID string) error
	refundOK          func(domain.ProcessRefundParams) (domain.ProcessRefundResult, error)
	refundFailed      func(orderID, paymentID, reason string) error
}

func (r *scriptRepo) GetOrder(_ context.Context, id string) (domain.OrderView, error) {
	return r.getOrder(id)
}
func (r *scriptRepo) GetPayment(_ context.Context, id string) (domain.Payment, error) {
	return r.getPayment(id)
}
func (r *scriptRepo) GetPaymentByOrder(_ context.Context, id string) (domain.Payment, error) {
	return r.getPaymentByOrder(id)
}
func (r *scriptRepo) CreatePaymentAndMarkPending(_ context.Context, p domain.Payment) error {
	return r.createPending(p)
}
func (r *scriptRepo) ProcessPaymentSuccessTx(_ context.Context, p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
	return r.success(p)
}
func (r *scriptRepo) ProcessPaymentFailedTx(_ context.Context, p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
	return r.failed(p)
}
func (r *scriptRepo) SavePaymentInbox(_ context.Context, i domain.PaymentInboxItem) (int64, error) {
	return r.saveInbox(i)
}
func (r *scriptRepo) GetPendingPaymentInbox(_ context.Context, l, m int) ([]domain.PaymentInboxItem, error) {
	return r.pendingInbox(l, m)
}
func (r *scriptRepo) MarkPaymentInboxProcessed(_ context.Context, id int64, _ time.Time) error {
	return r.markProcessed(id)
}
func (r *scriptRepo) IncrementPaymentInboxAttempts(_ context.Context, id int64) error {
	return r.incAttempts(id)
}
func (r *scriptRepo) GetStalePaymentInbox(_ context.Context, o time.Duration, l int) ([]domain.StaleInboxRecord, error) {
	return r.staleInbox(o, l)
}
func (r *scriptRepo) GetStalePendingOrders(_ context.Context, o time.Duration, l int) ([]domain.StaleOrderInfo, error) {
	return r.staleOrders(o, l)
}
func (r *scriptRepo) ProcessOrderCancellationTx(_ context.Context, p domain.CancelOrderParams) (domain.CancelOrderResult, error) {
	return r.cancelTx(p)
}
func (r *scriptRepo) GetPaidOrdersByEvent(_ context.Context, e string, l int) ([]domain.RefundOrderInfo, error) {
	return r.paidByEvent(e, l)
}
func (r *scriptRepo) MarkOrderRefundingTx(_ context.Context, id string) (string, error) {
	return "", r.markRefunding(id)
}
func (r *scriptRepo) RecordRefundGatewaySuccess(context.Context, string, string) error { return nil }
func (r *scriptRepo) ProcessRefundSuccessTx(_ context.Context, p domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
	return r.refundOK(p)
}
func (r *scriptRepo) ProcessRefundFailedTx(_ context.Context, o, p, reason string) error {
	return r.refundFailed(o, p, reason)
}

// scriptGW is a port.PaymentGateway scripted per test.
type scriptGW struct {
	provider domain.Provider
	initiate func(port.PaymentRequest) (port.PaymentResult, error)
	verify   func(map[string]string) (port.CallbackResult, error)
	query    func(domain.PaymentQueryRequest) (domain.PaymentQueryResult, error)
	refund   func(domain.PaymentRefundRequest) (domain.PaymentRefundResult, error)
}

func (g *scriptGW) Provider() domain.Provider { return g.provider }
func (g *scriptGW) InitiatePayment(_ context.Context, r port.PaymentRequest) (port.PaymentResult, error) {
	return g.initiate(r)
}
func (g *scriptGW) VerifyCallback(_ context.Context, p map[string]string) (port.CallbackResult, error) {
	return g.verify(p)
}
func (g *scriptGW) QueryPayment(_ context.Context, r domain.PaymentQueryRequest) (domain.PaymentQueryResult, error) {
	return g.query(r)
}
func (g *scriptGW) RefundPayment(_ context.Context, r domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
	return g.refund(r)
}

// scriptReg is a port.GatewayRegistry that returns gw for every provider unless err is set.
type scriptReg struct {
	gw  port.PaymentGateway
	err error
	def domain.Provider
}

func (r scriptReg) Get(domain.Provider) (port.PaymentGateway, error) { return r.gw, r.err }
func (r scriptReg) ListEnabled() []domain.PaymentMethodInfo          { return nil }
func (r scriptReg) DefaultProvider() domain.Provider                 { return r.def }
