package rabbitmq

import (
	"context"
	"errors"
	"testing"

	"github.com/eventflow/eventflow/libs/go/mq"
)

// Moi loai su kien: JSON hong (poison pill) hoac payload khong hop le deu la loi vinh vien,
// chuyen thang DLQ thay vi retry vo han.
func TestConsumer_PoisonPillVaPayloadKhongHopLeLaLoiVinhVien(t *testing.T) {
	consumer, email, sms, _ := setupConsumerTest()
	for _, key := range []string{"order.paid", "ticket.issued", "ticketing.ticket.issued", "payment.refunded"} {
		t.Run(key+"/json hong", func(t *testing.T) {
			err := consumer.HandleDelivery(context.Background(), mq.Delivery{RoutingKey: key, Body: []byte("{{khong phai json")})
			if !errors.Is(err, mq.ErrPermanent) {
				t.Fatalf("muon ErrPermanent, nhan %v", err)
			}
		})
		t.Run(key+"/payload rong", func(t *testing.T) {
			err := consumer.HandleDelivery(context.Background(), mq.Delivery{RoutingKey: key, Body: []byte(`{}`)})
			if !errors.Is(err, mq.ErrPermanent) {
				t.Fatalf("payload thieu truong bat buoc phai ErrPermanent, nhan %v", err)
			}
		})
	}
	if len(email.GetSentEmails()) != 0 || len(sms.GetSentSMS()) != 0 {
		t.Fatal("message loi khong duoc gui thong bao nao")
	}
}
