package tachi

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// VaultService groups vault-lookup endpoints.
type VaultService service

// VaultListItem is a compact per-vault view returned by VaultService.List.
type VaultListItem struct {
	// VaultID is the hex VaultID = H(funding_txid || vout).
	VaultID string `json:"vault_id"`
	// Name is the display label set at open. Not unique — key on VaultID.
	// Untrusted: chosen by the vault opener and may contain HTML
	// metacharacters. Escape it for the render context before displaying.
	Name string `json:"name,omitempty"`
	// State is the vault lifecycle label (always "open" today).
	State string `json:"state"`
	// LatestStateNum is the vault's latest state number (always 0 today).
	LatestStateNum uint64 `json:"latest_state_num"`
	// FundingTxid is the hex L1 funding txid in internal byte order (what
	// VaultID hashes); the reverse of explorer/bitcoind order.
	FundingTxid string `json:"funding_txid"`
	// FundingTxidDisplay is FundingTxid in display byte order, as
	// Tx.DepositStatus and explorers take it. Empty on older daemons.
	FundingTxidDisplay string `json:"funding_txid_display,omitempty"`
	// FundingVout is the L1 funding output index.
	FundingVout uint32 `json:"funding_vout"`
	// Address is the bech32m P2TR vault address; the ?vault= websocket filter key.
	Address string `json:"address"`
	// CSVDelay, Threshold, QuorumKeyset, and UserKey are the vault's
	// reconstruction parameters. Only populated when the Client was
	// created with WithAPIKey using a valid master key or a client key
	// registered with the vault scope; omitted otherwise.
	CSVDelay uint32 `json:"csv_delay,omitempty"`
	// Threshold is the number of quorum signatures required to authorize a spend.
	Threshold int `json:"threshold,omitempty"`
	// QuorumKeyset is the list of quorum member public keys.
	QuorumKeyset []string `json:"quorum_keyset,omitempty"`
	// UserKey is the vault owner's public key.
	UserKey string `json:"user_key,omitempty"`
}

// ListVaultsResponse is returned by VaultService.List.
type ListVaultsResponse struct {
	// User is the normalized 32-byte x-only pubkey (hex) the vaults are owned by.
	User string `json:"user"`
	// Vaults is the requested page of vaults owned by User.
	Vaults []VaultListItem `json:"vaults"`
	// Total is the total number of vaults User owns across all pages.
	Total int `json:"total"`
	// Page is the 1-based page number returned.
	Page int `json:"page"`
	// PageSize is the maximum entries per page.
	PageSize int `json:"page_size"`
	// TotalPages is the total number of pages available at the current PageSize.
	TotalPages int `json:"total_pages"`
}

// List returns a paginated list of vaults owned by user (a public key or
// taproot address). csv_delay/threshold/quorum_keyset/user_key are only
// populated when the Client was created with WithAPIKey using a valid
// master key or a vault-scoped client key. page defaults to 1; pageSize
// defaults to 50 (max 100). Pass 0 for either to use the default.
func (s *VaultService) List(ctx context.Context, user string, page, pageSize int) (*ListVaultsResponse, *Response, error) {
	q := url.Values{"user": {user}}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 {
		q.Set("page_size", strconv.Itoa(pageSize))
	}
	var out ListVaultsResponse
	resp, err := s.client.get(ctx, "tachi_listVaults", q, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// VaultResponse is returned by VaultService.Get.
type VaultResponse struct {
	VaultListItem
	// LockedSat is the sum of VTXOs currently escrowed to the vault address.
	LockedSat int64 `json:"locked_sat"`
	// LockedCount is how many VTXOs are escrowed to the vault address.
	LockedCount int `json:"locked_count"`
	// Height is the last block the node committed when it answered.
	Height int64 `json:"height"`
}

// Get returns one vault by its 64-char hex id, plus the VTXOs locked to
// it. Reconstruction parameters are redacted as on List unless the Client
// has a master or vault-scoped API key. Redacted fields are omitted, so
// they read as zero values: without a key, an empty UserKey or a zero
// Threshold means "not shown", not "unset".
func (s *VaultService) Get(ctx context.Context, vaultID string) (*VaultResponse, *Response, error) {
	var out VaultResponse
	resp, err := s.client.get(ctx, "tachi_vault", url.Values{"vault_id": {vaultID}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}

// VaultExitPath describes one way out of a vault and whether it is usable now.
type VaultExitPath struct {
	// Available is true only when every prerequisite was checked and holds.
	Available bool `json:"available"`
	// Reason explains why the path is unavailable (empty when available).
	Reason string `json:"reason,omitempty"`
	// Requires names who must sign the spend.
	Requires string `json:"requires"`
	// Threshold is the cooperative path's t in its t-of-n quorum.
	Threshold int `json:"threshold,omitempty"`
	// QuorumSize is the cooperative path's n.
	QuorumSize int `json:"quorum_size,omitempty"`
	// CSVDelayBlocks is the unilateral path's relative timelock, in L1 blocks.
	CSVDelayBlocks uint32 `json:"csv_delay_blocks,omitempty"`
	// BlocksRemaining is the unilateral path's L1 blocks until the timelock matures.
	BlocksRemaining *int64 `json:"blocks_remaining,omitempty"`
	// EstVSize is the estimated vsize of a 1-input, 1-P2TR-output spend down this leaf.
	EstVSize int64 `json:"est_vsize,omitempty"`
	// EstFeeSat is EstVSize at FeeRateSatVB, rounded up; nil without a bitcoind fee estimate.
	EstFeeSat *int64 `json:"est_fee_sat,omitempty"`
}

// VaultExitsResponse is returned by VaultService.Exits.
type VaultExitsResponse struct {
	// VaultID is the vault queried.
	VaultID string `json:"vault_id"`
	// State is the vault lifecycle label.
	State string `json:"state"`
	// L1Checked is false when the node has no bitcoind client; both paths
	// then report unavailable.
	L1Checked bool `json:"l1_checked"`
	// FundingUnspent reports whether the L1 funding output is unspent (nil when not checked).
	FundingUnspent *bool `json:"funding_unspent,omitempty"`
	// FundingConfirmations is the funding tx's L1 depth (nil when not checked).
	FundingConfirmations *int64 `json:"funding_confirmations,omitempty"`
	// LockedCount is how many VTXOs are locked to the vault; the quorum will
	// not co-sign a cooperative exit while any are.
	LockedCount int `json:"locked_count"`
	// Cooperative is the user + t-of-n quorum path.
	Cooperative VaultExitPath `json:"cooperative"`
	// Unilateral is the user-after-CSV-delay path.
	Unilateral VaultExitPath `json:"unilateral"`
	// FeeRateSatVB is bitcoind's estimatesmartfee rate in sat/vB (nil without an estimate).
	FeeRateSatVB *float64 `json:"fee_rate_sat_vb,omitempty"`
	// FeeTargetBlocks is the confirmation target FeeRateSatVB is for.
	FeeTargetBlocks int `json:"fee_target_blocks,omitempty"`
	// FeeRateClamped is true when FeeRateSatVB was capped at the node's network limit.
	FeeRateClamped bool `json:"fee_rate_clamped,omitempty"`
	// Height is the last Tachi block the node committed when it answered.
	Height int64 `json:"height"`
}

// Exits reports a vault's cooperative and unilateral exit paths. Requires
// a Client created with WithAPIKey using a master or vault-scoped key;
// without one it fails before any request, and a key the daemon rejects
// comes back as a 401 *ErrorResponse.
func (s *VaultService) Exits(ctx context.Context, vaultID string) (*VaultExitsResponse, *Response, error) {
	if s.client.apiKey == "" {
		return nil, nil, errors.New("tachi: Vault.Exits needs a Client created with WithAPIKey (master or vault-scoped key)")
	}
	var out VaultExitsResponse
	resp, err := s.client.get(ctx, "tachi_vaultExits", url.Values{"vault_id": {vaultID}}, &out)
	if err != nil {
		return nil, resp, err
	}
	return &out, resp, nil
}
