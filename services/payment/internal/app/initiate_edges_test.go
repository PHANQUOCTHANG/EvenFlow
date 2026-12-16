package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

type constID string

func (c constID) NewID() string { return string(c) }

func heldOrder() domain.OrderView {
	return domain.OrderView{ID: "ord-1", EventID: "ev-1", IdentityID: "usr-1", Status: "HELD", TotalCents: 9000, Currency: "VND",
		ExpiresAt: time.Now().Add(time.Hour)}
}

func initIn() app.InitiatePaymentInput {
	return app.InitiatePaymentInput{IdentityID: "usr-1", EventID: "ev-1", OrderID: "ord-1", AmountCents: 9000, Method: domain.ProviderSandbox}
}

func initUC(repo *scriptRepo, gw *scriptGW) *app.InitiatePaymentUseCase {
	gw.provider = domain.ProviderSandbox
	return app.NewInitiatePaymentUseCase(repo, scriptReg{gw: gw}, nil, constID("pay-new"), discardLog())
}

func TestInitiate_GatewayFailure_NothingPersisted(t *testing.T) {
	persisted := false
	repo := &scriptRepo{
		getOrder:      func(string) (domain.OrderView, error) { return heldOrder(), nil },
		createPending: func(domain.Payment) error { persisted = true; return nil },
	}
	gw := &scriptGW{initiate: func(port.PaymentRequest) (port.PaymentResult, error) { return port.PaymentResult{}, errInfra }}
	_, err := initUC(repo, gw).Execute(context.Background(), initIn())
	if !errors.Is(err, domain.ErrGatewayCommunication) || persisted {
		t.Fatalf("err=%v persisted=%v", err, persisted)
	}
}

func TestInitiate_PersistFailure_Propagated(t *testing.T) {
	repo := &scriptRepo{
		getOrder:      func(string) (domain.OrderView, error) { return heldOrder(), nil },
		createPending: func(domain.Payment) error { return errInfra },
	}
	gw := &scriptGW{initiate: func(port.PaymentRequest) (port.PaymentResult, error) {
		return port.PaymentResult{RedirectURL: "https://pay.example/x", ProviderTxnID: "t1"}, nil
	}}
	out, err := initUC(repo, gw).Execute(context.Background(), initIn())
	if !errors.Is(err, errInfra) || out.RedirectURL != "" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestInitiate_Success_DefaultsCurrencyFromOrderAndPersistsPending(t *testing.T) {
	var saved domain.Payment
	order := heldOrder()
	order.Currency = ""
	repo := &scriptRepo{
		getOrder:      func(string) (domain.OrderView, error) { return order, nil },
		createPending: func(p domain.Payment) error { saved = p; return nil },
	}
	gw := &scriptGW{initiate: func(r port.PaymentRequest) (port.PaymentResult, error) {
		if r.Currency != "VND" || r.PaymentID != "pay-new" {
			return port.PaymentResult{}, errors.New("unexpected request")
		}
		return port.PaymentResult{RedirectURL: "https://pay.example/x", ProviderTxnID: "t1"}, nil
	}}
	out, err := initUC(repo, gw).Execute(context.Background(), initIn())
	if err != nil || out.PaymentID != "pay-new" || out.RedirectURL != "https://pay.example/x" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if saved.Status != domain.StatusPending || saved.AmountCents != 9000 || saved.Currency != "VND" || saved.ProviderTxnID != "t1" {
		t.Fatalf("saved payment = %+v", saved)
	}
}

func TestInitiate_UnknownGateway_And_OrderLookupError(t *testing.T) {
	repo := &scriptRepo{getOrder: func(string) (domain.OrderView, error) { return heldOrder(), nil }}
	uc := app.NewInitiatePaymentUseCase(repo, scriptReg{err: domain.ErrUnsupportedProvider}, nil, constID("p"), discardLog())
	if _, err := uc.Execute(context.Background(), initIn()); !errors.Is(err, domain.ErrUnsupportedProvider) {
		t.Fatalf("want ErrUnsupportedProvider, got %v", err)
	}
	repo = &scriptRepo{getOrder: func(string) (domain.OrderView, error) { return domain.OrderView{}, domain.ErrOrderNotFound }}
	if _, err := initUC(repo, &scriptGW{}).Execute(context.Background(), initIn()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("want ErrOrderNotFound, got %v", err)
	}
}

func TestInitiate_EventMismatch_IsInvalidInput(t *testing.T) {
	repo := &scriptRepo{getOrder: func(string) (domain.OrderView, error) { return heldOrder(), nil }}
	in := initIn()
	in.EventID = "other-event"
	if _, err := initUC(repo, &scriptGW{}).Execute(context.Background(), in); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

// A PAYMENT_PENDING order whose existing payment cannot be re-initiated must be rejected as not held.
func TestInitiate_PaymentPending_ReinitFails_OrderNotHeld(t *testing.T) {
	order := heldOrder()
	order.Status = "PAYMENT_PENDING"
	repo := &scriptRepo{
		getOrder: func(string) (domain.OrderView, error) { return order, nil },
		getPaymentByOrder: func(string) (domain.Payment, error) {
			return domain.Payment{ID: "pay-old", Provider: domain.ProviderSandbox}, nil
		},
	}
	gw := &scriptGW{initiate: func(port.PaymentRequest) (port.PaymentResult, error) { return port.PaymentResult{}, errInfra }}
	if _, err := initUC(repo, gw).Execute(context.Background(), initIn()); !errors.Is(err, domain.ErrOrderNotHeld) {
		t.Fatalf("want ErrOrderNotHeld, got %v", err)
	}
}
