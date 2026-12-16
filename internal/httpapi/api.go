// Package httpapi exposes the ledger over HTTP.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/TeeraBest/go-ledger/internal/ledger"
)

func New(s ledger.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		write(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/accounts", func(w http.ResponseWriter, r *http.Request) {
		var a ledger.Account
		if !read(w, r, &a) {
			return
		}
		if err := s.CreateAccount(r.Context(), a); err != nil {
			fail(w, err)
			return
		}
		write(w, http.StatusCreated, a)
	})
	mux.HandleFunc("GET /v1/accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		a, err := s.GetAccount(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		write(w, http.StatusOK, a)
	})
	mux.HandleFunc("POST /v1/transfers", func(w http.ResponseWriter, r *http.Request) {
		var req ledger.TransferRequest
		if !read(w, r, &req) {
			return
		}
		t, replayed, err := s.Post(r.Context(), r.Header.Get("Idempotency-Key"), req)
		switch {
		case err != nil:
			fail(w, err)
		case replayed:
			w.Header().Set("Idempotent-Replay", "true")
			write(w, http.StatusOK, t)
		default:
			write(w, http.StatusCreated, t)
		}
	})
	return mux
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || !atEOF(dec) {
		write(w, http.StatusBadRequest, map[string]string{"error": "malformed JSON body"})
		return false
	}
	return true
}

// atEOF reports whether nothing follows the first JSON value. Without this,
// a body like `{...} {...}` would silently ignore the second object.
func atEOF(dec *json.Decoder) bool {
	return errors.Is(dec.Decode(&struct{}{}), io.EOF)
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ledger.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, ledger.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ledger.ErrExists):
		status = http.StatusConflict
	case errors.Is(err, ledger.ErrInsufficientFunds), errors.Is(err, ledger.ErrCurrencyMismatch),
		errors.Is(err, ledger.ErrKeyReused), errors.Is(err, ledger.ErrOverflow):
		status = http.StatusUnprocessableEntity
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		slog.Error("request failed", "err", err)
		msg = "internal error"
	}
	write(w, status, map[string]string{"error": msg})
}
