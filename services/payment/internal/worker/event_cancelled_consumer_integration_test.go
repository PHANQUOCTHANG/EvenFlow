//go:build integration

package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/eventflow/eventflow/libs/go/mq"
	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/payment/internal/app"
)

// chanRefunder bao moi lan goi qua kenh; lan dau loi theo failFirst.
type chanRefunder struct {
	mu        sync.Mutex
	failFirst bool
	calls     chan app.RefundCancelledEventInput
}

func (c *chanRefunder) Execute(_ context.Context, in app.RefundCancelledEventInput) (app.RefundCancelledEventOutput, error) {
	c.mu.Lock()
	fail := c.failFirst
	c.failFirst = false
	c.mu.Unlock()
	c.calls <- in
	if fail {
		return app.RefundCancelledEventOutput{}, errors.New("cong thanh toan tam loi")
	}
	return app.RefundCancelledEventOutput{EventID: in.EventID}, nil
}

// EV-154 voi RabbitMQ that: event-service phat event.cancelled vao event.events -> hang
// payment.event-cancelled.q -> handler goi hoan tien. Lan loi dau phai di hang tre
// payment.event-cancelled.retry (khong mat, khong vao DLQ).
func TestEventCancelled_RabbitMQThat(t *testing.T) {
	conn, err := amqp.Dial(testx.RabbitMQ(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	// Dung khai bao nhu payment main; khai bao lai (nhu event-service) phai idempotent.
	all := mq.Merge(mq.EventTopology(), mq.PaymentTopology(), mq.PaymentRefundTopology())
	for i := 0; i < 2; i++ {
		if err := mq.Declare(ch, all); err != nil {
			t.Fatalf("declare lan %d: %v", i+1, err)
		}
	}
	pub, err := mq.NewPublisher(ch)
	if err != nil {
		t.Fatal(err)
	}
	consumeCh, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	forwardCh, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	forwardPub, err := mq.NewPublisher(forwardCh)
	if err != nil {
		t.Fatal(err)
	}

	r := &chanRefunder{failFirst: true, calls: make(chan app.RefundCancelledEventInput, 4)}
	h := NewEventCancelledHandler(r, discardLog())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- mq.Consume(ctx, consumeCh, forwardPub, EventCancelledConsumerConfig(), h.Handle) }()

	eventID := uuid.NewString()
	body := []byte(`{"event_id":"` + eventID + `","event_title":"Show","cancelled_at":"2026-12-17T10:00:00Z","status":"CANCELLED"}`)
	if err := pub.Publish(ctx, mq.EventExchange, mq.EventCancelledKey, mq.Message{
		Body: body, ContentType: "application/json", MessageID: "outbox-1",
	}); err != nil {
		t.Fatalf("publish event.cancelled: %v", err)
	}

	select {
	case in := <-r.calls:
		if in.EventID != eventID {
			t.Fatalf("event_id = %s, muon %s", in.EventID, eventID)
		}
	case <-ctx.Done():
		t.Fatal("payment khong nhan duoc event.cancelled")
	}

	// Lan dau loi -> message nam o hang tre (TTL 60s), khong o DLQ.
	deadline := time.Now().Add(10 * time.Second)
	for {
		q, err := ch.QueueDeclarePassive("payment.event-cancelled.retry", true, false, false, false, nil)
		if err != nil {
			t.Fatalf("doc hang retry: %v", err)
		}
		if q.Messages == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hang retry co %d message, muon 1", q.Messages)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if q, err := ch.QueueDeclarePassive(mq.PaymentDeadLetterQueue, true, false, false, false, nil); err != nil || q.Messages != 0 {
		t.Fatalf("DLQ phai rong: %+v err=%v", q, err)
	}

	// Het TTL hang tre -> quay lai payment.event-cancelled.q, lan 2 thanh cong.
	select {
	case in := <-r.calls:
		if in.EventID != eventID {
			t.Fatalf("lan 2 event_id = %s", in.EventID)
		}
	case <-ctx.Done():
		t.Fatal("message khong quay lai tu hang tre")
	}

	cancel()
	<-done
}
