package ledger

import "testing"

func TestValidateRejectsBadRequests(t *testing.T) {
	cases := map[string]TransferRequest{
		"empty from":     {From: "", To: "b", Amount: 1, Currency: "THB"},
		"same account":   {From: "a", To: "a", Amount: 1, Currency: "THB"},
		"zero amount":    {From: "a", To: "b", Amount: 0, Currency: "THB"},
		"negative":       {From: "a", To: "b", Amount: -1, Currency: "THB"},
		"bad currency":   {From: "a", To: "b", Amount: 1, Currency: "baht"},
		"lower currency": {From: "a", To: "b", Amount: 1, Currency: "thb"},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			if err := req.Validate(); err != ErrInvalid {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
		})
	}
	if err := (TransferRequest{From: "a", To: "b", Amount: 1, Currency: "THB"}).Validate(); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestValidKey(t *testing.T) {
	if ValidKey("") {
		t.Error("empty key accepted")
	}
	if !ValidKey("k") || !ValidKey(string(make([]byte, MaxKeyLen))) {
		t.Error("key within bounds rejected")
	}
	if ValidKey(string(make([]byte, MaxKeyLen+1))) {
		t.Error("oversized key accepted")
	}
}
