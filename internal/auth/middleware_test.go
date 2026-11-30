package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireWithBearerTokenAddsTokenToContext(t *testing.T) {
	provider := NewMockProvider()
	handler := Require(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := TokenFromContext(r.Context())
		if !ok {
			t.Fatal("expected token in context")
		}
		if token.UID != "user-1" {
			t.Fatalf("UID = %q, want user-1", token.UID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(Header, BearerPrefix+"test-token-1")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRequireWithSessionCookieAddsTokenToContext(t *testing.T) {
	provider := NewMockProvider()
	handler := Require(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := MustTokenFromContext(r.Context())
		if token.UID != "user-admin" {
			t.Fatalf("UID = %q, want user-admin", token.UID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "test-token-admin"})
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRequireRejectsMissingToken(t *testing.T) {
	provider := NewMockProvider()
	handler := Require(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not run")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestOptionalAllowsInvalidTokenWithoutContext(t *testing.T) {
	provider := NewMockProvider()
	handler := Optional(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := TokenFromContext(r.Context()); ok || token != nil {
			t.Fatalf("expected no token in context, got %#v", token)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(Header, BearerPrefix+"bad-token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}
