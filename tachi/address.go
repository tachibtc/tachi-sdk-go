package tachi

import (
	"context"
	"net/url"
	"strconv"
)

// AddressService groups account-scoped endpoints: balance, nonce, VTXOs,
// transaction history, and pending mempool activity for a public key or
// taproot address.
type AddressService service

// AddressResponse is returned by AddressService.Get.
type AddressResponse struct {
	// Pubkey is the normalized 32-byte x-only public key hex for the queried address.
	Pubkey string `json:"pubkey"`
	// BalanceSat is the total unspent balance in satoshis summed across the address's VTXOs.
	BalanceSat int64 `json:"balance_sat"`
	// Nonce is the next expected nonce: the one the address's next EVM tx must carry.
	Nonce uint64 `json:"nonce"`
	// VTXOCount is the number of unspent VTXOs owned by the address.
	VTXOCount int `json:"vtxo_count"`
}

// Get returns account detail (balance, nonce, VTXO count) for a public key
// or taproot address (bc1p/tb1p/bcrt1p, or 32/33-byte hex).
func (s *AddressService) Get(ctx context.Context, address string) (*AddressResponse, *Response, error) {
	var out AddressResponse
	resp, err := s.client.get(ctx, "tachi_address", url.Values{"address": {address}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// VTXOItem is a single VTXO in an AddressService.VTXOs response.
type VTXOItem struct {
	// ID is the hex-encoded 32-byte VTXO identifier.
	ID string `json:"id"`
	// Owner is the hex-encoded owner public key authorized to spend this VTXO.
	Owner string `json:"owner"`
	// Amount is the VTXO value in satoshis.
	Amount int64 `json:"amount"`
	// Spent is true once this VTXO has been consumed by a confirmed transaction.
	Spent bool `json:"spent"`
	// Height is the block height at which this VTXO was created.
	Height int64 `json:"height"`
	// Script is the hex-encoded locking script associated with this VTXO.
	Script string `json:"script"`
	// Locked is true while this VTXO is bound to a vault and not freely spendable.
	Locked bool `json:"locked"`
	// VaultAddress is the bech32m P2TR vault address when Locked is true; empty otherwise.
	VaultAddress string `json:"vault_address,omitempty"`
	// BTCHeight is the Bitcoin L1 block height of the deposit that created
	// this VTXO; 0 when not a deposit or not yet populated.
	BTCHeight uint32 `json:"btc_height,omitempty"`
	// BTCTimestamp is the Bitcoin L1 block timestamp of the deposit that
	// created this VTXO; 0 when not a deposit or not yet populated.
	BTCTimestamp uint32 `json:"btc_timestamp,omitempty"`
}

// AddressVTXOsResponse is returned by AddressService.VTXOs.
type AddressVTXOsResponse struct {
	// Pubkey is the normalized 32-byte x-only public key hex the VTXOs are owned by.
	Pubkey string `json:"pubkey"`
	// VTXOs is the list of matching VTXOs (unspent by default, all when includeSpent=true).
	VTXOs []VTXOItem `json:"vtxos"`
	// Count is the number of entries returned in VTXOs.
	Count int `json:"count"`
}

// VTXOs returns VTXOs owned by address. By default only unspent VTXOs are
// returned; pass includeSpent=true for full history.
func (s *AddressService) VTXOs(ctx context.Context, address string, includeSpent bool) (*AddressVTXOsResponse, *Response, error) {
	q := url.Values{"address": {address}}
	if includeSpent {
		q.Set("include_spent", "true")
	}
	var out AddressVTXOsResponse
	resp, err := s.client.get(ctx, "tachi_addressVtxos", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// AddressTransactionsResponse is returned by AddressService.Transactions.
// Pagination is height-cursor based, same semantics as
// TxService.List's ListTransactionsResponse.
type AddressTransactionsResponse struct {
	// Pubkey is the normalized 32-byte x-only public key hex the transactions are filtered by.
	Pubkey string `json:"pubkey"`
	// Transactions is the page of decoded transactions involving Pubkey, ordered newest-first.
	Transactions []ListTransactionItem `json:"transactions"`
	// PageSize is the maximum number of transactions the caller asked the scanner to collect.
	PageSize int `json:"page_size"`
	// ScannedFromHeight is the highest block height included in this scan (inclusive).
	ScannedFromHeight int64 `json:"scanned_from_height"`
	// ScannedToHeight is the lowest block height included in this scan (inclusive).
	ScannedToHeight int64 `json:"scanned_to_height"`
	// NextBeforeHeight is the cursor to pass as BeforeHeight on the next call; nil once genesis is reached.
	NextBeforeHeight *int64 `json:"next_before_height,omitempty"`
}

// AddressTransactionsOptions configures AddressService.Transactions
// pagination.
type AddressTransactionsOptions struct {
	// BeforeHeight is the exclusive upper-bound block height; zero means
	// "start from the chain tip".
	BeforeHeight int64
	// PageSize is the max transactions to return (default 50, max 100).
	PageSize int
	// AfterHeight is the exclusive lower-bound block height: the scan stops
	// there. Zero means genesis.
	AfterHeight int64
	// Type keeps only txs of this type (transfer, deposit, evm_call, ...).
	Type string
}

// Transactions returns transactions involving address in descending height
// order, height-cursor paginated (chain opts.BeforeHeight on the previous
// response's NextBeforeHeight). The scan is bounded by a server-side time
// budget rather than a block cap, so a sparse address can return zero
// transactions along with a cursor to keep walking older blocks.
func (s *AddressService) Transactions(ctx context.Context, address string, opts *AddressTransactionsOptions) (*AddressTransactionsResponse, *Response, error) {
	q := url.Values{"address": {address}}
	if opts != nil {
		if opts.BeforeHeight > 0 {
			q.Set("before_height", strconv.FormatInt(opts.BeforeHeight, 10))
		}
		if opts.PageSize > 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
		if opts.AfterHeight > 0 {
			q.Set("after_height", strconv.FormatInt(opts.AfterHeight, 10))
		}
		setIf(q, "type", opts.Type)
	}
	var out AddressTransactionsResponse
	resp, err := s.client.get(ctx, "tachi_addressTransactions", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// BalanceResponse is returned by AddressService.Balance.
type BalanceResponse struct {
	// Pubkey is the normalized 32-byte x-only public key hex whose balance is reported.
	Pubkey string `json:"pubkey"`
	// BalanceSat is the total unspent balance in satoshis owned by Pubkey,
	// locked VTXOs included. AvailableSat is what the owner can spend now.
	BalanceSat int64 `json:"balance_sat"`
	// AvailableSat is unspent, unlocked, and not already being spent by a mempool tx.
	AvailableSat int64 `json:"available_sat"`
	// LockedSat is unspent but escrowed (vault or bridge lock).
	LockedSat int64 `json:"locked_sat"`
	// PendingOutSat is unlocked balance a mempool tx is spending.
	PendingOutSat int64 `json:"pending_out_sat"`
	// PendingInSat is mempool outputs paying Pubkey; not yet committed.
	PendingInSat int64 `json:"pending_in_sat"`
	// MempoolChecked is false when the mempool could not be read in full;
	// the pending fields are then partial.
	MempoolChecked bool `json:"mempool_checked"`
	// Height is the last block the node committed when it answered.
	//
	// AvailableSat through Height were added in daemon r14. An older daemon
	// omits them and they decode as zero, so Height == 0 means "not sent":
	// do not read AvailableSat == 0 as nothing spendable; fall back to
	// BalanceSat.
	Height int64 `json:"height"`
}

// Balance returns the total unspent balance for address in satoshis.
func (s *AddressService) Balance(ctx context.Context, address string) (*BalanceResponse, *Response, error) {
	var out BalanceResponse
	resp, err := s.client.get(ctx, "tachi_balance", url.Values{"address": {address}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// NonceResponse is returned by AddressService.Nonce.
type NonceResponse struct {
	// Address is the normalized public key hex the nonce was looked up for.
	Address string `json:"address"`
	// Nonce is the next expected nonce: sign the next EVM tx (TxDeploy/TxCall)
	// from Address with it. A key that has never sent an EVM tx reports 0.
	Nonce uint64 `json:"nonce"`
	// NextNonce is the same value as Nonce.
	//
	// Deprecated: use Nonce. Daemons before tachibtc/daemon#162 report
	// Nonce+1 here, one too high to sign with.
	NextNonce uint64 `json:"next_nonce"`
}

// Nonce returns the next expected nonce for address: the one its next EVM tx
// must carry. Only EVM txs are nonce-checked; other tx types sign a nonce the
// daemon never checks, since spending their VTXO inputs blocks replays. Deposits
// spend none: on retry, resend the same signed bytes instead of re-signing.
func (s *AddressService) Nonce(ctx context.Context, address string) (*NonceResponse, *Response, error) {
	var out NonceResponse
	resp, err := s.client.get(ctx, "tachi_nonce", url.Values{"address": {address}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// MempoolByAddressResponse is returned by AddressService.Mempool.
type MempoolByAddressResponse struct {
	// Pubkey is the normalized 32-byte x-only public key hex the mempool is filtered by.
	Pubkey string `json:"pubkey"`
	// Transactions is the list of matching pending transactions.
	Transactions []ListTransactionItem `json:"transactions"`
	// Count is the number of entries returned in Transactions.
	Count int `json:"count"`
}

// Mempool returns pending (unconfirmed) transactions crediting address or
// spending one of its currently-unspent VTXOs. Poll this once for current
// pending state, then use WSService.Subscribe for new arrivals instead of
// re-polling.
func (s *AddressService) Mempool(ctx context.Context, address string) (*MempoolByAddressResponse, *Response, error) {
	var out MempoolByAddressResponse
	resp, err := s.client.get(ctx, "tachi_mempoolByAddress", url.Values{"address": {address}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}
