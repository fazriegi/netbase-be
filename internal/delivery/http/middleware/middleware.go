package middleware

import (
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/fazriegi/netbase-be/pkg/token"
	"github.com/google/uuid"
)

const MaxRequestBodyBytes = 1 << 20 // 1 MB

var ErrRequestBodyTooLarge = errors.New("http: request body too large")

// bodyLimitReadCloser caps request body reads without touching http.ResponseWriter headers,
// avoiding the net/http MaxBytesReader header race (GO-2026-6859).
type bodyLimitReadCloser struct {
	rc        io.ReadCloser
	remaining int64
}

func (b *bodyLimitReadCloser) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var scratch [1]byte
		n, err := b.rc.Read(scratch[:])
		if n > 0 {
			return 0, ErrRequestBodyTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.rc.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func (b *bodyLimitReadCloser) Close() error {
	return b.rc.Close()
}

func MiddlewareAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("access_token")
		if err != nil || cookie.Value == "" {
			pkg.NewResponse(http.StatusUnauthorized, constant.ErrInvalidToken, nil, nil).HTTP(w)
			return
		}

		claims, err := token.ValidateAccessToken(cookie.Value)
		if err != nil {
			pkg.NewResponse(http.StatusUnauthorized, constant.ErrInvalidToken, nil, nil).HTTP(w)
			return
		}

		parsedUserID, err := uuid.Parse(claims.UserID)
		if err != nil {
			pkg.NewResponse(http.StatusUnauthorized, constant.ErrInvalidToken, nil, nil).HTTP(w)
			return
		}

		ctx := pkg.WithUserID(r.Context(), parsedUserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestSecurity enforces request body size limits and CSRF / Content-Type checks on state-changing methods.
func RequestSecurity(allowedOrigins []string) func(http.Handler) http.Handler {
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" && trimmed != "*" {
			originSet[strings.TrimRight(trimmed, "/")] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > MaxRequestBodyBytes {
				pkg.NewResponse(http.StatusRequestEntityTooLarge, constant.ErrInvalidRequest, nil, nil).HTTP(w)
				return
			}
			if r.Body != nil {
				r.Body = &bodyLimitReadCloser{
					rc:        r.Body,
					remaining: MaxRequestBodyBytes,
				}
			}

			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				if origin := r.Header.Get("Origin"); origin != "" && len(originSet) > 0 {
					normalized := strings.TrimRight(origin, "/")
					if _, ok := originSet[normalized]; !ok {
						pkg.NewResponse(http.StatusForbidden, constant.ErrNotAuthorized, nil, nil).HTTP(w)
						return
					}
				}

				if r.ContentLength != 0 {
					ct := r.Header.Get("Content-Type")
					mediaType, _, err := mime.ParseMediaType(ct)
					if err != nil || mediaType != "application/json" {
						pkg.NewResponse(http.StatusUnsupportedMediaType, constant.ErrInvalidJson, nil, nil).HTTP(w)
						return
					}
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

type ipVisitor struct {
	count       int
	windowStart time.Time
}

// RateLimitAuth limits authentication endpoints to maxRequests per window per IP address.
func RateLimitAuth(maxRequests int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	var (
		mu       sync.Mutex
		visitors = make(map[string]*ipVisitor)
	)

	return func(w http.ResponseWriter, r *http.Request) {
		ip := pkg.ExtractClientIP(r.RemoteAddr)

		now := time.Now()
		mu.Lock()
		if len(visitors) > 10000 {
			for k, v := range visitors {
				if now.Sub(v.windowStart) > window {
					delete(visitors, k)
				}
			}
		}

		v, exists := visitors[ip]
		if !exists || now.Sub(v.windowStart) > window {
			visitors[ip] = &ipVisitor{count: 1, windowStart: now}
			mu.Unlock()
			next(w, r)
			return
		}

		if v.count >= maxRequests {
			retryAfter := int(math.Ceil((window - now.Sub(v.windowStart)).Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			mu.Unlock()

			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			pkg.NewResponse(http.StatusTooManyRequests, "too many requests, please try again later", nil, nil).HTTP(w)
			return
		}

		v.count++
		mu.Unlock()
		next(w, r)
	}
}

func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" || len(requestID) > 64 {
			requestID = uuid.New().String()
		}

		r = r.WithContext(pkg.WithRequestID(r.Context(), requestID))
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (r *statusRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(rec, r)

		if rec.statusCode < http.StatusBadRequest {
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.Method == http.MethodOptions {
				return
			}
		}

		level := slog.LevelInfo
		switch {
		case rec.statusCode >= http.StatusInternalServerError:
			level = slog.LevelError
		case rec.statusCode >= http.StatusBadRequest:
			level = slog.LevelWarn
		}

		reqID, _ := pkg.RequestIDFromContext(r.Context())

		slog.Log(r.Context(), level, "http request",
			"request_id", reqID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.statusCode,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", pkg.ExtractClientIP(r.RemoteAddr),
		)
	})
}
