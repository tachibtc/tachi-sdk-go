# Integration guide

A complete reference for external consumers of `tachi-sdk-go`: the auth
model, error handling, pagination, and every service method with its
signature, request/response shapes, and a usage example. The
[README](../README.md) covers install/quickstart and a compact index; this
doc is the exhaustive one.

## Client construction

```go
c, err := tachi.NewClient(
	tachi.WithBaseURL("http://127.0.0.1:26670/"),
	tachi.WithAPIKey(os.Getenv("TACHI_API_KEY")),
)
```

Options (all optional, can be combined):

| Option | Effect |
|---|---|
| `WithBaseURL(url string)` | Point at a non-default daemon. Defaults to `https://rpc-regtest.tachibtc.com/`. |
| `WithAPIKey(key string)` | Send `X-Api-Key` on every request (see [Auth model](#auth-model)). |
| `WithHTTPClient(hc *http.Client)` | Use a custom `*http.Client` — custom TLS config, proxy, timeouts, or a retry-wrapped `RoundTripper`. The SDK itself never retries. |
| `WithUserAgent(ua string)` | Override the default `tachi-sdk-go/<Version>` User-Agent. |

`NewClient` validates the base URL eagerly and returns an error instead of a
usable client on failure:
- scheme must be `http` or `https`
- if an API key is set, the URL must be `https` unless the host is
  loopback (`localhost`, `127.0.0.1`, `::1`) — this prevents accidentally
  sending a privileged key in cleartext over a network link

## Auth model

- **No key**: every read-only endpoint works — node status, blocks, epochs,
  transactions, VTXOs, vault listing (public fields only), address lookups,
  dashboard stats, and common read-only `Bitcoin.RPC` methods.
- **`WithAPIKey(key)`**: sent as `X-Api-Key` on every HTTP and WebSocket
  request. Required for:
  - privileged `Bitcoin.RPC` methods (wallet, admin, network-mutation)
  - the reconstruction fields on `Vault.List` items (`CSVDelay`,
    `Threshold`, `QuorumKeyset`, `UserKey`) — omitted from the response
    without a key
  - the `vaults_by_user` ABCI passthrough via `Node.Query`
  - it also raises the daemon's per-caller rate limit

There is no per-request auth override — the key is fixed at client
construction. Build a second `*Client` if you need both an authenticated and
an anonymous view.

## Error handling

Every service method returns `(result, *tachi.Response, error)`.
`resp.TachiHeight` carries the daemon's `X-Tachi-Height` header: the last
block the answering node had committed (0 if absent), useful for
read-your-writes checks across load-balanced nodes.

- Network/transport errors (DNS, TLS, timeout, context cancellation) come
  back as a plain `error` (or `ctx.Err()` if the context was already done).
  `resp` is `nil` in this case.
- A non-2xx HTTP response comes back as `*tachi.ErrorResponse`, wrapping the
  raw `*http.Response` and the daemon's plain-text error body (the daemon
  uses `http.Error`, not a JSON error envelope):

```go
epoch, resp, err := c.Epoch.Get(ctx, uint32(42))
if err != nil {
	var apiErr *tachi.ErrorResponse
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.Response.StatusCode, apiErr.Message)
	}
	return err
}
_ = resp // *tachi.Response wraps *http.Response — inspect headers/status on success too
```

- `Bitcoin.RPC` has a third failure mode: a bitcoind-level error (the
  request round-tripped fine, but bitcoind rejected it). That comes back as
  a plain `error` wrapping `*tachi.BitcoinRPCError` (`Code`, `Message`) —
  use `errors.As` to recover it.
- `Sign.Transaction` and `Sign.Transfer` return a 503 `*ErrorResponse` if
  refund signing (or, for `Transfer`, transfers) is disabled on the daemon, or 504 if the signing threshold wasn't reached
  before its deadline.
- `Watchtower.Status`/`Receipts`/`Receipt` return a 503 `*ErrorResponse` if
  the daemon has no watchtower configured; `Receipt` returns 404 if no
  receipt exists at the requested state.

`*tachi.Response` is non-nil on any response the daemon actually sent (even
error responses) — nil only on request-construction or transport failure.

## Pagination

Two different pagination styles are used, depending on the endpoint.

**Height-cursor** (`Tx.List`, `Address.Transactions`) — newest-first, no
fixed page count:

```go
var before int64 // 0 = start from the chain tip
for {
	page, _, err := c.Tx.List(ctx, &tachi.ListTransactionsOptions{BeforeHeight: before})
	if err != nil {
		log.Fatal(err)
	}
	handle(page.Transactions)
	if page.NextBeforeHeight == nil {
		break // reached genesis
	}
	before = *page.NextBeforeHeight
}
```

**Page-number** (`Block.List`, `Epoch.List`, `VTXO.List`, `Vault.List`) —
pass `page`/`pageSize` as plain `int` (0 for either uses the server default:
page 1, size 50, max 100):

```go
page, pageSize := 1, 50
for {
	resp, _, err := c.Block.List(ctx, page, pageSize)
	if err != nil {
		log.Fatal(err)
	}
	handle(resp.Blocks)
	if page >= resp.TotalPages {
		break
	}
	page++
}
```

## Services

The `Client` exposes one field per resource group; each wraps a `*http.Client`
call through the shared `service` base type. Every method takes
`context.Context` first and respects cancellation mid-request.

- [Node](#node) — health, identity, consensus/network status, raw ABCI query
- [Validators](#validators) — bootstrap registry, this node's peer info
- [Block](#block) — Tachi-chain block lookups
- [Epoch](#epoch) — Verkle-root checkpoint lookups
- [Tx](#tx) — transaction lookup, decode/validate, broadcast, mempool, fees
- [VTXO](#vtxo) — VTXO lookup and listing
- [Vault](#vault) — vault lookup, listing, exit paths
- [Address](#address) — account-scoped balance, nonce, VTXOs, history
- [Dashboard](#dashboard) — explorer aggregate stats and search
- [Bitcoin](#bitcoin) — pass-through Bitcoin Core JSON-RPC proxy
- [Sign](#sign) — cooperative-refund threshold-signing ceremony
- [EVM](#evm) — read-only EVM calls, code, receipts, accounts, storage, logs, pubkey lookup
- [PaymentRequest](#paymentrequest) — on-chain payment requests
- [Watchtower](#watchtower) — vault breach detection status and receipts
- [WS](#ws-live-subscriptions) — live event subscriptions over WebSocket

---

### Node

```go
c.Node.Health(ctx) (*HealthResponse, *Response, error)
c.Node.ChainHealth(ctx) (*ChainHealthResponse, *Response, error)
c.Node.Info(ctx) (*NodeInfoResponse, *Response, error)
c.Node.SettlementInfo(ctx) (*SettlementInfoResponse, *Response, error)
c.Node.Status(ctx) (*CometRPCResponse, *Response, error)
c.Node.NetInfo(ctx) (*CometRPCResponse, *Response, error)
c.Node.ConsensusState(ctx) (*CometRPCResponse, *Response, error)
c.Node.ValidatorsPower(ctx) (*CometRPCResponse, *Response, error)
c.Node.Query(ctx, path string, opts *QueryOptions) (*CometRPCResponse, *Response, error)
```

- **`Health`** — `GET /health`. Liveness probe. `HealthResponse{Status, Validators}`.
- **`ChainHealth`** — `GET /health/chain`. Alerting check: is the node committing blocks and under its memory threshold. `ChainHealthResponse{Status, Problems, Height, LastBlockAgeSeconds, MaxBlockAgeSeconds, MemoryBytes, MaxMemoryBytes}`. An unhealthy node answers 503; the decoded body is still returned alongside the `*ErrorResponse`.
- **`Info`** — `GET /tachi_nodeInfo`. `NodeInfoResponse{Version, ChainID, NodeID, Network, Moniker, SyncStatus, LatestBlockHeight, LatestBlockTime, EpochBlocks, Peers, Features, EVMChainID}`. `Features` lists runtimes (`script`, `evm`) and gated rules (`withdraw_lock`, `lock_consent`, `vault_close`, `payment_requests`) as `FeatureInfo{Name, Kind, Active, ActivationHeight}`; `EVMChainID` is the EIP-155 chain id for signing EVM txs.
- **`SettlementInfo`** — `GET /tachi_settlementInfo`. `SettlementInfoResponse{Address, LatestSettledEpoch, LatestTxid, LatestClosedEpoch, LagEpochs, BalanceSat, AnchorsLeft, Height}`: the quorum's L1 settlement address, the newest epoch seen anchored on Bitcoin, how far settlement trails, and the anchor budget left.
- **`Status`** — `GET /tachi_status`, forwards CometBFT `/status` verbatim in `CometRPCResponse.Result`.
- **`NetInfo`** — `GET /tachi_netInfo`, forwards CometBFT `net_info` (peer connections).
- **`ConsensusState`** — `GET /tachi_consensusState`, forwards CometBFT `consensus_state` (round/step/proposer).
- **`ValidatorsPower`** — `GET /tachi_validatorsPower`, forwards CometBFT `validators` (voting power set).
- **`Query`** — `GET /tachi_query`, forwards a raw ABCI query. `path` selects the query type (`"height"`, `"nonce"`, `"supply"`, `"vtxo"`, `"utxos"`, `"all_vtxos"`, `"locked_vtxos"`, `"current_epoch"`, `"epoch_root"`, `"epoch"`, `"epochs"`, `"rip"`, `"vaults_by_user"` — see the daemon's RPC.md); `opts.DataHex` carries path-specific hex-encoded input, `opts.Height` queries historical state (`""`/`"0"` = latest).

```go
health, _, err := c.Node.Health(ctx)
if err != nil {
	log.Fatal(err)
}
fmt.Println(health.Status, health.Validators)

info, _, err := c.Node.Info(ctx)
fmt.Println(info.ChainID, info.LatestBlockHeight, info.SyncStatus)

// Raw ABCI query, e.g. current epoch
resp, _, err := c.Node.Query(ctx, "current_epoch", nil)
```

### Validators

```go
c.Validators.List(ctx) (*ValidatorsResponse, *Response, error)
c.Validators.Live(ctx) (*LiveValidatorsResponse, *Response, error)
c.Validators.Count(ctx) (*ValidatorCountResponse, *Response, error)
c.Validators.Ready(ctx, expected int) (*ReadyResponse, *Response, error)
c.Validators.PeerInfo(ctx) (*ValidatorInfo, *Response, error)
```

`ValidatorInfo{PeerID, PubKeyHex, Host, P2PPort, RPCAddr}` is the shape
shared by every list here and by `PeerInfo`.

- **`List`** — `GET /tachi_validators`. Merged bootstrap-registered + KDHT-discovered validator set.
- **`Live`** — `GET /tachi_validators/live`. Only validators currently connected via the overlay network. `LiveValidatorsResponse` adds `TotalKnown`.
- **`Count`** — `GET /tachi_validators/count`. Just the registry size.
- **`Ready`** — `GET /tachi_validators/ready`. Long-polls server-side (up to 60s) until `expected` validators have joined, then returns the current snapshot. Pass `0` to skip the `expected` query param.
- **`PeerInfo`** — `GET /tachi_peerInfo`. This node's own `ValidatorInfo`.

There is no client-side method to register a validator — the SDK
intentionally excludes `/tachi_validators/register`.

```go
list, _, err := c.Validators.List(ctx)
for _, v := range list.Validators {
	fmt.Println(v.PeerID, v.Host)
}

ready, _, err := c.Validators.Ready(ctx, 4) // block until 4 validators registered
fmt.Println(ready.Ready, ready.Count)
```

### Block

```go
c.Block.Get(ctx, height int64) (*BlockResponse, *Response, error)
c.Block.List(ctx, page, pageSize int) (*ListBlocksResponse, *Response, error)
c.Block.Hash(ctx, height int64) (*GetBlockHashResponse, *Response, error)
c.Block.HeaderByHeight(ctx, height int64) (*GetBlockHeaderResponse, *Response, error)
c.Block.HeaderByHash(ctx, hash string) (*GetBlockHeaderResponse, *Response, error)
c.Block.ByHeight(ctx, height int64) (*BlockResponse, *Response, error)
c.Block.ByHash(ctx, hash string) (*BlockResponse, *Response, error)
```

All Tachi-chain lookups (not Bitcoin L1) — bitcoind-analogue naming for
familiarity: `Hash` ~ `getblockhash`, `HeaderBy*` ~ `getblockheader`,
`ByHeight`/`ByHash` ~ `getblock`.

- **`Get`** / **`ByHeight`** — `GET /tachi_block` / `/tachi_getBlock` by height. Identical response shape: `BlockResponse{Height, Hash, Time, Epoch, TxCount, Transactions []ListTransactionItem}` — full decoded tx list included.
- **`ByHash`** — same as `ByHeight` but keyed by hex block hash.
- **`List`** — `GET /tachi_listBlocks`. `ListBlocksResponse{Blocks []BlockSummary, Total, Page, PageSize, TotalPages}` — lightweight, no tx bodies.
- **`Hash`** — `GET /tachi_getBlockHash`. Just `{Height, Hash}`.
- **`HeaderByHeight`** / **`HeaderByHash`** — `GET /tachi_getBlockHeader`. `GetBlockHeaderResponse{Height, Hash, PrevHash, Time, Epoch}` — header only, no tx list.

```go
blk, _, err := c.Block.ByHeight(ctx, 1000)
fmt.Println(blk.Hash, blk.TxCount)

page, _, err := c.Block.List(ctx, 1, 20) // first 20 blocks, newest first
for _, b := range page.Blocks {
	fmt.Println(b.Height, b.TxCount)
}

hdr, _, err := c.Block.HeaderByHash(ctx, blk.Hash)
fmt.Println(hdr.PrevHash)
```

### Epoch

```go
c.Epoch.Get(ctx, id uint32) (*GetEpochResponse, *Response, error)
c.Epoch.ByHash(ctx, hash string) (*GetEpochResponse, *Response, error)
c.Epoch.List(ctx, page, pageSize int) (*ListEpochsResponse, *Response, error)
```

`GetEpochResponse{Hash, Height, BitcoinBlockHeight, Status, Timestamp,
TxCount, TxHashes, HATCount, L1SettlementTxID, Size, Fees, Proposer}` —
`Status` is `"open"` or `"closed"`; `BitcoinBlockHeight`/`Timestamp`/`L1SettlementTxID`
are unset until the epoch is L1-settled. `Size` (bytes), `Fees`
(`EpochFees{Count, Total, Min, Avg, Median, P90, Max}`) and `Proposer` are
nil for epochs closed before the daemon recorded them.

- **`Get`** — `GET /tachi_epoch?id=`. Look up by sequential `EpochID`.
- **`ByHash`** — `GET /tachi_epoch?hash=`. Look up by the epoch's Verkle root hash.
- **`List`** — `GET /tachi_listEpochs`. Page-number paginated, latest-first.

```go
epoch, _, err := c.Epoch.Get(ctx, 42)
fmt.Println(epoch.Status, epoch.TxCount, epoch.L1SettlementTxID)

page, _, err := c.Epoch.List(ctx, 1, 10)
for _, e := range page.Epochs {
	fmt.Println(e.Height, e.Status)
}
```

### Tx

```go
c.Tx.Get(ctx, hash string, opts *TxOptions) (*GetTransactionResponse, *Response, error)
c.Tx.Raw(ctx, hash string) (*GetRawTransactionResponse, *Response, error)
c.Tx.List(ctx, opts *ListTransactionsOptions) (*ListTransactionsResponse, *Response, error)
c.Tx.Mempool(ctx) (*MempoolResponse, *Response, error)
c.Tx.Decode(ctx, hexTx string) (*TxDecodeResponse, *Response, error)
c.Tx.Validate(ctx, hexTx string) (*TxValidateResponse, *Response, error)
c.Tx.BroadcastSync(ctx, hexTx string) (*CometRPCResponse, *Response, error)
c.Tx.BroadcastAsync(ctx, hexTx string) (*CometRPCResponse, *Response, error)
c.Tx.FeeEstimate(ctx) (*FeeEstimateResponse, *Response, error)
c.Tx.FeeEstimateWithOptions(ctx, opts *FeeEstimateOptions) (*FeeEstimateResponse, *Response, error)
c.Tx.Status(ctx, hash string) (*TxStatusResponse, *Response, error)
c.Tx.Withdraw(ctx, txHash string) (*WithdrawResponse, *Response, error)
c.Tx.DepositStatus(ctx, txid string, vout uint32) (*DepositStatusResponse, *Response, error)
c.Tx.VerifyProof(ctx, rip json.RawMessage) (*ProofVerifyResponse, *Response, error)
```

- **`Get`** — `GET /tachi_tx?hash=`. Looks up committed txs first, falls back to mempool. `hash` is the 40-char hex CometBFT hash. `opts.HAT` attaches the HAT commitment for the tx's first spent VTXO; `opts.RIP` additionally attaches a recursive inclusion proof and requires `opts.OriginEpoch`/`opts.FinalEpoch`. For `evm_deploy`/`evm_call` txs, `EVM` (`*TxEVM`) carries from/to/contract address, nonce, gas, max fee, input and method id; once `EVM.Executed`, the embedded `*EVMExecution` adds status, error, gas used, fee/refund sats, return data and logs, and `Vout` gains the gas-refund VTXO marked `Refund: true`.
- **`Raw`** — `GET /tachi_txRaw?hash=`. Just `{TxHash, Hex}` — no decoding.
- **`List`** — `GET /tachi_listTransactions`. Height-cursor paginated, newest-first — see [Pagination](#pagination).
- **`Mempool`** — `GET /tachi_mempool`. All pending transactions in the CometBFT unconfirmed pool.
- **`Decode`** — `POST /tachi_txDecode` `{"hex": hexTx}`. Decodes without broadcasting or checking chain state. Also reports `PSBTBytes`/`VaultPayloadBytes`, and for EVM txs `EVMTo`, `EVMData`, `GasLimit`, `GasPrice`.
- **`Validate`** — `POST /tachi_txValidate` `{"hex": hexTx}`. Runs CometBFT `CheckTx` without broadcasting; `TxValidateResponse{Valid, Code, Log}`.
- **`BroadcastSync`** — `POST /tachi_txBroadcastSync` `{"tx": hexTx}`. Waits for `CheckTx` to complete.
- **`BroadcastAsync`** — `POST /tachi_txBroadcastAsync` `{"tx": hexTx}`. Returns immediately.
- **`FeeEstimate`** — `GET /tachi_feeEstimate`. `{MinFeeSat, AvgFeeSat, RecommendedFeeSat, SampleSize, FromHeight, ToHeight, IsEstimate, MinGasPrice, GasPriceUnit}` derived from the last 20 blocks. `opts.Type` averages only that tx type (echoed as `Type`); `opts.Gas` (e.g. `EVMCallResponse.GasUsed`) adds `GasFeeSat`, the exact gas cost at the protocol minimum gas price. `opts` may be nil.
- **`Status`** — `GET /tachi_txStatus?hash=`. Finality stage, weakest first: `not_found`, `mempool`, `failed`, `committed`, `epoch_closed`, `l1_anchored`, with block/epoch/root and `L1SettlementTxid`/`SettledByEpoch` once anchored. An unknown hash is `not_found`, not an error.
- **`Withdraw`** — `GET /tachi_withdraw?tx_hash=`. The L1 payout record of a committed `TxWithdraw`: `{Status ("pending"/"settled"), AmountSat, DestScript, RecordedHeight}`. 404 if none.
- **`DepositStatus`** — `GET /tachi_depositStatus?txid=&vout=`. Whether an L1 outpoint was credited by a `TxDeposit`: `claimed`, `vault_funding` (`FundsVault` set), `claimable`, `confirming`, `l1_mempool`, `l1_not_found` or `unclaimed` (node could not check L1). `txid` is display byte order (as explorers show it).
- **`VerifyProof`** — `POST /tachi_proofVerify` `{"rip": ...}`. Checks a RIP proof exactly as `Get` with `opts.RIP` returned it (`tx.RIP`) against the node's own root for its final epoch. Invalid proofs are `Valid: false` with a `Reason`, not an error. The root is node-local, so cross-check another node for high-value decisions.

```go
tx, _, err := c.Tx.Get(ctx, txHash, &tachi.TxOptions{HAT: true})
fmt.Println(tx.Type, tx.State, tx.HAT.Proof)

valid, _, err := c.Tx.Validate(ctx, hexTx)
if !valid.Valid {
	log.Fatalf("rejected: %s", valid.Log)
}

resp, _, err := c.Tx.BroadcastSync(ctx, hexTx)

fee, _, err := c.Tx.FeeEstimateWithOptions(ctx, &tachi.FeeEstimateOptions{Type: "transfer"})
fmt.Println("use", fee.RecommendedFeeSat, "sat")

st, _, err := c.Tx.Status(ctx, txHash)
fmt.Println(st.Finality, st.L1SettlementTxid)
```

### VTXO

```go
c.VTXO.Get(ctx, id string) (*VTXOResponse, *Response, error)
c.VTXO.Locked(ctx, vault string) (*LockedVTXOsResponse, *Response, error)
c.VTXO.List(ctx, page, pageSize int) (*ListVTXOsResponse, *Response, error)
```

`VTXOResponse{ID, Owner, Amount, Spent, Height, Script, Locked,
VaultAddress, BTCHeight, BTCTimestamp}` — `BTCHeight`/`BTCTimestamp` are the
Bitcoin L1 deposit block info (unset for non-deposit VTXOs).

- **`Get`** — `GET /tachi_vtxo?id=`. Single VTXO by its 64-char hex ID.
- **`Locked`** — `GET /tachi_vtxoLocked?vault=`. All VTXOs currently locked to a vault address.
- **`List`** — `GET /tachi_listVtxos`. Page-number paginated, all VTXOs (spent and unspent), height descending.

```go
vtxo, _, err := c.VTXO.Get(ctx, vtxoID)
fmt.Println(vtxo.Amount, vtxo.Spent)

locked, _, err := c.VTXO.Locked(ctx, vaultAddress)
fmt.Println(locked.Count, "VTXOs locked to", locked.Vault)
```

### Vault

```go
c.Vault.List(ctx, user string, page, pageSize int) (*ListVaultsResponse, *Response, error)
c.Vault.Get(ctx, vaultID string) (*VaultResponse, *Response, error)
c.Vault.Exits(ctx, vaultID string) (*VaultExitsResponse, *Response, error)
```

- **`List`** — `GET /tachi_listVaults?user=`. Page-number paginated vaults owned by `user` (a public key or taproot address). `VaultListItem{VaultID, Name, State, LatestStateNum, FundingTxid, FundingVout, Address, CSVDelay, Threshold, QuorumKeyset, UserKey}` — the last four (reconstruction params) are only populated with `WithAPIKey` set to a master or vault-scoped key; omitted otherwise. `Name` is an untrusted, opener-chosen display label — HTML-escape it before rendering.
- **`Get`** — `GET /tachi_vault?vault_id=`. One vault (`VaultListItem` fields, same redaction) plus `LockedSat`/`LockedCount` for the VTXOs escrowed to it. 404 if unknown.
- **`Exits`** — `GET /tachi_vaultExits?vault_id=`. Requires `WithAPIKey` (master or vault-scoped key; 401 otherwise). `VaultExitsResponse{L1Checked, FundingUnspent, FundingConfirmations, LockedCount, Cooperative, Unilateral, FeeRateSatVB, ...}`; each `VaultExitPath` says whether it is `Available` now (or the `Reason` not), who it `Requires`, and its estimated vsize/fee.

```go
vaults, _, err := c.Vault.List(ctx, userPubkeyHex, 1, 50)
for _, v := range vaults.Vaults {
	fmt.Println(v.VaultID, v.Address, v.State)
}
```

### Address

```go
c.Address.Get(ctx, address string) (*AddressResponse, *Response, error)
c.Address.VTXOs(ctx, address string, includeSpent bool) (*AddressVTXOsResponse, *Response, error)
c.Address.Transactions(ctx, address string, opts *AddressTransactionsOptions) (*AddressTransactionsResponse, *Response, error)
c.Address.Balance(ctx, address string) (*BalanceResponse, *Response, error)
c.Address.Nonce(ctx, address string) (*NonceResponse, *Response, error)
c.Address.Mempool(ctx, address string) (*MempoolByAddressResponse, *Response, error)
```

`address` accepts a public key or taproot address (`bc1p`/`tb1p`/`bcrt1p`,
or 32/33-byte hex) throughout this service.

- **`Get`** — `GET /tachi_address`. One-call account summary: `{Pubkey, BalanceSat, Nonce, VTXOCount}`.
- **`VTXOs`** — `GET /tachi_addressVtxos`. Unspent VTXOs by default; pass `includeSpent=true` for full history. Items are `VTXOItem`, the same shape as `VTXOResponse` (see [VTXO](#vtxo)).
- **`Transactions`** — `GET /tachi_addressTransactions`. Height-cursor paginated (`opts.BeforeHeight`, `opts.PageSize`); `opts.AfterHeight` is an exclusive lower bound where the scan stops, and `opts.Type` keeps one tx type — see [Pagination](#pagination). The scan is bounded by a server-side time budget rather than a fixed block count, so a sparse address can return zero transactions along with a valid cursor to keep walking.
- **`Balance`** — `GET /tachi_balance`. `{Pubkey, BalanceSat, AvailableSat, LockedSat, PendingOutSat, PendingInSat, MempoolChecked, Height}`. `BalanceSat` includes locked VTXOs; `AvailableSat` is what the owner can spend now. When `MempoolChecked` is false the pending fields are partial.
- **`Nonce`** — `GET /tachi_nonce`. `{Address, Nonce, NextNonce}` — `Nonce` is the next expected nonce: sign your next EVM tx (`TxDeploy`/`TxCall`) with it. `NextNonce` is deprecated; it equals `Nonce` on current daemons but is one too high on daemons before tachibtc/daemon#162, so don't sign with it. Only EVM txs are nonce-checked. Other tx types sign a nonce the daemon never checks, because spending their VTXOs blocks replays. Deposits spend none, so on retry resend the same signed bytes instead of re-signing. The daemon admits an EVM nonce up to 64 past the next expected one, so you can broadcast N+1 before N commits (count up locally; each tx needs its own unspent VTXOs for gas). A node holds at most 16 of a sender's txs waiting past the next expected nonce (1,024 across all senders), so keep at most 17 in flight, counting the next expected one. One more is rejected with code 9, `queued nonce limit reached`: broadcast any earlier nonce you skipped, wait for some to commit, then send it again. A block still applies them in exact order.
- **`Mempool`** — `GET /tachi_mempoolByAddress`. Pending transactions crediting or spending this address. Poll once for current state, then prefer `WS.Subscribe` for new arrivals instead of re-polling.

```go
acct, _, err := c.Address.Get(ctx, addr)
fmt.Println(acct.BalanceSat, acct.VTXOCount)

vtxos, _, err := c.Address.VTXOs(ctx, addr, false) // unspent only
for _, v := range vtxos.VTXOs {
	fmt.Println(v.ID, v.Amount)
}

nonce, _, err := c.Address.Nonce(ctx, addr)
// sign your next EVM tx with nonce.Nonce
```

### Dashboard

```go
c.Dashboard.Stats(ctx) (*StatsResponse, *Response, error)
c.Dashboard.Supply(ctx) (*SupplyResponse, *Response, error)
c.Dashboard.Search(ctx, q string) (*SearchResponse, *Response, error)
```

- **`Stats`** — `GET /tachi_stats`. Single-call network overview: `{Height, TotalTransactions, TotalAccounts, CurrentEpoch, NodeCount, ChainID, LatestBlockTime, TotalSupplySat, VTXOCount}`.
- **`Supply`** — `GET /tachi_supply`. Just `{TotalSupplySat, VTXOCount}`.
- **`Search`** — `GET /tachi_search?q=`. Auto-detects whether `q` is a tx hash, block height, epoch ID, VTXO ID, or pubkey. `SearchResponse.Type` is one of `"block"`, `"epoch"`, `"tx"`, `"vtxo"`, `"address"`; `.Result` is raw JSON — `json.Unmarshal` it into the matching type (e.g. `GetEpochResponse` for `Type == "epoch"`).

```go
stats, _, err := c.Dashboard.Stats(ctx)
fmt.Println(stats.Height, stats.TotalSupplySat)

found, _, err := c.Dashboard.Search(ctx, "a1b2c3...")
switch found.Type {
case "tx":
	var tx tachi.GetTransactionResponse
	json.Unmarshal(found.Result, &tx)
case "epoch":
	var epoch tachi.GetEpochResponse
	json.Unmarshal(found.Result, &epoch)
}
```

### Bitcoin

```go
c.Bitcoin.RPC(ctx, method string, params interface{}) (json.RawMessage, *Response, error)
```

- **`RPC`** — `POST /`. Forwards a JSON-RPC 1.0 request to the daemon's configured bitcoind. `params` is marshalled as-is into the request's params array/object; pass `nil` for none. Returns the raw `Result` — decode it into whatever shape the specific bitcoind method returns.

Common read-only methods (chain/mempool/tx-decoding) need no auth. Any
other method (wallet, admin, network-mutation) requires `WithAPIKey` set to
the daemon's master `BTC_RPC_API_KEY` — a missing or non-matching key
returns a 403 `*ErrorResponse`.

A bitcoind-level rejection (the HTTP round-trip succeeded, but bitcoind
returned an error object) comes back as a plain `error` wrapping
`*tachi.BitcoinRPCError{Code, Message}`:

```go
raw, _, err := c.Bitcoin.RPC(ctx, "getblockchaininfo", nil)
if err != nil {
	var rpcErr *tachi.BitcoinRPCError
	if errors.As(err, &rpcErr) {
		fmt.Println("bitcoind error", rpcErr.Code, rpcErr.Message)
	}
	log.Fatal(err)
}
var info map[string]interface{}
json.Unmarshal(raw, &info)
fmt.Println(info["blocks"])

// with params
raw, _, err = c.Bitcoin.RPC(ctx, "getblock", []interface{}{blockHash, 1})

// privileged method — requires WithAPIKey(BTC_RPC_API_KEY)
raw, _, err = c.Bitcoin.RPC(ctx, "listwallets", nil)
```

### Sign

```go
c.Sign.Transaction(ctx, tx *RefundTx) (*SignTransactionResponse, *Response, error)
c.Sign.Transfer(ctx, tx *TransferTx) (*TransferCosignResponse, *Response, error)
```

- **`Transaction`** — `POST /tachi_signTransaction`. Fans a PSBT-shaped
  cooperative-refund transaction out to the vault's signing quorum and
  returns it with the collected `tapScriptSig` partials attached. The
  caller must supply `tx.UserSig` (the vault owner's signature)
  before calling; the caller then adds its own final signature and
  finalizes/broadcasts. Returns a 503 `*ErrorResponse` if refund signing is
  disabled on the daemon, or 504 if the signing threshold wasn't reached in
  time.

- **`Transfer`** — `POST /tachi_signTransfer`. Same ceremony as
  `Transaction`, but `Outputs[0]` may be any destination rather than the
  vault's `to_local`. `TransferTx` is an alias of `RefundTx`; the result is
  `TransferCosignResponse{Transfer, Signatures}`. Regtest only: every output
  must be >= 330 sats, `Inputs[0].Sequence`/`Locktime` must encode the
  vault's latest state hint, and every VTXO locked to the vault must belong
  to its owner.

`RefundTx` mirrors PSBT structure (camelCase JSON tags to match the
daemon's reference schema): `{Version, Locktime, Inputs []RefundInput,
Outputs []RefundOutput}`, where `Inputs[0]` is the vault's funding UTXO
(`Prevout`, `Sequence`, `WitnessUtxo`, `TapLeafScript` — the cooperative
leaf, `TapInternalKey`, `SighashType`), `Outputs[0]` is the canonical
`to_local` P2TR, and `UserSig` is the owner's signature over the
cooperative-leaf sighash.

```go
tx := &tachi.RefundTx{
	Version:  2,
	Locktime: 0,
	Inputs: []tachi.RefundInput{{
		Prevout:        tachi.RefundPrevout{Hash: fundingTxid, Index: 0},
		Sequence:       0,
		WitnessUtxo:    tachi.RefundWitnessUtxo{Value: vaultValueSat, Script: vaultScriptHex},
		TapLeafScript:  []tachi.RefundTapLeaf{{LeafVersion: 0xc0, Script: coopLeafScriptHex, ControlBlock: controlBlockHex}},
		TapInternalKey: internalKeyHex,
		SighashType:    0,
	}},
	Outputs: []tachi.RefundOutput{
		{Value: refundValueSat, Script: toLocalScriptHex},
	},
	UserSig: userSigHex, // caller-supplied, over the cooperative-leaf sighash
}
signed, _, err := c.Sign.Transaction(ctx, tx)
if err != nil {
	log.Fatal(err)
}
fmt.Println(signed.Signatures, "quorum signatures collected")
// caller now appends its own signature to signed.Refund and finalizes
```

### EVM

```go
c.EVM.Call(ctx, req *EVMCallRequest) (*EVMCallResponse, *Response, error)
c.EVM.Code(ctx, address string) (*EVMCodeResponse, *Response, error)
c.EVM.Receipt(ctx, hash string) (*EVMReceiptResponse, *Response, error)
c.EVM.Account(ctx, address string) (*EVMAccountResponse, *Response, error)
c.EVM.Storage(ctx, address, slot string) (*EVMStorageResponse, *Response, error)
c.EVM.Logs(ctx, f *EVMLogsFilter) (*EVMLogsResponse, *Response, error)
c.EVM.Pubkey(ctx, address string) (*EVMPubkeyResponse, *Response, error)
```

Addresses are `0x`-prefixed 20-byte hex; hashes are 32-byte hex. All reads are against committed state.

- **`Call`** — `POST /tachi_evmCall` `{from?, to?, data, gas?, nonce?}`. Like `eth_call`: runs calldata without committing. Leave `To` empty to simulate a deploy of `Data` and size its gas limit. Gas is capped at 1,000,000. Pass `Nonce` (the one you will sign with: `EVM.Account(pubkey).Nonce` or `Address.Nonce`'s `Nonce`, not the deprecated `NextNonce`) so a simulated deploy gets the right contract address. Rate-limited per IP (429 `*ErrorResponse`). `EVMCallResponse{Status, GasUsed, ContractAddress, ReturnData, Logs, Error}`.
- **`Code`** — `GET /tachi_evmCode?address=`. Runtime bytecode, `"0x"` when there is none.
- **`Receipt`** — `GET /tachi_evmReceipt?hash=`. Status (1 ok, 0 reverted but applied), gas, fee/refund sats, return data and logs, plus tx hash, height, index, block time, sender and gas params. If the node's CometBFT hasn't indexed the tx, only the stored receipt fields are set. 400 `*ErrorResponse` if there is no receipt.
- **`Account`** — `GET /tachi_evmAccount?address=`. Takes a `0x` address or a Tachi pubkey hex (echoed back as `Pubkey`). `{Address, Pubkey, Nonce, IsContract, CodeSize, CodeHash}`; with a pubkey, `Nonce` is the sender nonce the next tx must use.
- **`Storage`** — `GET /tachi_evmStorage?address=&slot=`. One 32-byte slot value; `slot` is hex of up to 32 bytes, left-padded.
- **`Logs`** — `GET /tachi_evmLogs`. Like `eth_getLogs`: logs from committed SatVM txs between `f.FromHeight` and `f.ToHeight` (0 = tip; at most 2,000 blocks), filtered by `f.Address` and `f.Topics` (topic0..topic3, `""` matches anything). Each `EVMLogItem` adds `TxHash`, `Height`, `TxIndex`. If `Truncated`, call again from `ScannedTo + 1`. At most 4 scans run at once (429 when busy).
- **`Pubkey`** — `GET /tachi_evmPubkey?address=`. Resolves an EVM address to the Bitcoin pubkey it derives from and its P2TR `BitcoinAddress`. Only addresses that signed a tx or owned a VTXO are known (404 otherwise).

`TxEVM` and `EVMReceiptResponse` also carry the sender's P2TR `BitcoinAddress`.

```go
contract := "0x1bcb7ebf2a7bbfa12898d99fc8fb29354a16de58"
res, _, err := c.EVM.Call(ctx, &tachi.EVMCallRequest{To: contract, Data: "0x18160ddd"}) // totalSupply()
if err != nil {
	log.Fatal(err)
}
fmt.Println(res.Status, res.ReturnData)

tx, _, err := c.Tx.Get(ctx, txHash, nil)
if err != nil {
	log.Fatal(err)
}
if tx.EVM != nil && tx.EVM.Executed {
	fmt.Println(tx.EVM.Status, tx.EVM.GasUsed, tx.EVM.FeeSats, tx.EVM.RefundSats)
}
```

### PaymentRequest

```go
c.PaymentRequest.Get(ctx, id string) (*PaymentRequestResponse, *Response, error)
c.PaymentRequest.List(ctx, payee string, opts *ListPaymentRequestsOptions) (*ListPaymentRequestsResponse, *Response, error)
```

- **`Get`** — `GET /tachi_paymentRequest?id=`. One request by ID (the hash of its `payment_request` tx): `{RequestID, Payee, Amount, ExpiryHeight, Memo, CreatedHeight, Status, ClosedHeight, PaidTx, Payer, PaidAmount}`. `Status` is `open`, `paid`, `cancelled` or `expired` as of the next block. `Memo` is untrusted user data. Anyone can pay an open request, so check `Payer` if it must be a specific payer. 404 if unknown.
- **`List`** — `GET /tachi_listPaymentRequests?payee=`. A payee's requests, oldest first, with `Total` (a lower bound when `TotalCapped`). Paginated by `opts.Limit` (default 50, max 500) and `opts.Offset`; `opts` may be nil.

```go
reqs, _, err := c.PaymentRequest.List(ctx, payeePubkey, nil)
for _, r := range reqs.PaymentRequests {
	fmt.Println(r.RequestID, r.Amount, r.Status)
}
```

### Watchtower

```go
c.Watchtower.Status(ctx) (*WatchtowerStatus, *Response, error)
c.Watchtower.Receipts(ctx, vaultID string) ([]BreachReceipt, *Response, error)
c.Watchtower.Receipt(ctx, vaultID string, state uint64) (*BreachReceipt, *Response, error)
```

- **`Status`** — `GET /tachi_watchtower/status`. `WatchtowerStatus{Mode, LastScannedHeight, ReceiptCount, SweepThreshold, BountyConfigured}` — `Mode` is `"detection"`, `"responder"`, or `"initiator"`.
- **`Receipts`** — `GET /tachi_watchtower/receipts`. Pass `""` for `vaultID` to list every receipt, or a specific vault ID to filter.
- **`Receipt`** — `GET /tachi_watchtower/receipts?vault=&state=`. A single breach receipt at a specific broadcast state; 404 if none exists.

`BreachReceipt{VaultID, BroadcastState, LatestState, Classification,
SpendTxID, SpendVout, DetectedHeight, DetectedAt}` — `Classification` is
`"legitimate"`, `"stale"`, or `"anomalous"`.

Both `Status` and the receipt methods return a 503 `*ErrorResponse` if the
daemon has no watchtower configured.

```go
status, _, err := c.Watchtower.Status(ctx)
if err != nil {
	var apiErr *tachi.ErrorResponse
	if errors.As(err, &apiErr) && apiErr.Response.StatusCode == 503 {
		fmt.Println("no watchtower configured")
		return
	}
	log.Fatal(err)
}
fmt.Println(status.Mode, status.ReceiptCount)

receipts, _, err := c.Watchtower.Receipts(ctx, "") // every receipt
for _, r := range receipts {
	fmt.Println(r.VaultID, r.Classification)
}
```

### WS (live subscriptions)

```go
c.WS.Subscribe(ctx, opts SubscribeOptions) (*WSConn, error)
```

`SubscribeOptions` — at least one field required, or `Subscribe` returns an
error before opening a connection:

| Field | Alerts delivered |
|---|---|
| `Address string` | Incoming vouts to this taproot address or pubkey hex. |
| `Vault string` | Incoming locks into this vault address. |
| `VaultID string` | Watchtower breach receipts for this vault (64-hex). |
| `Blocks bool` | Every durably-committed block. |
| `Validators bool` | Every new validator registration. |
| `Txs bool` | Every transaction, pending then committed, unfiltered by Address/Vault. |

Each delivered `WSEvent` sets `Event` to `"tx"`, `"block"`, `"validator"`,
or `"breach"`, with the corresponding field populated (`Tx *WSTxAlert`,
`Block *WSBlockAlert`, `Validator *WSValidatorAlert`, `Breach
*WSBreachAlert`) — one connection can watch multiple filters at once, so
check `Event` before reading the field.

`WSConn` methods: `Events() <-chan WSEvent`, `Err() <-chan error` (receives
at most one error on abnormal termination — nothing on a clean `Close`),
`Close() error` (idempotent). The connection sends periodic pings
internally to detect a dead transport; the server never expects client
messages.

```go
conn, err := c.WS.Subscribe(ctx, tachi.SubscribeOptions{
	Address: ownerPubkeyHex,
	Blocks:  true,
})
if err != nil {
	log.Fatal(err)
}
defer conn.Close()

for {
	select {
	case evt, ok := <-conn.Events():
		if !ok {
			return // channel closed; check conn.Err() for why
		}
		switch evt.Event {
		case "tx":
			fmt.Println("tx", evt.Tx.TxHash, evt.Tx.State)
		case "block":
			fmt.Println("block", evt.Block.Height, evt.Block.TxCount)
		}
	case err := <-conn.Err():
		log.Println("ws error:", err)
		return
	case <-ctx.Done():
		return
	}
}
```

Watchtower breach alerts, unfiltered tx stream, and validator-join alerts
follow the same pattern with different `SubscribeOptions`:

```go
// every breach alert for one vault
conn, _ := c.WS.Subscribe(ctx, tachi.SubscribeOptions{VaultID: vaultIDHex})

// every transaction on the chain, unfiltered
conn, _ := c.WS.Subscribe(ctx, tachi.SubscribeOptions{Txs: true})

// new validator joins
conn, _ := c.WS.Subscribe(ctx, tachi.SubscribeOptions{Validators: true})
```

## Escaping untrusted fields

A handful of response fields are set by other chain participants and are
not sanitized by the daemon — most notably `VaultListItem.Name` (the
display label a vault opener chooses at open time). Treat these as
untrusted input: HTML-escape before rendering in a browser, and don't
interpolate them into shell commands or SQL.

## Examples

Runnable end-to-end examples live in [`examples/`](../examples):
- `examples/basic` exercises read-only calls across most services.
- `examples/websocket` opens a block-alert subscription and prints one event.
