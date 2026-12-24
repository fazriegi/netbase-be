package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/token"
	"github.com/google/uuid"
)

func TestRequestSecurity(t *testing.T) {
	sec := RequestSecurity([]string{"http://localhost:5173"})

	handler := sec(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			if _, err := io.ReadAll(r.Body); err != nil {
				if errors.Is(err, ErrRequestBodyTooLarge) {
					w.WriteHeader(http.StatusRequestEntityTooLarge)
					return
				}
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	}))

	largeBody := bytes.Repeat([]byte("a"), MaxRequestBodyBytes+100)

	tests := []struct {
		name           string
		method         string
		origin         string
		contentType    string
		body           []byte
		contentLength  int64 // set to -1 to simulate Transfer-Encoding: chunked
		expectedStatus int
	}{
		{
			name:           "GET without Content-Type and Origin",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "POST valid JSON with allowed Origin",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			contentType:    "application/json; charset=utf-8",
			body:           []byte(`{"username":"test"}`),
			expectedStatus: http.StatusOK,
		},
		{
			name:           "POST with trailing slash Origin is allowed",
			method:         http.MethodPost,
			origin:         "http://localhost:5173/",
			contentType:    "application/json",
			body:           []byte(`{"ok":true}`),
			expectedStatus: http.StatusOK,
		},
		{
			name:           "POST with disallowed Origin returns 403",
			method:         http.MethodPost,
			origin:         "https://evil.example.com",
			contentType:    "application/json",
			body:           []byte(`{"username":"test"}`),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "POST empty body without Content-Type is allowed",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "POST text/plain Content-Type returns 415",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			contentType:    "text/plain",
			body:           []byte("hello"),
			expectedStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:           "POST chunked encoding with text/plain returns 415",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			contentType:    "text/plain",
			body:           []byte("hello"),
			contentLength:  -1,
			expectedStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:           "POST declared Content-Length > 1MB returns 413",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			contentType:    "application/json",
			body:           largeBody,
			expectedStatus: http.StatusRequestEntityTooLarge,
		},
		{
			name:           "POST chunked > 1MB rejected by bodyLimitReadCloser with 413",
			method:         http.MethodPost,
			origin:         "http://localhost:5173",
			contentType:    "application/json",
			body:           largeBody,
			contentLength:  -1,
			expectedStatus: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader io.Reader
			if tc.body != nil {
				bodyReader = bytes.NewReader(tc.body)
			}

			req := httptest.NewRequest(tc.method, "/v1/login", bodyReader)
			if tc.contentLength != 0 {
				req.ContentLength = tc.contentLength
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != tc.expectedStatus {
				t.Fatalf("expected %d, got %d", tc.expectedStatus, w.Code)
			}
		})
	}
}

func TestRateLimitAuth(t *testing.T) {
	okHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}

	t.Run("sequential per IP and Retry-After", func(t *testing.T) {
		handler := RateLimitAuth(2, time.Second, okHandler)

		testCases := []struct {
			name               string
			ipAddr             string
			expectedStatusCode int
		}{
			{"1234 first", "192.0.2.1:1234", http.StatusOK},
			{"1234 second", "192.0.2.1:1234", http.StatusOK},
			{"1234 third blocked", "192.0.2.1:1234", http.StatusTooManyRequests},
			{"5678 separate IP allowed", "192.0.2.2:5678", http.StatusOK},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, "/v1/login", nil)
				req.RemoteAddr = tc.ipAddr
				w := httptest.NewRecorder()

				handler.ServeHTTP(w, req)
				if w.Code != tc.expectedStatusCode {
					t.Fatalf("expected %d, got %d", tc.expectedStatusCode, w.Code)
				}
				if tc.expectedStatusCode == http.StatusTooManyRequests && w.Header().Get("Retry-After") == "" {
					t.Fatal("expected non-empty Retry-After header on 429")
				}
			})
		}
	})

	t.Run("window resets after duration", func(t *testing.T) {
		handler := RateLimitAuth(1, 50*time.Millisecond, okHandler)

		// Request 1: 200
		req1 := httptest.NewRequest(http.MethodPost, "/v1/login", nil)
		req1.RemoteAddr = "192.0.2.10:1234"
		w1 := httptest.NewRecorder()
		handler.ServeHTTP(w1, req1)
		if w1.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w1.Code)
		}

		// Request 2 (still within window): 429
		req2 := httptest.NewRequest(http.MethodPost, "/v1/login", nil)
		req2.RemoteAddr = "192.0.2.10:1234"
		w2 := httptest.NewRecorder()
		handler.ServeHTTP(w2, req2)
		if w2.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429, got %d", w2.Code)
		}

		// Wait for window to expire -> should return 200 again
		time.Sleep(60 * time.Millisecond)

		req3 := httptest.NewRequest(http.MethodPost, "/v1/login", nil)
		req3.RemoteAddr = "192.0.2.10:1234"
		w3 := httptest.NewRecorder()
		handler.ServeHTTP(w3, req3)
		if w3.Code != http.StatusOK {
			t.Fatalf("expected 200 after window reset, got %d", w3.Code)
		}
	})

	t.Run("concurrent requests", func(t *testing.T) {
		concurrentH := RateLimitAuth(2, time.Second, okHandler)

		var (
			wg        sync.WaitGroup
			okCount   atomic.Int32
			denyCount atomic.Int32
		)

		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodPost, "/v1/login", nil)
				req.RemoteAddr = "192.0.2.99:1234"
				w := httptest.NewRecorder()

				concurrentH.ServeHTTP(w, req)

				switch w.Code {
				case http.StatusOK:
					okCount.Add(1)
				case http.StatusTooManyRequests:
					denyCount.Add(1)
				default:
					t.Errorf("unexpected status code: %d", w.Code)
				}
			}()
		}

		wg.Wait()
		if okCount.Load() != 2 || denyCount.Load() != 18 {
			t.Fatalf("expected 2 OK and 18 denied, got %d OK and %d denied", okCount.Load(), denyCount.Load())
		}
	})
}

func TestMiddlewareAuth(t *testing.T) {
	tests := []struct {
		name           string
		cookie         *http.Cookie
		expectedStatus int
	}{
		{
			name:           "missing access_token cookie returns 401",
			cookie:         nil,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "empty access_token cookie returns 401",
			cookie:         &http.Cookie{Name: "access_token", Value: ""},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid token returns 401",
			cookie:         &http.Cookie{Name: "access_token", Value: "invalid.jwt.token"},
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			handler := MiddlewareAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/v1/profile", nil)
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != tc.expectedStatus {
				t.Fatalf("expected %d, got %d", tc.expectedStatus, w.Code)
			}
			if nextCalled {
				t.Fatal("next handler should not be called on unauthorized request")
			}
		})
	}

	t.Run("valid token forwards request with user_id in context", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "test-secret-key-32-bytes-minimum")

		wantUserID := uuid.New()
		accessToken, err := token.GenerateAccessToken(wantUserID.String())
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}

		var gotUserID uuid.UUID
		handler := MiddlewareAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := pkg.UserIDFromContext(r.Context())
			if !ok {
				t.Fatal("expected user_id in context")
			}
			gotUserID = id
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodGet, "/v1/profile", nil)
		req.AddCookie(&http.Cookie{Name: "access_token", Value: accessToken})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if gotUserID != wantUserID {
			t.Fatalf("expected user_id %s, got %s", wantUserID, gotUserID)
		}
	})
}
