package tachi

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
)

// TxService groups transaction endpoints: lookup, decode/validate,
// broadcast, mempool, and fee estimation.
type TxService service

// GetTransactionResponse is returned by TxService.Get.
type GetTransactionResponse struct {
	// TxHash is the hex-encoded tmhash of the raw transaction bytes
	// (witness-included).
	TxHash string `json:"txHash"`
	// TxID is the segwit-style transaction id (witness stripped).
	TxID string `json:"txid"`
	// Type is transfer/deposit/withdraw/lock/unlock/vault_open/
	// vault_state_advance/vault_close/vault_breach/evm_deploy/evm_call/
	// bridge_route_register/bridge_lock/bridge_settle/bridge_refund/
	// bridge_redeem/payment_request/payment_request_pay/
	// payment_request_cancel/unknown.
	Type string `json:"type"`
	// State is committed/pending/failed.
	State string `json:"state"`
	// Status is the raw ABCI {code, log} pair describing tx execution.
	Status TxStatus `json:"status"`
	// Epoch is the epoch ID the committing block belongs to; nil for mempool/pending txs.
	Epoch *uint32 `json:"epoch"`
	// Vin lists the VTXO inputs being spent by this transaction.
	Vin []TxVin `json:"vin"`
	// Vout lists the VTXO outputs produced by this transaction.
	Vout []TxVout `json:"vout"`
	// Size is the byte length of the raw transaction bytes.
	Size int `json:"size"`
	// IsSegwit reports whether any input carries witness data (a non-empty SigScript).
	IsSegwit bool `json:"is_segwit"`
	// Weight is the Bitcoin-style segwit weight: 3*baseSize + totalSize.
	Weight int `json:"weight"`
	// VSize is the Bitcoin-style virtual size: ceil(Weight/4).
	VSize int `json:"vsize"`
	// Version is the TachiTx protocol version byte.
	Version uint8 `json:"version"`
	// Hex is the hex-encoded raw transaction bytes.
	Hex string `json:"hex"`
	// BlockHash is the hex-encoded committing block hash; nil for mempool/pending txs.
	BlockHash *string `json:"blockhash"`
	// Time is the unix-seconds timestamp of the committing block; nil for mempool/pending txs.
	Time *int64 `json:"time"`
	// HAT is the HAT commitment for the VTXO spent by this tx's first input; populated only via TxOptions.HAT.
	HAT *HATProofResponse `json:"hat,omitempty"`
	// RIP is the raw JSON-encoded recursive inclusion proof; populated only
	// when requested via TxOptions.RIP. Decode with json.Unmarshal into a
	// caller-defined struct.
	RIP json.RawMessage `json:"rip,omitempty"`
	// EVM is the EVM view of an evm_deploy/evm_call tx; nil for other types.
	// Once executed with a refund, Vout also carries the refund VTXO
	// (Refund: true).
	EVM *TxEVM `json:"evm,omitempty"`
}

// ListTransactionsResponse is returned by TxService.List. Pagination is
// height-cursor based: pass NextBeforeHeight as the BeforeHeight of the
// next call; nil once genesis is reached.
type ListTransactionsResponse struct {
	// Transactions is the page of committed transactions, ordered newest-first by block height.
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

// GetRawTransactionResponse is returned by TxService.Raw.
type GetRawTransactionResponse struct {
	// TxHash is the hex-encoded tmhash of the raw transaction bytes.
	TxHash string `json:"txHash"`
	// Hex is the hex-encoded raw transaction bytes.
	Hex string `json:"hex"`
}

// TxDecodeResponse is returned by TxService.Decode.
type TxDecodeResponse struct {
	// TxHash is the hex-encoded tmhash of the raw transaction bytes.
	TxHash string `json:"tx_hash"`
	// Type is transfer/deposit/withdraw/lock/unlock/vault_open/
	// vault_state_advance/vault_close/vault_breach/evm_deploy/evm_call/
	// bridge_route_register/bridge_lock/bridge_settle/bridge_refund/
	// bridge_redeem/payment_request/payment_request_pay/
	// payment_request_cancel/unknown.
	Type string `json:"type"`
	// Version is the TachiTx protocol version byte.
	Version uint8 `json:"version"`
	// Fee is the fee paid by the transaction in satoshis.
	Fee int64 `json:"fee"`
	// Nonce is the sender's transaction nonce as committed by the signer.
	Nonce uint64 `json:"nonce"`
	// Size is the byte length of the decoded raw transaction.
	Size int `json:"size"`
	// IsSegwit reports whether any input carries witness data (a non-empty SigScript).
	IsSegwit bool `json:"is_segwit"`
	// Weight is the Bitcoin-style segwit weight: 3*baseSize + totalSize.
	Weight int `json:"weight"`
	// VSize is the Bitcoin-style virtual size: ceil(Weight/4).
	VSize int `json:"vsize"`
	// Vin lists the VTXO inputs being spent by this transaction.
	Vin []TxVin `json:"vin"`
	// Vout lists the VTXO outputs produced by this transaction.
	Vout []TxVout `json:"vout"`
	// PubKey is the hex-encoded signer public key authorizing the transaction.
	PubKey string `json:"pubkey"`
	// PSBTBytes is the length of the optional PSBT payload (0 when absent).
	// With VaultPayloadBytes, it lets a verifier require a plain ledger
	// transfer or EVM tx to carry neither payload.
	PSBTBytes int `json:"psbt_bytes"`
	// VaultPayloadBytes is the length of the optional vault payload (0 when absent).
	VaultPayloadBytes int `json:"vault_payload_bytes"`
	// EVMTo is the target contract of an evm_call (empty for a deploy and non-EVM txs).
	EVMTo string `json:"evm_to,omitempty"`
	// EVMData is the calldata or init code of an evm_call/evm_deploy, 0x hex.
	EVMData string `json:"evm_data,omitempty"`
	// GasLimit is the EVM gas limit; evm_deploy/evm_call only.
	GasLimit uint64 `json:"gas_limit,omitempty"`
	// GasPrice is the EVM gas price in millisats per gas; evm_deploy/evm_call only.
	GasPrice uint64 `json:"gas_price,omitempty"`
}

// TxValidateResponse is returned by TxService.Validate.
type TxValidateResponse struct {
	// Valid is true when CometBFT CheckTx returned code 0 (transaction is acceptable).
	Valid bool `json:"valid"`
	// Code is the raw ABCI CheckTx response code; non-zero indicates rejection.
	Code uint32 `json:"code"`
	// Log is the human-readable CheckTx log message explaining acceptance or rejection.
	Log string `json:"log"`
}

// MempoolResponse is returned by TxService.Mempool.
type MempoolResponse struct {
	// Transactions is the list of decoded pending transactions currently in the CometBFT unconfirmed mempool.
	Transactions []ListTransactionItem `json:"transactions"`
	// Count is the number of pending transactions returned.
	Count int `json:"count"`
}

// FeeEstimateResponse is returned by TxService.FeeEstimate.
type FeeEstimateResponse struct {
	// MinFeeSat is the minimum acceptable fee in satoshis (currently a flat floor of 1).
	MinFeeSat int64 `json:"min_fee_sat"`
	// AvgFeeSat is the mean fee in satoshis across recently scanned blocks.
	AvgFeeSat int64 `json:"avg_fee_sat"`
	// RecommendedFeeSat is the suggested fee to use for a new transaction, derived from recent activity.
	RecommendedFeeSat int64 `json:"recommended_fee_sat"`
	// Type echoes FeeEstimateOptions.Type: the averages then cover only txs of that type.
	Type string `json:"type,omitempty"`
	// SampleSize is how many txs the average was taken over (0: no recent
	// txs, so AvgFeeSat is 0 and RecommendedFeeSat falls back to the floor).
	SampleSize int `json:"sample_size"`
	// FromHeight is the lowest block height scanned.
	FromHeight int64 `json:"from_height"`
	// ToHeight is the highest block height scanned.
	ToHeight int64 `json:"to_height"`
	// IsEstimate is always true: recent fees do not bind the next block.
	IsEstimate bool `json:"is_estimate"`
	// GasFeeSat is the exact gas cost of FeeEstimateOptions.Gas units at
	// MinGasPrice; nil unless Gas was set.
	GasFeeSat *int64 `json:"gas_fee_sat,omitempty"`
	// MinGasPrice is the protocol floor gas price, in millisats per gas.
	MinGasPrice uint64 `json:"min_gas_price"`
	// GasPriceUnit is how many gas-price units make one sat.
	GasPriceUnit uint64 `json:"gas_price_unit"`
}

// FeeEstimateOptions configures TxService.FeeEstimate.
type FeeEstimateOptions struct {
	// Type limits the averages to one tx type (transfer, deposit, evm_call, ...).
	Type string
	// Gas prices this many EVM gas units (e.g. EVMCallResponse.GasUsed)
	// into FeeEstimateResponse.GasFeeSat. 0 omits it.
	Gas uint64
}

// TxOptions configures TxService.Get's optional proof attachments.
type TxOptions struct {
	// HAT attaches the HAT commitment for the tx's first spent VTXO.
	HAT bool
	// RIP attaches a RIP inclusion proof; requires OriginEpoch and FinalEpoch.
	RIP bool
	// OriginEpoch is the epoch the HAT was inserted into (required when RIP is true).
	OriginEpoch uint32
	// FinalEpoch is the L1-settled epoch to chain the proof up to (required when RIP is true).
	FinalEpoch uint32
}

// Get returns a Tachi-decoded view of a transaction by its 40-char hex
// CometBFT hash. Looks up committed txs first, then falls back to the
// unconfirmed mempool.
func (s *TxService) Get(ctx context.Context, hash string, opts *TxOptions) (*GetTransactionResponse, *Response, error) {
	q := url.Values{"hash": {hash}}
	if opts != nil {
		if opts.HAT {
			q.Set("hat", "true")
		}
		if opts.RIP {
			q.Set("rip", "true")
			q.Set("origin_epoch", strconv.FormatUint(uint64(opts.OriginEpoch), 10))
			q.Set("final_epoch", strconv.FormatUint(uint64(opts.FinalEpoch), 10))
		}
	}
	var out GetTransactionResponse
	resp, err := s.client.get(ctx, "tachi_tx", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Raw returns just the raw hex-encoded bytes of a transaction by its
// 40-char hex CometBFT hash.
func (s *TxService) Raw(ctx context.Context, hash string) (*GetRawTransactionResponse, *Response, error) {
	var out GetRawTransactionResponse
	resp, err := s.client.get(ctx, "tachi_txRaw", url.Values{"hash": {hash}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// ListTransactionsOptions configures TxService.List pagination.
type ListTransactionsOptions struct {
	// BeforeHeight is the exclusive upper-bound block height; zero means
	// "start from the chain tip".
	BeforeHeight int64
	// PageSize is the max transactions to return (default 50, max 100).
	PageSize int
}

// List returns committed transactions in descending height order,
// height-cursor paginated. Pass the previous response's NextBeforeHeight
// as opts.BeforeHeight to fetch the next page; when NextBeforeHeight is
// nil the scan has reached genesis.
func (s *TxService) List(ctx context.Context, opts *ListTransactionsOptions) (*ListTransactionsResponse, *Response, error) {
	q := url.Values{}
	if opts != nil {
		if opts.BeforeHeight > 0 {
			q.Set("before_height", strconv.FormatInt(opts.BeforeHeight, 10))
		}
		if opts.PageSize > 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
	}
	var out ListTransactionsResponse
	resp, err := s.client.get(ctx, "tachi_listTransactions", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Mempool returns decoded pending transactions from the CometBFT
// unconfirmed mempool.
func (s *TxService) Mempool(ctx context.Context) (*MempoolResponse, *Response, error) {
	var out MempoolResponse
	resp, err := s.client.get(ctx, "tachi_mempool", nil, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Decode decodes a raw hex-encoded Tachi transaction without broadcasting
// it.
func (s *TxService) Decode(ctx context.Context, hexTx string) (*TxDecodeResponse, *Response, error) {
	var out TxDecodeResponse
	body := struct {
		Hex string `json:"hex"`
	}{Hex: hexTx}
	resp, err := s.client.post(ctx, "tachi_txDecode", body, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// Validate validates a hex-encoded transaction against current chain state
// via CometBFT CheckTx, without broadcasting.
func (s *TxService) Validate(ctx context.Context, hexTx string) (*TxValidateResponse, *Response, error) {
	var out TxValidateResponse
	body := struct {
		Hex string `json:"hex"`
	}{Hex: hexTx}
	resp, err := s.client.post(ctx, "tachi_txValidate", body, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// BroadcastSync forwards a hex-encoded transaction to CometBFT's
// broadcast_tx_sync, waiting for CheckTx to complete before returning.
func (s *TxService) BroadcastSync(ctx context.Context, hexTx string) (*CometRPCResponse, *Response, error) {
	var out CometRPCResponse
	body := struct {
		Tx string `json:"tx"`
	}{Tx: hexTx}
	resp, err := s.client.post(ctx, "tachi_txBroadcastSync", body, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// BroadcastAsync forwards a hex-encoded transaction to CometBFT's
// broadcast_tx_async, returning immediately without waiting for CheckTx.
func (s *TxService) BroadcastAsync(ctx context.Context, hexTx string) (*CometRPCResponse, *Response, error) {
	var out CometRPCResponse
	body := struct {
		Tx string `json:"tx"`
	}{Tx: hexTx}
	resp, err := s.client.post(ctx, "tachi_txBroadcastAsync", body, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// FeeEstimate returns the minimum, average, and recommended transaction
// fee based on recent confirmed transactions. Use FeeEstimateWithOptions
// to price a specific tx type or EVM gas amount.
func (s *TxService) FeeEstimate(ctx context.Context) (*FeeEstimateResponse, *Response, error) {
	return s.FeeEstimateWithOptions(ctx, nil)
}

// FeeEstimateWithOptions is FeeEstimate with ?type= and ?gas=. opts may be nil.
func (s *TxService) FeeEstimateWithOptions(ctx context.Context, opts *FeeEstimateOptions) (*FeeEstimateResponse, *Response, error) {
	q := url.Values{}
	if opts != nil {
		setIf(q, "type", opts.Type)
		if opts.Gas > 0 {
			q.Set("gas", strconv.FormatUint(opts.Gas, 10))
		}
	}
	var out FeeEstimateResponse
	resp, err := s.client.get(ctx, "tachi_feeEstimate", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// TxStatusResponse is returned by TxService.Status.
type TxStatusResponse struct {
	// TxHash is the hex tx hash that was looked up.
	TxHash string `json:"tx_hash"`
	// Finality is one of not_found, mempool, failed, committed,
	// epoch_closed, l1_anchored (weakest first).
	Finality string `json:"finality"`
	// Code is the ABCI execution code once in a block.
	Code *uint32 `json:"code,omitempty"`
	// Log is the ABCI execution log once in a block.
	Log string `json:"log,omitempty"`
	// BlockHeight is the committing block height.
	BlockHeight *int64 `json:"block_height,omitempty"`
	// BlockTime is the committing block time, unix seconds.
	BlockTime *int64 `json:"block_time,omitempty"`
	// Epoch is the committing epoch.
	Epoch *uint32 `json:"epoch,omitempty"`
	// EpochRoot is the epoch's Verkle root once closed.
	EpochRoot string `json:"epoch_root,omitempty"`
	// L1SettlementTxid is the Bitcoin anchor tx once l1_anchored.
	L1SettlementTxid string `json:"l1_settlement_txid,omitempty"`
	// SettledByEpoch is the anchored epoch that settles this tx: its own,
	// or a later one whose root commits to it through the RIP chain.
	SettledByEpoch *uint32 `json:"settled_by_epoch,omitempty"`
	// Height is the last block the node committed when it answered.
	Height int64 `json:"height"`
}

// Status reports how far a tx has progressed toward L1 settlement. An
// unknown hash is Finality "not_found", not an error.
func (s *TxService) Status(ctx context.Context, hash string) (*TxStatusResponse, *Response, error) {
	var out TxStatusResponse
	resp, err := s.client.get(ctx, "tachi_txStatus", url.Values{"hash": {hash}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// WithdrawResponse is returned by TxService.Withdraw.
type WithdrawResponse struct {
	// TxHash is the TxWithdraw hash.
	TxHash string `json:"tx_hash"`
	// Status is "pending" (locked, awaiting the L1 payout) or "settled".
	Status string `json:"status"`
	// AmountSat is the amount being paid out on L1.
	AmountSat int64 `json:"amount_sat"`
	// DestScript is the hex L1 scriptPubKey being paid.
	DestScript string `json:"dest_script"`
	// RecordedHeight is the Tachi block that accepted the withdraw.
	RecordedHeight int64 `json:"recorded_height"`
	// Height is the last block the node committed when it answered.
	Height int64 `json:"height"`
}

// Withdraw returns the L1 payout record a committed TxWithdraw created.
// An unknown hash is a 404 *ErrorResponse.
func (s *TxService) Withdraw(ctx context.Context, txHash string) (*WithdrawResponse, *Response, error) {
	var out WithdrawResponse
	resp, err := s.client.get(ctx, "tachi_withdraw", url.Values{"tx_hash": {txHash}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// DepositStatusResponse is returned by TxService.DepositStatus.
type DepositStatusResponse struct {
	// Txid is the Bitcoin txid queried (display byte order).
	Txid string `json:"txid"`
	// Vout is the output index queried.
	Vout uint32 `json:"vout"`
	// Status is one of claimed, vault_funding, claimable, confirming,
	// l1_mempool, l1_not_found, unclaimed (L1 not checked).
	Status string `json:"status"`
	// Claimed is true once a committed TxDeposit credited the outpoint.
	Claimed bool `json:"claimed"`
	// FundsVault is the vault id this outpoint funds (status vault_funding).
	FundsVault string `json:"funds_vault,omitempty"`
	// MinConfirmations is the node's consensus confirmation rule for deposits.
	MinConfirmations int64 `json:"min_confirmations"`
	// Confirmations is bitcoind's depth for the tx; nil when not checked.
	Confirmations *int64 `json:"confirmations,omitempty"`
	// AmountSat is the L1 output value; nil when not checked.
	AmountSat *int64 `json:"amount_sat,omitempty"`
	// Height is the last Tachi block the node committed when it answered.
	Height int64 `json:"height"`
}

// DepositStatus reports whether a Bitcoin outpoint was credited by a
// TxDeposit and, if not, whether it is deep enough to claim. txid is in
// display byte order (as block explorers show it).
func (s *TxService) DepositStatus(ctx context.Context, txid string, vout uint32) (*DepositStatusResponse, *Response, error) {
	q := url.Values{"txid": {txid}, "vout": {strconv.FormatUint(uint64(vout), 10)}}
	var out DepositStatusResponse
	resp, err := s.client.get(ctx, "tachi_depositStatus", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// ProofVerifyResponse is returned by TxService.VerifyProof.
type ProofVerifyResponse struct {
	// Valid is true only when the proof verifies against the node's root
	// for FinalEpoch.
	Valid bool `json:"valid"`
	// Reason explains a false Valid.
	Reason string `json:"reason,omitempty"`
	// VTXOID is the VTXO whose spend the proof covers.
	VTXOID string `json:"vtxo_id"`
	// OriginEpoch is the epoch the HAT was inserted into.
	OriginEpoch uint32 `json:"origin_epoch"`
	// FinalEpoch is the epoch the proof chains up to.
	FinalEpoch uint32 `json:"final_epoch"`
	// FinalEpochRoot is the node's own root the proof was checked against.
	FinalEpochRoot string `json:"final_epoch_root,omitempty"`
	// L1SettlementTxid is set when FinalEpoch's root is settled on Bitcoin.
	L1SettlementTxid string `json:"l1_settlement_txid,omitempty"`
	// Verified states exactly what a valid proof establishes.
	Verified string `json:"verified"`
}

// VerifyProof checks a RIP proof (GetTransactionResponse.RIP, as returned
// by Get with TxOptions.RIP) against the node's root for its final epoch.
// An invalid proof is Valid=false with a Reason, not an error. The root is
// the node's local record, so cross-check another node for high-value use.
func (s *TxService) VerifyProof(ctx context.Context, rip json.RawMessage) (*ProofVerifyResponse, *Response, error) {
	if len(rip) == 0 {
		return nil, nil, errors.New("tachi: Tx.VerifyProof needs a RIP proof; call Tx.Get with TxOptions{RIP: true}")
	}
	body := struct {
		RIP json.RawMessage `json:"rip"`
	}{RIP: rip}
	var out ProofVerifyResponse
	resp, err := s.client.post(ctx, "tachi_proofVerify", body, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}
