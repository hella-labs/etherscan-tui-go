// Package etherscan contains tests for the Etherscan client.
package etherscan

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestFetchTransaction_MockAPI(t *testing.T) {
	tests := []struct {
		name         string
		responseBody string
		expectedErr  string
		expectedHash string
	}{
		{
			name:         "Success",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":{"hash":"0x123","blockNumber":"0xb","type":"0x2"}}`,
			expectedHash: "0x123",
		},
		{
			name:         "Success With Timestamp",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":{"hash":"0x456","blockNumber":"0x2"}}`,
			expectedHash: "0x456",
		},
		{
			name:         "Rate Limit Error (String Result)",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":"Max rate limit reached"}`,
			expectedErr:  "Etherscan API error: Max rate limit reached",
		},
		{
			name:         "Explicit Error Object",
			responseBody: `{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"Resource not found"}}`,
			expectedErr:  "Resource not found",
		},
		{
			name:         "Empty Result",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":null}`,
			expectedErr:  "transaction not found or invalid response",
		},
		{
			name:         "Hash Not Found Error (String Result)",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":"Error! Transaction hash not found"}`,
			expectedErr:  "Etherscan API error: Error! Transaction hash not found (Is the hash on the correct network?)",
		},
		{
			name:         "Success Repro Sepolia",
			responseBody: `{"jsonrpc":"2.0","id":1,"result":{"hash":"0xe16e8b72443aaee9c3d4ec42ecd973dc7faf583475f66d5a7ac9ebcce72b32c8","blockNumber":"0x63ef52","type":"0x2"}}`,
			expectedHash: "0xe16e8b72443aaee9c3d4ec42ecd973dc7faf583475f66d5a7ac9ebcce72b32c8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				action := r.URL.Query().Get("action")
				switch action {
				case "eth_getTransactionByHash":
					w.Write([]byte(tt.responseBody)) // nolint:errcheck // mock server
				case "eth_getBlockByNumber":
					w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0", "transactions": ["0x123", "0x456"]}}`)) // nolint:errcheck // mock server
				case "eth_getTransactionReceipt":
					w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"status":"0x1","gasUsed":"0x5208"}}`)) // nolint:errcheck // mock server
				case "eth_blockNumber":
					if tt.name == "Success Repro Sepolia" {
						w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x63ef52"}`)) // nolint:errcheck // mock server
					} else {
						w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0xb"}`)) // nolint:errcheck // mock server
					}
				default:
					w.Write([]byte(tt.responseBody)) // nolint:errcheck // mock server
				}
			})

			server := httptest.NewServer(mockHandler)
			defer server.Close()

			client := NewClient("test-api-key")
			client.baseURL = server.URL

			tx, err := client.FetchTransaction(t.Context(), Hash("0xabc"))

			if tt.expectedErr != "" {
				if err == nil {
					t.Fatalf("Expected error containing '%s', got nil", tt.expectedErr)
				}
				if !strings.Contains(err.Error(), tt.expectedErr) {
					t.Errorf("Expected error containing '%s', got '%v'", tt.expectedErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if tx.Hash != Hash(tt.expectedHash) {
				t.Errorf("Expected hash '%s', got '%s'", tt.expectedHash, tx.Hash)
			}

			if tt.name == "Success" {
				if tx.BlockNumber != "11" {
					t.Errorf("Expected block number '11', got '%s'", tx.BlockNumber)
				}
				if tx.Type != "2 (EIP-1559)" {
					t.Errorf("Expected type '2 (EIP-1559)', got '%s'", tx.Type)
				}
			}

			if tt.name == "Success With Timestamp" {
				expectedTimestamp := "2024-02-20T20:12:48Z"
				if tx.Timestamp != expectedTimestamp {
					t.Errorf("Expected timestamp '%s', got '%s'", expectedTimestamp, tx.Timestamp)
				}
			}
		})
	}
}

func TestFetchLatestBlockNumberAndIsContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("action") {
		case "eth_blockNumber":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x2a"}`))
		case "eth_getCode":
			address := r.URL.Query().Get("address")
			if address == "0xeoa" {
				w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x"}`))
			} else {
				w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"0x60006000"}`))
			}
		default:
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"not found"}}`))
		}
	}))
	defer server.Close()

	client := NewClient("test")
	client.baseURL = server.URL

	if got, err := client.FetchLatestBlockNumber(t.Context()); err != nil || got != "0x2a" {
		t.Fatalf("FetchLatestBlockNumber() = %q, %v", got, err)
	}
	if got, err := client.IsContract(t.Context(), "0xcontract"); err != nil || !got {
		t.Fatalf("IsContract(contract) = %v, %v", got, err)
	}
	if got, err := client.IsContract(t.Context(), "0xeoa"); err != nil || got {
		t.Fatalf("IsContract(eoa) = %v, %v", got, err)
	}

	noKey := NewClient("")
	if _, err := noKey.IsContract(t.Context(), "0xcontract"); err == nil {
		t.Error("IsContract should reject a missing API key")
	}
	if _, err := noKey.FetchLatestBlockNumber(t.Context()); err == nil {
		t.Error("FetchLatestBlockNumber should reject a missing API key")
	}
	if _, err := noKey.FetchBlockReward(t.Context(), "0x1"); err == nil {
		t.Error("FetchBlockReward should reject a missing API key")
	}
}

func TestFetchNextAndPreviousTransactionHash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		action := r.URL.Query().Get("action")
		tag := r.URL.Query().Get("tag")
		switch {
		case action == "eth_getBlockByNumber" && tag == "0xa":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0","transactions":["0x1","0x2","0x3"]}}`))
		case action == "eth_getBlockByNumber" && tag == "0xb":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0","transactions":["0x4","0x5"]}}`))
		case action == "eth_getBlockByNumber" && tag == "0x9":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0","transactions":["0xff"]}}`))
		case action == "getblockreward":
			w.Write([]byte(`{"status":"1","message":"OK","result":{"blockReward":"0x0"}}`))
		default:
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"not found"}}`))
		}
	}))
	defer server.Close()

	client := NewClient("test")
	client.baseURL = server.URL

	middle := &Transaction{Hash: "0x2", BlockNumber: "10"}
	if got, err := client.FetchNextTransactionHash(t.Context(), middle); err != nil || got != "0x3" {
		t.Fatalf("next in block = %q, %v", got, err)
	}
	if got, err := client.FetchPreviousTransactionHash(t.Context(), middle); err != nil || got != "0x1" {
		t.Fatalf("previous in block = %q, %v", got, err)
	}

	last := &Transaction{Hash: "0x3", BlockNumber: "10"}
	if got, err := client.FetchNextTransactionHash(t.Context(), last); err != nil || got != "0x4" {
		t.Fatalf("next across blocks = %q, %v", got, err)
	}
	first := &Transaction{Hash: "0x1", BlockNumber: "10"}
	if got, err := client.FetchPreviousTransactionHash(t.Context(), first); err != nil || got != "0xff" {
		t.Fatalf("previous across blocks = %q, %v", got, err)
	}

	if _, err := client.FetchNextTransactionHash(t.Context(), nil); err == nil {
		t.Error("expected nil transaction error")
	}
	if _, err := client.FetchPreviousTransactionHash(t.Context(), &Transaction{}); err == nil {
		t.Error("expected missing block number error")
	}
}

func TestClient_ChainID(t *testing.T) {
	client := NewClient("test")
	if client.ChainID() != 1 {
		t.Errorf("Expected default chain ID 1, got %d", client.ChainID())
	}

	client.SetChainID(11155111)
	if client.ChainID() != 11155111 {
		t.Errorf("Expected chain ID 11155111, got %d", client.ChainID())
	}
}

func TestFetchTransactionReceipt(t *testing.T) {
	tests := []struct {
		name           string
		responseBody   string
		expectedStatus string
	}{
		{
			name:           "Success",
			responseBody:   `{"jsonrpc":"2.0","id":1,"result":{"status":"0x1","gasUsed":"0x5208"}}`,
			expectedStatus: "success",
		},
		{
			name:           "Failed",
			responseBody:   `{"jsonrpc":"2.0","id":1,"result":{"status":"0x0","gasUsed":"0x5208"}}`,
			expectedStatus: "failed",
		},
		{
			name:           "Pending",
			responseBody:   `{"jsonrpc":"2.0","id":1,"result":null}`,
			expectedStatus: "Pending",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(tt.responseBody)) // nolint:errcheck // mock server
			}))
			defer server.Close()

			client := NewClient("test")
			client.baseURL = server.URL

			status, _, _, _, err := client.FetchTransactionReceipt(t.Context(), Hash("0xabc"))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if status != tt.expectedStatus {
				t.Errorf("Expected status %s, got %s", tt.expectedStatus, status)
			}
		})
	}
}

func TestFetchBlockDetails(t *testing.T) {
	tests := []struct {
		name        string
		blockNumber string
		expectedTag string
	}{
		{
			name:        "Decimal Block Number",
			blockNumber: "123",
			expectedTag: "0x7b", // 123 in hex
		},
		{
			name:        "Hex Block Number",
			blockNumber: "0x7b",
			expectedTag: "0x7b",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedTag string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				action := r.URL.Query().Get("action")
				w.Header().Set("Content-Type", "application/json")
				if action == "eth_getBlockByNumber" {
					capturedTag = r.URL.Query().Get("tag")
					w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0", "transactions": []}}`))
				} else if action == "getblockreward" {
					w.Write([]byte(`{"status":"1", "message":"OK", "result":{"blockReward":"0x0"}}`))
				}
			}))
			defer server.Close()

			client := NewClient("test")
			client.baseURL = server.URL

			_, err := client.FetchBlockDetails(t.Context(), tt.blockNumber)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if capturedTag != tt.expectedTag {
				t.Errorf("Expected tag %s, got %s", tt.expectedTag, capturedTag)
			}
		})
	}
}

func TestFetchBlockDetails_Reward(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		action := r.URL.Query().Get("action")
		if action == "eth_getBlockByNumber" {
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"timestamp":"0x65d507c0", "transactions": [], "baseFeePerGas": "0x7"}}`))
		} else if action == "getblockreward" {
			// "0xde0b6b3a7640000" is 1 ETH
			w.Write([]byte(`{"status":"1", "message":"OK", "result":{"blockReward":"0xde0b6b3a7640000"}}`))
		}
	}))
	defer server.Close()

	client := NewClient("test")
	client.baseURL = server.URL

	details, err := client.FetchBlockDetails(t.Context(), "123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(details.BlockReward, "1 ETH") {
		t.Errorf("Expected BlockReward to contain '1 ETH', got %s", details.BlockReward)
	}
}

func TestFetchContractABIs(t *testing.T) {
	responses := map[string]string{
		"0xtoken":      `{"status":"1","message":"OK","result":[{"ABI":"[\"token\"]","Proxy":"0","Implementation":""}]}`,
		"0xproxy":      `{"status":"1","message":"OK","result":[{"ABI":"[\"proxy\"]","Proxy":"1","Implementation":"0ximpl"}]}`,
		"0ximpl":       `{"status":"1","message":"OK","result":[{"ABI":"[\"impl\"]","Proxy":"0","Implementation":""}]}`,
		"0xproxy2":     `{"status":"1","message":"OK","result":[{"ABI":"[\"proxy\"]","Proxy":"1","Implementation":"0xunverified"}]}`,
		"0xunverified": `{"status":"1","message":"OK","result":[{"ABI":"Contract source code not verified","Proxy":"0","Implementation":""}]}`,
		"0xbadkey":     `{"status":"0","message":"NOTOK","result":"Invalid API Key"}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("module") != "contract" || q.Get("action") != "getsourcecode" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.Write([]byte(responses[q.Get("address")])) //nolint:errcheck // mock server
	}))
	defer server.Close()

	client := NewClient("test-api-key")
	client.baseURL = server.URL

	tests := []struct {
		address Address
		want    []string
		wantErr string
		notVer  bool
	}{
		{address: "0xtoken", want: []string{`["token"]`}},
		{address: "0xproxy", want: []string{`["proxy"]`, `["impl"]`}},
		{address: "0xproxy2", want: []string{`["proxy"]`}},
		{address: "0xunverified", notVer: true},
		{address: "0xbadkey", wantErr: "Invalid API Key"},
	}
	for _, tt := range tests {
		t.Run(string(tt.address), func(t *testing.T) {
			got, err := client.FetchContractABIs(t.Context(), tt.address)
			switch {
			case tt.notVer:
				if !errors.Is(err, ErrContractNotVerified) {
					t.Errorf("expected ErrContractNotVerified, got %v", err)
				}
			case tt.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("expected error containing %q, got %v", tt.wantErr, err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}
