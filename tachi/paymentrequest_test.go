package tachi

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestPaymentRequestService_Get(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_paymentRequest", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "id", "9796")
		_, _ = io.WriteString(w, `{"request_id":"9796","payee":"e7ab","amount":400,"expiry_height":1935619,"memo":"e2e C","created_height":1934903,"status":"paid","closed_height":1934906,"paid_tx":"b9fd","payer":"d613","paid_amount":400}`)
	})
	got, _, err := ts.client.PaymentRequest.Get(context.Background(), "9796")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != "paid" || got.PaidTx != "b9fd" || got.PaidAmount != 400 || got.ExpiryHeight != 1935619 {
		t.Errorf("got %+v", got)
	}
}

func TestPaymentRequestService_List(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_listPaymentRequests", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "payee", "e7ab")
		testQueryParam(t, r, "limit", "2")
		testQueryParam(t, r, "offset", "4")
		_, _ = io.WriteString(w, `{"payment_requests":[{"request_id":"f91a","payee":"e7ab","amount":300,"status":"cancelled","closed_height":1934896}],"total":1000,"total_capped":true}`)
	})
	got, _, err := ts.client.PaymentRequest.List(context.Background(), "e7ab", &ListPaymentRequestsOptions{Limit: 2, Offset: 4})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.Total != 1000 || !got.TotalCapped || len(got.PaymentRequests) != 1 || got.PaymentRequests[0].Status != "cancelled" {
		t.Errorf("got %+v", got)
	}
}
