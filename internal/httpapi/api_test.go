package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TeeraBest/go-ledger/internal/ledger"
)

func TestAPI(t *testing.T) {
	h := New(ledger.NewMemory())
	pay := `{"from":"bank","to":"alice","amount":500,"currency":"THB"}`
	steps := []struct {
		name, method, path, key, body string
		want                          int
	}{
		{"health", "GET", "/healthz", "", "", 200},
		{"create bank", "POST", "/v1/accounts", "", `{"id":"bank","currency":"THB","allow_negative":true}`, 201},
		{"create alice", "POST", "/v1/accounts", "", `{"id":"alice","currency":"THB"}`, 201},
		{"duplicate account", "POST", "/v1/accounts", "", `{"id":"alice","currency":"THB"}`, 409},
		{"missing key", "POST", "/v1/transfers", "", pay, 400},
		{"first attempt", "POST", "/v1/transfers", "k1", pay, 201},
		{"safe retry", "POST", "/v1/transfers", "k1", pay, 200},
		{"key reuse", "POST", "/v1/transfers", "k1", strings.Replace(pay, "500", "501", 1), 422},
		{"overdraft", "POST", "/v1/transfers", "k2", `{"from":"alice","to":"bank","amount":999,"currency":"THB"}`, 422},
		{"float amount", "POST", "/v1/transfers", "k3", strings.Replace(pay, "500", "5.5", 1), 400},
		{"unknown account", "GET", "/v1/accounts/nobody", "", "", 404},
	}
	for _, s := range steps {
		req := httptest.NewRequest(s.method, s.path, strings.NewReader(s.body))
		if s.key != "" {
			req.Header.Set("Idempotency-Key", s.key)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != s.want {
			t.Fatalf("%s: got %d, want %d (%s)", s.name, rec.Code, s.want, rec.Body)
		}
	}
}
