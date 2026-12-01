package tachi

import (
	"context"
	"net/url"
	"strconv"
)

// PaymentRequestService groups the on-chain payment request lookups.
type PaymentRequestService service

// PaymentRequestResponse is one on-chain payment request.
type PaymentRequestResponse struct {
	// RequestID is the hash of the payment_request tx that opened it.
	RequestID string `json:"request_id"`
	// Payee is the x-only pubkey the request pays.
	Payee string `json:"payee"`
	// Amount is the requested amount, in sats.
	Amount int64 `json:"amount"`
	// ExpiryHeight is the last height it can be paid at; 0 never expires.
	ExpiryHeight int64 `json:"expiry_height"`
	// Memo is the payee's note. Untrusted user data: show it as text only.
	Memo string `json:"memo"`
	// CreatedHeight is the height the request was opened at.
	CreatedHeight int64 `json:"created_height"`
	// Status is open, paid, cancelled or expired, as of the next block.
	Status string `json:"status"`
	// ClosedHeight is the height it was paid or cancelled at.
	ClosedHeight int64 `json:"closed_height,omitempty"`
	// PaidTx is the hash of the tx that paid it.
	PaidTx string `json:"paid_tx,omitempty"`
	// Payer is the x-only pubkey that paid it. Anyone can pay an open request, so a
	// payee that needs a specific payer must check this.
	Payer string `json:"payer,omitempty"`
	// PaidAmount is what the paying tx sent the payee, in sats.
	PaidAmount int64 `json:"paid_amount,omitempty"`
}

// ListPaymentRequestsResponse is returned by PaymentRequestService.List.
type ListPaymentRequestsResponse struct {
	// PaymentRequests is the page of requests, oldest first.
	PaymentRequests []PaymentRequestResponse `json:"payment_requests"`
	// Total is how many requests the payee has opened. The daemon counts at
	// most 1,000 (or to the end of the page, whichever is later); when more
	// remain, TotalCapped is true and Total is a lower bound.
	Total int `json:"total"`
	// TotalCapped is true when Total stopped counting before the end.
	TotalCapped bool `json:"total_capped"`
}

// ListPaymentRequestsOptions configures PaymentRequestService.List.
type ListPaymentRequestsOptions struct {
	// Limit is the page size (default 50, max 500).
	Limit int
	// Offset is how many requests to skip.
	Offset int
}

// Get returns a payment request by its ID (the 32-byte hex hash of the
// payment_request tx). An unknown ID is a 404 *ErrorResponse.
func (s *PaymentRequestService) Get(ctx context.Context, id string) (*PaymentRequestResponse, *Response, error) {
	var out PaymentRequestResponse
	resp, err := s.client.get(ctx, "tachi_paymentRequest", url.Values{"id": {id}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// List returns the payment requests opened by payee (an x-only or
// compressed pubkey hex, or a taproot address), oldest first. opts may be nil.
func (s *PaymentRequestService) List(ctx context.Context, payee string, opts *ListPaymentRequestsOptions) (*ListPaymentRequestsResponse, *Response, error) {
	q := url.Values{"payee": {payee}}
	if opts != nil {
		if opts.Limit > 0 {
			q.Set("limit", strconv.Itoa(opts.Limit))
		}
		if opts.Offset > 0 {
			q.Set("offset", strconv.Itoa(opts.Offset))
		}
	}
	var out ListPaymentRequestsResponse
	resp, err := s.client.get(ctx, "tachi_listPaymentRequests", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}
