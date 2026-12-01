package tachi

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestVaultService_List(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_listVaults", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "user", "bcrt1puser")
		testQueryParam(t, r, "page", "1")
		testQueryParam(t, r, "page_size", "10")
		writeJSON(t, w, ListVaultsResponse{User: "abcd", Total: 2})
	})
	got, _, err := ts.client.Vault.List(context.Background(), "bcrt1puser", 1, 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.Total != 2 {
		t.Errorf("Total = %d, want 2", got.Total)
	}
}

func TestVaultService_List_APIKeyForwarded(t *testing.T) {
	mux := http.NewServeMux()
	server := setupServer(t, mux)
	c, err := NewClient(WithBaseURL(server), WithAPIKey("mastersecret"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	mux.HandleFunc("/tachi_listVaults", func(w http.ResponseWriter, r *http.Request) {
		testHeader(t, r, "X-Api-Key", "mastersecret")
		writeJSON(t, w, ListVaultsResponse{
			Vaults: []VaultListItem{{VaultID: "v1", CSVDelay: 144, Threshold: 5}},
		})
	})
	got, _, err := c.Vault.List(context.Background(), "bcrt1puser", 0, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Vaults) != 1 || got.Vaults[0].CSVDelay != 144 {
		t.Errorf("Vaults = %+v, unexpected", got.Vaults)
	}
}

func TestVaultService_Get(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_vault", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "vault_id", "82d2")
		_, _ = io.WriteString(w, `{"vault_id":"82d2","name":"Tachometer Test","state":"open","latest_state_num":0,"funding_txid":"5037","funding_vout":0,"address":"bcrt1pqt4d","locked_sat":700,"locked_count":2,"height":1938521}`)
	})
	got, _, err := ts.client.Vault.Get(context.Background(), "82d2")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.VaultID != "82d2" || got.Address != "bcrt1pqt4d" || got.LockedSat != 700 || got.LockedCount != 2 || got.Height != 1938521 {
		t.Errorf("got %+v", got)
	}
}

func TestVaultService_Exits(t *testing.T) {
	mux := http.NewServeMux()
	c, err := NewClient(WithBaseURL(setupServer(t, mux)), WithAPIKey("vaultkey"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	mux.HandleFunc("/tachi_vaultExits", func(w http.ResponseWriter, r *http.Request) {
		testHeader(t, r, "X-Api-Key", "vaultkey")
		testQueryParam(t, r, "vault_id", "82d2")
		_, _ = io.WriteString(w, `{"vault_id":"82d2","state":"open","l1_checked":true,"funding_unspent":true,"funding_confirmations":40,"locked_count":0,"cooperative":{"available":true,"requires":"user + 5-of-7 quorum","threshold":5,"quorum_size":7,"est_vsize":150},"unilateral":{"available":false,"reason":"csv not matured","requires":"user","csv_delay_blocks":144,"blocks_remaining":104,"est_vsize":120},"height":5}`)
	})
	got, _, err := c.Vault.Exits(context.Background(), "82d2")
	if err != nil {
		t.Fatalf("Exits: %v", err)
	}
	if !got.Cooperative.Available || got.Cooperative.QuorumSize != 7 || got.Unilateral.BlocksRemaining == nil || *got.Unilateral.BlocksRemaining != 104 || got.FundingUnspent == nil || !*got.FundingUnspent {
		t.Errorf("got %+v", got)
	}
}
