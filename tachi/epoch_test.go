package tachi

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestEpochService_Get(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_epoch", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "id", "42")
		testQueryParamAbsent(t, r, "hash")
		writeJSON(t, w, GetEpochResponse{Height: 42, Status: "closed"})
	})
	got, _, err := ts.client.Epoch.Get(context.Background(), 42)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Height != 42 || got.Status != "closed" {
		t.Errorf("Get() = %+v, unexpected", got)
	}
}

func TestEpochService_ByHash(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_epoch", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "hash", "abcd1234")
		testQueryParamAbsent(t, r, "id")
		writeJSON(t, w, GetEpochResponse{Hash: "abcd1234"})
	})
	got, _, err := ts.client.Epoch.ByHash(context.Background(), "abcd1234")
	if err != nil {
		t.Fatalf("ByHash: %v", err)
	}
	if got.Hash != "abcd1234" {
		t.Errorf("Hash = %q, want abcd1234", got.Hash)
	}
}

func TestEpochService_List(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_listEpochs", func(w http.ResponseWriter, r *http.Request) {
		testQueryParam(t, r, "page", "1")
		testQueryParam(t, r, "page_size", "5")
		writeJSON(t, w, ListEpochsResponse{Total: 19, Page: 1, PageSize: 5})
	})
	got, _, err := ts.client.Epoch.List(context.Background(), 1, 5)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.Total != 19 {
		t.Errorf("Total = %d, want 19", got.Total)
	}
}

func TestEpochService_Get_SizeFeesProposer(t *testing.T) {
	ts := setup(t)
	ts.mux.HandleFunc("/tachi_epoch", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"hash":"8386","height":1938500,"bitcoin_block_height":null,"status":"closed","timestamp":1796055430,"tx_count":1,"tx_hashes":["aa"],"hat_count":0,"size":512,"fees":{"count":1,"total":7,"min":7,"avg":7,"median":7,"p90":7,"max":7},"proposer":"f125"}`)
	})
	got, _, err := ts.client.Epoch.Get(context.Background(), 1938500)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Size == nil || *got.Size != 512 || got.Fees == nil || got.Fees.P90 != 7 || got.Proposer == nil || *got.Proposer != "f125" {
		t.Errorf("got %+v", got)
	}
}
