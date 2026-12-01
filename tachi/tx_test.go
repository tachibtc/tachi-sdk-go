package tachi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestTxService_Get_NoOptions(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_tx", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "hash", "abcd")
		testQueryParamAbsent(t, r, "hat")
		testQueryParamAbsent(t, r, "rip")
		writeJSON(t, w, GetTransactionResponse{TxHash: "abcd", Type: "transfer"})
	})
	got, _, err := ts.client.Tx.Get(context.Background(), "abcd", nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.TxHash != "abcd" {
		t.Errorf("TxHash = %q, want abcd", got.TxHash)
	}
}

func TestTxService_Get_WithHATAndRIP(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_tx", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "hat", "true")
		testQueryParam(t, r, "rip", "true")
		testQueryParam(t, r, "origin_epoch", "3")
		testQueryParam(t, r, "final_epoch", "5")
		writeJSON(t, w, GetTransactionResponse{TxHash: "abcd"})
	})
	_, _, err := ts.client.Tx.Get(context.Background(), "abcd", &TxOptions{
		HAT: true, RIP: true, OriginEpoch: 3, FinalEpoch: 5,
	})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestTxService_Raw(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txRaw", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "hash", "abcd")
		writeJSON(t, w, GetRawTransactionResponse{TxHash: "abcd", Hex: "0102"})
	})
	got, _, err := ts.client.Tx.Raw(context.Background(), "abcd")
	if err != nil {
		t.Fatalf("Raw: %v", err)
	}
	if got.Hex != "0102" {
		t.Errorf("Hex = %q, want 0102", got.Hex)
	}
}

func TestTxService_List(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_listTransactions", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "before_height", "500")
		testQueryParam(t, r, "page_size", "20")
		writeJSON(t, w, ListTransactionsResponse{ScannedFromHeight: 500})
	})
	got, _, err := ts.client.Tx.List(context.Background(), &ListTransactionsOptions{BeforeHeight: 500, PageSize: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.ScannedFromHeight != 500 {
		t.Errorf("ScannedFromHeight = %d, want 500", got.ScannedFromHeight)
	}
}

func TestTxService_List_NilOptions(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_listTransactions", func(w http.ResponseWriter, r *http.Request) {
		testQueryParamAbsent(t, r, "before_height")
		testQueryParamAbsent(t, r, "page_size")
		writeJSON(t, w, ListTransactionsResponse{})
	})
	if _, _, err := ts.client.Tx.List(context.Background(), nil); err != nil {
		t.Fatalf("List: %v", err)
	}
}

func TestTxService_Mempool(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_mempool", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		writeJSON(t, w, MempoolResponse{Count: 3})
	})
	got, _, err := ts.client.Tx.Mempool(context.Background())
	if err != nil {
		t.Fatalf("Mempool: %v", err)
	}
	if got.Count != 3 {
		t.Errorf("Count = %d, want 3", got.Count)
	}
}

func TestTxService_Decode(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txDecode", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		testBody(t, r, map[string]string{"hex": "deadbeef"})
		writeJSON(t, w, TxDecodeResponse{TxHash: "hash1", Type: "deposit"})
	})
	got, _, err := ts.client.Tx.Decode(context.Background(), "deadbeef")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.Type != "deposit" {
		t.Errorf("Type = %q, want deposit", got.Type)
	}
}

func TestTxService_Validate(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txValidate", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		testBody(t, r, map[string]string{"hex": "deadbeef"})
		writeJSON(t, w, TxValidateResponse{Valid: true, Code: 0})
	})
	got, _, err := ts.client.Tx.Validate(context.Background(), "deadbeef")
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !got.Valid {
		t.Errorf("Valid = false, want true")
	}
}

func TestTxService_BroadcastSync(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txBroadcastSync", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		testBody(t, r, map[string]string{"tx": "deadbeef"})
		writeJSON(t, w, CometRPCResponse{JSONRPC: "2.0", ID: 1})
	})
	got, _, err := ts.client.Tx.BroadcastSync(context.Background(), "deadbeef")
	if err != nil {
		t.Fatalf("BroadcastSync: %v", err)
	}
	if got.JSONRPC != "2.0" {
		t.Errorf("JSONRPC = %q, want 2.0", got.JSONRPC)
	}
}

func TestTxService_BroadcastAsync(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txBroadcastAsync", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		testBody(t, r, map[string]string{"tx": "deadbeef"})
		writeJSON(t, w, CometRPCResponse{JSONRPC: "2.0", ID: 1})
	})
	if _, _, err := ts.client.Tx.BroadcastAsync(context.Background(), "deadbeef"); err != nil {
		t.Fatalf("BroadcastAsync: %v", err)
	}
}

func TestTxService_FeeEstimate(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_feeEstimate", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, FeeEstimateResponse{MinFeeSat: 1, AvgFeeSat: 2, RecommendedFeeSat: 2})
	})
	got, _, err := ts.client.Tx.FeeEstimate(context.Background())
	if err != nil {
		t.Fatalf("FeeEstimate: %v", err)
	}
	if got.RecommendedFeeSat != 2 {
		t.Errorf("RecommendedFeeSat = %d, want 2", got.RecommendedFeeSat)
	}
}

func TestTxService_FeeEstimate_Options(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_feeEstimate", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "type", "evm_call")
		testQueryParam(t, r, "gas", "21000")
		w.Header().Set("X-Tachi-Height", "1938513")
		_, _ = io.WriteString(w, `{"min_fee_sat":1,"avg_fee_sat":0,"recommended_fee_sat":1,"type":"evm_call","sample_size":0,"from_height":1938494,"to_height":1938513,"is_estimate":true,"gas_fee_sat":21,"min_gas_price":1,"gas_price_unit":1000}`)
	})
	got, resp, err := ts.client.Tx.FeeEstimateWithOptions(context.Background(), &FeeEstimateOptions{Type: "evm_call", Gas: 21000})
	if err != nil {
		t.Fatalf("FeeEstimate: %v", err)
	}
	if got.GasFeeSat == nil || *got.GasFeeSat != 21 || got.GasPriceUnit != 1000 || got.ToHeight != 1938513 || !got.IsEstimate {
		t.Errorf("got %+v", got)
	}
	if resp.TachiHeight != 1938513 {
		t.Errorf("TachiHeight = %d, want 1938513", resp.TachiHeight)
	}
}

func TestTxService_Status(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txStatus", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "hash", "9796")
		_, _ = io.WriteString(w, `{"tx_hash":"9796","finality":"l1_anchored","code":0,"block_height":1934903,"block_time":1796036872,"epoch":1934900,"epoch_root":"808e","l1_settlement_txid":"7f8d","settled_by_epoch":1938485,"height":1938515}`)
	})
	got, _, err := ts.client.Tx.Status(context.Background(), "9796")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if got.Finality != "l1_anchored" || got.Code == nil || *got.Code != 0 || got.SettledByEpoch == nil || *got.SettledByEpoch != 1938485 {
		t.Errorf("got %+v", got)
	}
}

func TestTxService_Withdraw(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_withdraw", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "tx_hash", "abcd")
		_, _ = io.WriteString(w, `{"tx_hash":"abcd","status":"pending","amount_sat":5000,"dest_script":"5120aa","recorded_height":10,"height":12}`)
	})
	got, _, err := ts.client.Tx.Withdraw(context.Background(), "abcd")
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if got.Status != "pending" || got.AmountSat != 5000 || got.DestScript != "5120aa" || got.RecordedHeight != 10 {
		t.Errorf("got %+v", got)
	}
}

func TestTxService_DepositStatus(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_depositStatus", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "txid", "0c66")
		testQueryParam(t, r, "vout", "1")
		_, _ = io.WriteString(w, `{"txid":"0c66","vout":1,"status":"vault_funding","claimed":false,"funds_vault":"82d2","min_confirmations":1,"height":1938523}`)
	})
	got, _, err := ts.client.Tx.DepositStatus(context.Background(), "0c66", 1)
	if err != nil {
		t.Fatalf("DepositStatus: %v", err)
	}
	if got.Status != "vault_funding" || got.FundsVault != "82d2" || got.Confirmations != nil || got.MinConfirmations != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestTxService_VerifyProof(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_proofVerify", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		testBody(t, r, map[string]interface{}{"rip": map[string]interface{}{"vtxo_id": "aa"}})
		_, _ = io.WriteString(w, `{"valid":false,"reason":"root mismatch","vtxo_id":"aa","origin_epoch":1,"final_epoch":2,"verified":"..."}`)
	})
	got, _, err := ts.client.Tx.VerifyProof(context.Background(), json.RawMessage(`{"vtxo_id":"aa"}`))
	if err != nil {
		t.Fatalf("VerifyProof: %v", err)
	}
	if got.Valid || got.Reason != "root mismatch" || got.FinalEpoch != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestTxService_Decode_EVMFields(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_txDecode", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tx_hash":"aa","type":"evm_call","psbt_bytes":0,"vault_payload_bytes":0,"evm_to":"0xa0fb","evm_data":"0xa9059cbb","gas_limit":67099,"gas_price":1}`)
	})
	got, _, err := ts.client.Tx.Decode(context.Background(), "00")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.EVMTo != "0xa0fb" || got.EVMData != "0xa9059cbb" || got.GasLimit != 67099 || got.GasPrice != 1 {
		t.Errorf("got %+v", got)
	}
}

// Guards added in PR #16 review: each fails before (or instead of) trusting bad input.
func TestReviewGuards(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_feeEstimate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Tachi-Height", "99999999999999999999") // overflows int64
		_, _ = io.WriteString(w, `{}`)
	})
	_, resp, err := ts.client.Tx.FeeEstimate(context.Background())
	if err != nil || resp.TachiHeight != 0 {
		t.Errorf("overflowing X-Tachi-Height: TachiHeight = %d, err = %v; want 0, nil", resp.TachiHeight, err)
	}
	ctx := context.Background()
	if _, _, err := ts.client.Tx.VerifyProof(ctx, nil); err == nil {
		t.Error("VerifyProof(nil): want error")
	}
	if _, _, err := ts.client.EVM.Logs(ctx, &EVMLogsFilter{FromHeight: 1, Topics: make([]string, 5)}); err == nil {
		t.Error("Logs with 5 topics: want error")
	}
	if _, _, err := ts.client.EVM.Logs(ctx, &EVMLogsFilter{FromHeight: -1}); err == nil {
		t.Error("Logs with FromHeight -1: want error")
	}
	if _, _, err := ts.client.Vault.Exits(ctx, "82d2"); err == nil {
		t.Error("Exits without API key: want error")
	}
}
