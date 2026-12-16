package mq

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Duong loi cua consumer/publisher/Declare: broker tu choi, ack that bai, huy ctx
// giua chung. Moi truong hop phai khong lam mat message (nack requeue) va tra loi
// de process supervisor khoi dong lai.

// failingAck ghi lai Nack va co the lam Ack that bai.
type failingAck struct {
	mu      sync.Mutex
	ackErr  error
	acks    int
	nacks   int
	requeue int
}

func (a *failingAck) Ack(uint64, bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acks++
	return a.ackErr
}

func (a *failingAck) Nack(_ uint64, _ bool, requeue bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nacks++
	if requeue {
		a.requeue++
	}
	return nil
}

func (a *failingAck) Reject(_ uint64, requeue bool) error { return a.Nack(0, false, requeue) }

// errConsumeChannel tra loi o Qos hoac Consume.
type errConsumeChannel struct {
	qosErr, consumeErr error
	cancelled          bool
}

func (c *errConsumeChannel) Qos(int, int, bool) error { return c.qosErr }
func (c *errConsumeChannel) Consume(string, string, bool, bool, bool, bool, amqp.Table) (<-chan amqp.Delivery, error) {
	return nil, c.consumeErr
}
func (c *errConsumeChannel) Cancel(string, bool) error { c.cancelled = true; return nil }

func TestConsume_ThamSoKhongHopLeBiTuChoiTruocKhiDungBroker(t *testing.T) {
	h := func(context.Context, Delivery) error { return nil }
	pf := newFakePubChannel()
	pub := newPublisherWith(pf, pf.returns)

	if err := Consume(context.Background(), nil, pub, ConsumerConfig{}, h); err == nil ||
		!strings.Contains(err.Error(), "Queue") {
		t.Errorf("thieu Queue phai bao loi cau hinh, nhan %v", err)
	}
	cfg := wiringConfig()
	for name, call := range map[string]func() error{
		"kenh nil":      func() error { return Consume(context.Background(), nil, pub, cfg, h) },
		"publisher nil": func() error { return Consume(context.Background(), &amqp.Channel{}, nil, cfg, h) },
		"handler nil":   func() error { return Consume(context.Background(), &amqp.Channel{}, pub, cfg, nil) },
	} {
		if err := call(); err == nil {
			t.Errorf("%s: phai bao loi", name)
		}
	}
}

func TestConsume_QosHoacConsumeLoiThiTraLoiCoTenHang(t *testing.T) {
	pf := newFakePubChannel()
	pub := newPublisherWith(pf, pf.returns)
	h := func(context.Context, Delivery) error { return nil }
	boom := errors.New("channel closed")

	err := consume(context.Background(), &errConsumeChannel{qosErr: boom}, pub, wiringConfig(), h)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "ai.chat.q") {
		t.Errorf("qos: %v", err)
	}
	ch := &errConsumeChannel{consumeErr: boom}
	err = consume(context.Background(), ch, pub, wiringConfig(), h)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "ai.chat.q") {
		t.Errorf("consume: %v", err)
	}
	if ch.cancelled {
		t.Error("Consume that bai thi khong co consumer de Cancel")
	}
	if err := consume(context.Background(), &errConsumeChannel{}, pub, ConsumerConfig{}, h); err == nil {
		t.Error("cau hinh sai phai bi tu choi o consume")
	}
}

func TestHandleDelivery_LoiKhiDangTat_NackRequeueKhongPublish(t *testing.T) {
	ack := &failingAck{}
	pf := newFakePubChannel()
	ctx, cancel := context.WithCancel(context.Background())

	err := handleDelivery(ctx, newPublisherWith(pf, pf.returns), wiringConfig(),
		func(context.Context, Delivery) error { cancel(); return errors.New("bi ngat") },
		amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte("x")})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mong boc context.Canceled, nhan %v", err)
	}
	if ack.nacks != 1 || ack.requeue != 1 || ack.acks != 0 {
		t.Errorf("phai nack requeue de khong mat message: %+v", ack)
	}
	if len(pf.published) != 0 {
		t.Errorf("dang tat thi khong duoc publish retry/DLQ: %v", pf.targets)
	}
}

func TestHandleDelivery_PublishRetryLoi_NackRequeueVaTraLoi(t *testing.T) {
	ack := &failingAck{}
	pf := newFakePubChannel()
	boom := errors.New("broker nack")
	pf.onPublish = func(*fakePubChannel, string, string, amqp.Publishing) (confirmation, error) {
		return nil, boom
	}

	cfg := wiringConfig()
	cfg.MaxAttempts = 3 // handleDelivery nhan cau hinh da validate
	err := handleDelivery(context.Background(), newPublisherWith(pf, pf.returns), cfg,
		func(context.Context, Delivery) error { return errors.New("tam thoi") },
		amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte("x")})

	if !errors.Is(err, boom) {
		t.Fatalf("mong loi publish duoc boc, nhan %v", err)
	}
	if !strings.Contains(err.Error(), "ai.retry") {
		t.Errorf("loi phai nhac exchange dich: %v", err)
	}
	if ack.acks != 0 || ack.requeue != 1 {
		t.Errorf("publish loi: khong ack, phai nack requeue: %+v", ack)
	}
}

func TestHandleDelivery_AckLoiThiTraLoi(t *testing.T) {
	ackErr := errors.New("channel closed")
	ack := &failingAck{ackErr: ackErr}
	pf := newFakePubChannel()

	err := handleDelivery(context.Background(), newPublisherWith(pf, pf.returns), wiringConfig(),
		func(context.Context, Delivery) error { return nil },
		amqp.Delivery{Acknowledger: ack, DeliveryTag: 1})
	if !errors.Is(err, ackErr) || !strings.Contains(err.Error(), "ai.chat.q") {
		t.Errorf("ack that bai phai tra loi co ten hang, nhan %v", err)
	}
}

func TestAttemptOf_UintTran(t *testing.T) {
	if got := attemptOf(amqp.Table{AttemptHeader: uint(2)}); got != 2 {
		t.Errorf("uint(2) = %d", got)
	}
	if got := attemptOf(amqp.Table{AttemptHeader: ^uint(0)}); got != 1 {
		t.Errorf("uint tran phai coi la 1, nhan %d", got)
	}
}

func TestPublisher_LoiPublishKenhConMo_KhongPhaiErrClosed(t *testing.T) {
	pf := newFakePubChannel()
	boom := errors.New("frame too large")
	pf.onPublish = func(*fakePubChannel, string, string, amqp.Publishing) (confirmation, error) {
		return nil, boom
	}
	err := newPublisherWith(pf, pf.returns).Publish(context.Background(), "ex", "k", Message{Body: []byte("x")})
	if !errors.Is(err, boom) {
		t.Fatalf("mong loi goc, nhan %v", err)
	}
	if errors.Is(err, ErrClosed) {
		t.Error("kenh con mo thi loi khong duoc la ErrClosed")
	}
}

func TestPublisher_CtxDaHuyKhongGuiGi(t *testing.T) {
	pf := newFakePubChannel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := newPublisherWith(pf, pf.returns).Publish(ctx, "ex", "k", Message{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("mong context.Canceled, nhan %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	if len(pf.published) != 0 {
		t.Error("ctx da huy thi khong duoc publish")
	}
}

func TestDeclare_LoiBindingCoTenDoiTuong(t *testing.T) {
	sentinel := errors.New("NOT_FOUND")
	topo := Topology{
		Exchanges: []Exchange{{Name: "ex", Kind: "direct", Durable: true}},
		Queues:    []Queue{{Name: "q", Durable: true}},
		Bindings:  []Binding{{Source: "ex", Destination: "q", RoutingKey: "rk"}},
	}
	f := &fakeDeclarer{failOn: "q", failOp: "bind", err: sentinel}
	err := Declare(f, topo)
	if !errors.Is(err, sentinel) {
		t.Fatalf("mong loi goc, nhan %v", err)
	}
	for _, want := range []string{"q", "ex", "rk"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("loi thieu %q: %v", want, err)
		}
	}
}
