package l402

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestMockServerLifecycle(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/data": 10,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	url := server.URL()
	if url == "" {
		t.Fatal("server URL should not be empty")
	}
	t.Logf("Mock server running at: %s", url)
}

func TestMockServerEmptyEndpoints(t *testing.T) {
	_, err := NewMockServer(map[string]uint64{})
	if err == nil {
		t.Fatal("expected error for empty endpoints")
	}
}

func TestClientLifecycle(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/data": 10,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	if spent := client.TotalSpent(); spent != 0 {
		t.Fatalf("expected 0 spent, got %d", spent)
	}
}

func TestGetRequestWithPayment(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/data": 10,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	resp, err := client.Get(server.URL() + "/api/data")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	if resp.Status != 200 {
		t.Errorf("expected status 200, got %d", resp.Status)
	}

	if !resp.Paid {
		t.Error("expected paid=true")
	}

	if resp.Receipt == nil {
		t.Fatal("expected receipt, got nil")
	}

	if resp.Receipt.AmountSats == 0 {
		t.Error("expected non-zero amount in receipt")
	}

	if resp.Receipt.PaymentHash == "" {
		t.Error("expected non-empty payment hash")
	}

	if resp.Receipt.Preimage == "" {
		t.Error("expected non-empty preimage")
	}

	t.Logf("Response: status=%d, paid=%v, amount=%d sats, fee=%d sats",
		resp.Status, resp.Paid, resp.Receipt.AmountSats, resp.Receipt.FeeSats)
}

func TestTotalSpentAfterPayment(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/data": 10,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	_, err = client.Get(server.URL() + "/api/data")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	spent := client.TotalSpent()
	if spent == 0 {
		t.Error("expected non-zero total spent after payment")
	}
	t.Logf("Total spent: %d sats", spent)
}

func TestReceipts(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/data": 10,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	// No receipts initially
	receipts, err := client.Receipts()
	if err != nil {
		t.Fatalf("Receipts failed: %v", err)
	}
	if len(receipts) != 0 {
		t.Errorf("expected 0 receipts, got %d", len(receipts))
	}

	// Make a request
	_, err = client.Get(server.URL() + "/api/data")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	// Should have one receipt
	receipts, err = client.Receipts()
	if err != nil {
		t.Fatalf("Receipts failed: %v", err)
	}
	if len(receipts) != 1 {
		t.Fatalf("expected 1 receipt, got %d", len(receipts))
	}

	r := receipts[0]
	if r.AmountSats == 0 {
		t.Error("expected non-zero amount")
	}
	if r.PaymentHash == "" {
		t.Error("expected non-empty payment hash")
	}
	if r.ResponseStatus != 200 {
		t.Errorf("expected response status 200, got %d", r.ResponseStatus)
	}
	if r.TotalCostSats() == 0 {
		t.Error("expected non-zero total cost")
	}
	t.Logf("Receipt: endpoint=%s, amount=%d, fee=%d, total=%d, hash=%s",
		r.Endpoint, r.AmountSats, r.FeeSats, r.TotalCostSats(), r.PaymentHash)
}

func TestMultipleEndpoints(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{
		"/api/cheap":     5,
		"/api/expensive": 100,
	})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 200)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	resp1, err := client.Get(server.URL() + "/api/cheap")
	if err != nil {
		t.Fatalf("Get cheap failed: %v", err)
	}
	if resp1.Status != 200 {
		t.Errorf("expected 200, got %d", resp1.Status)
	}

	resp2, err := client.Get(server.URL() + "/api/expensive")
	if err != nil {
		t.Fatalf("Get expensive failed: %v", err)
	}
	if resp2.Status != 200 {
		t.Errorf("expected 200, got %d", resp2.Status)
	}

	receipts, err := client.Receipts()
	if err != nil {
		t.Fatalf("Receipts failed: %v", err)
	}
	if len(receipts) != 2 {
		t.Fatalf("expected 2 receipts, got %d", len(receipts))
	}
}

func TestReceiptTotalCost(t *testing.T) {
	r := &Receipt{
		AmountSats: 100,
		FeeSats:    5,
	}
	if r.TotalCostSats() != 105 {
		t.Errorf("expected 105, got %d", r.TotalCostSats())
	}
}

func TestNilClientError(t *testing.T) {
	_, err := NewMockClient(nil, 100)
	if err == nil {
		t.Fatal("expected error for nil server")
	}
}

func TestClosedClientError(t *testing.T) {
	server, err := NewMockServer(map[string]uint64{"/api/data": 10})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer server.Close()

	client, err := NewMockClient(server, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}

	client.Close()

	_, err = client.Get(server.URL() + "/api/data")
	if err == nil {
		t.Fatal("expected error for closed client")
	}
}

func TestConsecutiveRustFFIErrors(t *testing.T) {
	mockServer, err := NewMockServer(map[string]uint64{"/api/data": 10})
	if err != nil {
		t.Fatalf("NewMockServer failed: %v", err)
	}
	defer mockServer.Close()

	client, err := NewMockClient(mockServer, 100)
	if err != nil {
		t.Fatalf("NewMockClient failed: %v", err)
	}
	defer client.Close()

	// Untrusted HTTP server returning malformed 402 challenges that trigger
	// consecutive Rust FFI errors through lastError().
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/malformed":
			w.Header().Set("WWW-Authenticate", "L402 broken")
			w.WriteHeader(http.StatusPaymentRequired)
		case "/zero-amount":
			w.Header().Set("WWW-Authenticate", `L402 macaroon="YWJj", invoice="lnbc1qtest"`)
			w.WriteHeader(http.StatusPaymentRequired)
		default:
			w.WriteHeader(http.StatusPaymentRequired)
		}
	}))
	defer badServer.Close()

	// Trigger multiple consecutive Rust-side FFI errors on GET and POST.
	// Before fixing lastError() ownership, this deterministically double-freed
	// Rust's thread-local LAST_ERROR CString and crashed the process.
	cases := []struct {
		name      string
		call      func() (*Response, error)
		wantMatch string
	}{
		{
			name:      "missing challenge header",
			call:      func() (*Response, error) { return client.Get(badServer.URL + "/missing") },
			wantMatch: "WWW-Authenticate",
		},
		{
			name:      "malformed challenge header",
			call:      func() (*Response, error) { return client.Get(badServer.URL + "/malformed") },
			wantMatch: "invalid L402 challenge",
		},
		{
			name:      "zero-amount invoice",
			call:      func() (*Response, error) { return client.Post(badServer.URL+"/zero-amount", `{"a":1}`) },
			wantMatch: "explicit invoice amount",
		},
		{
			name:      "invalid URL",
			call:      func() (*Response, error) { return client.Get("://bad-url") },
			wantMatch: "HTTP error",
		},
	}

	for round := 0; round < 5; round++ {
		for _, tc := range cases {
			resp, err := tc.call()
			if err == nil {
				t.Fatalf("round %d (%s): expected error, got response %+v", round, tc.name, resp)
			}
			if !strings.Contains(err.Error(), tc.wantMatch) {
				t.Errorf("round %d (%s): expected error containing %q, got %q", round, tc.name, tc.wantMatch, err.Error())
			}
		}
	}

	// Verify concurrent goroutines hitting Rust FFI errors remain isolated and safe.
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				if id%2 == 0 {
					if _, err := client.Get(badServer.URL + "/malformed"); err == nil || !strings.Contains(err.Error(), "invalid L402 challenge") {
						errCh <- err
					}
				} else {
					if _, err := client.Get(badServer.URL + "/zero-amount"); err == nil || !strings.Contains(err.Error(), "explicit invoice amount") {
						errCh <- err
					}
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for unexpected := range errCh {
		t.Errorf("concurrent FFI error mismatch: %v", unexpected)
	}

	// Client must still work cleanly after errors.
	resp, err := client.Get(mockServer.URL() + "/api/data")
	if err != nil {
		t.Fatalf("Get after errors failed: %v", err)
	}
	if resp.Status != 200 || !resp.Paid {
		t.Fatalf("unexpected response after errors: %+v", resp)
	}
}
