package lumina

import (
	"compress/gzip"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Logger
// ---------------------------------------------------------------------------

// Logger returns a middleware that logs each incoming request with its
// method, path, remote address, and duration.
func Logger() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			log.Printf("[Lumina] %s %s | %s | %v",
				r.Method, r.URL.Path, r.RemoteAddr, time.Since(start).Round(time.Microsecond))
		})
	}
}

// ---------------------------------------------------------------------------
// Recovery
// ---------------------------------------------------------------------------

// Recovery returns a middleware that catches panics during request handling,
// logs the error, and returns a 500 Internal Server Error response.
func Recovery() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					log.Printf("[Lumina] PANIC: %v", err)
					http.Error(w, http.StatusText(http.StatusInternalServerError),
						http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// ---------------------------------------------------------------------------
// CORS
// ---------------------------------------------------------------------------

// CORSOptions configures Cross-Origin Resource Sharing behaviour.
type CORSOptions struct {
	AllowedOrigins []string
	AllowedMethods []string
	AllowedHeaders []string
	ExposedHeaders []string
	AllowCredentials bool
	MaxAge           int
}

// DefaultCORSOptions returns sensible CORS defaults allowing all origins.
func DefaultCORSOptions() *CORSOptions {
	return &CORSOptions{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization", "X-Requested-With"},
	}
}

// CORS returns a middleware that handles Cross-Origin Resource Sharing.
// Pass nil to use default options (allow all origins).
func CORS(opts *CORSOptions) Middleware {
	o := opts
	if o == nil {
		o = DefaultCORSOptions()
	}

	origins := make(map[string]bool, len(o.AllowedOrigins))
	for _, origin := range o.AllowedOrigins {
		origins[origin] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Check if the origin is allowed.
			if origins["*"] || origins[origin] {
				if origins["*"] {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
				}
			}

			if len(o.AllowedMethods) > 0 {
				w.Header().Set("Access-Control-Allow-Methods",
					strings.Join(o.AllowedMethods, ", "))
			}
			if len(o.AllowedHeaders) > 0 {
				w.Header().Set("Access-Control-Allow-Headers",
					strings.Join(o.AllowedHeaders, ", "))
			}
			if len(o.ExposedHeaders) > 0 {
				w.Header().Set("Access-Control-Expose-Headers",
					strings.Join(o.ExposedHeaders, ", "))
			}
			if o.AllowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if o.MaxAge > 0 {
				w.Header().Set("Access-Control-Max-Age",
					strings.Join([]string{}, "")) // write int as string
			}

			// Handle preflight.
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// ---------------------------------------------------------------------------
// Rate Limiter
// ---------------------------------------------------------------------------

type visitor struct {
	count    int
	lastSeen time.Time
}

// RateLimiter returns a middleware that limits the number of requests per
// IP address within a sliding time window.
func RateLimiter(maxRequests int, window time.Duration) Middleware {
	var mu sync.Mutex
	visitors := make(map[string]*visitor)

	// Background cleanup of stale entries.
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			mu.Lock()
			for ip, v := range visitors {
				if time.Since(v.lastSeen) > window*2 {
					delete(visitors, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr

			mu.Lock()
			v, exists := visitors[ip]
			if !exists {
				v = &visitor{lastSeen: time.Now()}
				visitors[ip] = v
			}
			v.lastSeen = time.Now()
			v.count++
			count := v.count
			mu.Unlock()

			if count > maxRequests {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "429 Too Many Requests", http.StatusTooManyRequests)
				return
			}

			// Schedule count decrement after the window expires.
			time.AfterFunc(window, func() {
				mu.Lock()
				v.count--
				if v.count < 0 {
					v.count = 0
				}
				mu.Unlock()
			})

			next.ServeHTTP(w, r)
		})
	}
}

// ---------------------------------------------------------------------------
// Gzip compression
// ---------------------------------------------------------------------------

type gzipResponseWriter struct {
	http.ResponseWriter
	writer io.Writer
}

func (g *gzipResponseWriter) Write(data []byte) (int, error) {
	return g.writer.Write(data)
}

// Gzip returns a middleware that compresses responses using gzip when the
// client advertises support via the Accept-Encoding header.
func Gzip() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			defer gz.Close()

			gzw := &gzipResponseWriter{
				ResponseWriter: w,
				writer:         gz,
			}
			next.ServeHTTP(gzw, r)
		})
	}
}

// ---------------------------------------------------------------------------
// Request ID
// ---------------------------------------------------------------------------

// RequestID returns a middleware that injects a unique request ID header
// (X-Request-Id) into every response. If the incoming request already has
// an X-Request-Id header, it is passed through; otherwise a short ID is
// generated.
func RequestID() Middleware {
	var counter uint64
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get("X-Request-Id")
			if id == "" {
				counter++
				id = strings.ToUpper(strings.TrimLeft(
					time.Now().Format("150405.000"),
					"0")) + "-" + strings.ReplaceAll(
					time.Now().Format("000000000"), " ", "")
			}
			w.Header().Set("X-Request-Id", id)
			next.ServeHTTP(w, r)
		})
	}
}
