package httphandlers

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	visitorTTL      = 10 * time.Minute
	cleanupInterval = time.Minute
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// ClientRateLimiter applies an in-memory token bucket to each direct client
// address. Deployments behind a proxy should rate-limit at the edge or replace
// the client-key logic with one that trusts only their proxy's forwarding
// headers.
type ClientRateLimiter struct {
	mu          sync.Mutex
	visitors    map[string]*visitor
	limit       rate.Limit
	burst       int
	lastCleanup time.Time
}

func NewClientRateLimiter(requestsPerSecond float64, burst int) *ClientRateLimiter {
	return &ClientRateLimiter{
		visitors:    make(map[string]*visitor),
		limit:       rate.Limit(requestsPerSecond),
		burst:       burst,
		lastCleanup: time.Now(),
	}
}

func (l *ClientRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientAddress(r.RemoteAddr), time.Now()) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (l *ClientRateLimiter) allow(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) >= cleanupInterval {
		for key, current := range l.visitors {
			if now.Sub(current.lastSeen) >= visitorTTL {
				delete(l.visitors, key)
			}
		}
		l.lastCleanup = now
	}

	current, ok := l.visitors[client]
	if !ok {
		current = &visitor{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.visitors[client] = current
	}
	current.lastSeen = now
	return current.limiter.Allow()
}

func clientAddress(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
