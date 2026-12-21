package store_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"url-shortener/internal/handler"
	"url-shortener/internal/model"
	"url-shortener/internal/ratelimit"
	"url-shortener/internal/routes"
	"url-shortener/internal/service"
	"url-shortener/internal/store"

	"github.com/redis/go-redis/v9"
)

type setRecord struct {
	key   string
	value string
	ttl   time.Duration
}

type fakeRedisEntry struct {
	value     string
	expiresAt time.Time
}

// fakeRedisServer is a minimal in-process RESP2 server for testing go-redis
// over net.Pipe without requiring TCP sockets or external network access.
type fakeRedisServer struct {
	mu       sync.Mutex
	data     map[string]fakeRedisEntry
	getCount atomic.Int64
	setCalls []setRecord
	conns    map[net.Conn]struct{}
	closed   atomic.Bool
}

func newFakeRedisServer(t *testing.T) *fakeRedisServer {
	t.Helper()
	s := &fakeRedisServer{
		data:  make(map[string]fakeRedisEntry),
		conns: make(map[net.Conn]struct{}),
	}

	t.Cleanup(func() { s.Close() })
	return s
}

func (s *fakeRedisServer) Dialer(ctx context.Context, network, addr string) (net.Conn, error) {
	if s.closed.Load() {
		return nil, errors.New("fake redis closed")
	}
	clientConn, serverConn := net.Pipe()
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		_ = clientConn.Close()
		_ = serverConn.Close()
		return nil, errors.New("fake redis closed")
	}
	s.conns[serverConn] = struct{}{}
	s.conns[clientConn] = struct{}{}
	s.mu.Unlock()

	go s.handleConn(serverConn)
	return clientConn, nil
}

func (s *fakeRedisServer) Client() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         "fake-redis:6379",
		Dialer:       s.Dialer,
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		MaxRetries:   0,
	})
}

func (s *fakeRedisServer) Close() {
	if s.closed.Swap(true) {
		return
	}
	s.mu.Lock()
	for c := range s.conns {
		_ = c.Close()
	}
	s.conns = make(map[net.Conn]struct{})
	s.mu.Unlock()
}

func (s *fakeRedisServer) SetCalls() []setRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]setRecord, len(s.setCalls))
	copy(out, s.setCalls)
	return out
}

func (s *fakeRedisServer) handleConn(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()

	reader := bufio.NewReader(conn)
	for {
		args, err := readRESPArray(reader)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}

		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "HELLO":
			// Force go-redis to fall back to RESP2.
			_, _ = io.WriteString(conn, "-ERR unknown command 'HELLO'\r\n")
		case "CLIENT", "AUTH", "SELECT":
			_, _ = io.WriteString(conn, "+OK\r\n")
		case "PING":
			_, _ = io.WriteString(conn, "+PONG\r\n")
		case "GET":
			if len(args) < 2 {
				_, _ = io.WriteString(conn, "-ERR wrong number of arguments for 'get'\r\n")
				continue
			}
			s.getCount.Add(1)
			s.mu.Lock()
			entry, ok := s.data[args[1]]
			if ok && !entry.expiresAt.IsZero() && time.Now().After(entry.expiresAt) {
				delete(s.data, args[1])
				ok = false
			}
			s.mu.Unlock()

			if !ok {
				_, _ = io.WriteString(conn, "$-1\r\n")
			} else {
				_, _ = fmt.Fprintf(conn, "$%d\r\n%s\r\n", len(entry.value), entry.value)
			}
		case "SET":
			if len(args) < 3 {
				_, _ = io.WriteString(conn, "-ERR wrong number of arguments for 'set'\r\n")
				continue
			}
			key, val := args[1], args[2]
			var ttl time.Duration
			for i := 3; i < len(args); i++ {
				opt := strings.ToUpper(args[i])
				if (opt == "EX" || opt == "PX") && i+1 < len(args) {
					n, convErr := strconv.ParseInt(args[i+1], 10, 64)
					if convErr == nil {
						if opt == "EX" {
							ttl = time.Duration(n) * time.Second
						} else {
							ttl = time.Duration(n) * time.Millisecond
						}
					}
					i++
				}
			}

			var expiresAt time.Time
			if ttl > 0 {
				expiresAt = time.Now().Add(ttl)
			}

			s.mu.Lock()
			s.data[key] = fakeRedisEntry{value: val, expiresAt: expiresAt}
			s.setCalls = append(s.setCalls, setRecord{key: key, value: val, ttl: ttl})
			s.mu.Unlock()

			_, _ = io.WriteString(conn, "+OK\r\n")
		default:
			_, _ = fmt.Fprintf(conn, "-ERR unknown command '%s'\r\n", cmd)
		}
	}
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil
	}
	count, err := strconv.Atoi(line[1:])
	if err != nil || count < 0 {
		return nil, fmt.Errorf("invalid resp array length: %q", line)
	}
	args := make([]string, 0, count)
	for i := 0; i < count; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimSuffix(lenLine, "\r\n")
		if !strings.HasPrefix(lenLine, "$") {
			return nil, fmt.Errorf("expected bulk string, got %q", lenLine)
		}
		n, err := strconv.Atoi(lenLine[1:])
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid bulk length: %q", lenLine)
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:n]))
	}
	return args, nil
}

type stubPrimaryStore struct {
	mu             sync.Mutex
	items          map[string]model.URL
	dbDelay        time.Duration
	getCalls       atomic.Int64
	incrementCalls atomic.Int64
}

func newStubPrimaryStore(dbDelay time.Duration) *stubPrimaryStore {
	return &stubPrimaryStore{
		items:   make(map[string]model.URL),
		dbDelay: dbDelay,
	}
}

func (s *stubPrimaryStore) seed(item model.URL) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[item.ShortCode] = item
}

func (s *stubPrimaryStore) Create(ctx context.Context, item model.URL) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[item.ShortCode] = item
	return nil
}

func (s *stubPrimaryStore) GetByCode(ctx context.Context, code string) (model.URL, bool, error) {
	s.getCalls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[code]
	return item, ok, nil
}

func (s *stubPrimaryStore) GetByLongURL(ctx context.Context, longURL string) (model.URL, bool, error) {
	s.getCalls.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.items {
		if item.LongURL == longURL {
			return item, true, nil
		}
	}
	return model.URL{}, false, nil
}

func (s *stubPrimaryStore) IncrementClicks(ctx context.Context, code string) (model.URL, bool, error) {
	s.incrementCalls.Add(1)
	if s.dbDelay > 0 {
		select {
		case <-time.After(s.dbDelay):
		case <-ctx.Done():
			return model.URL{}, false, ctx.Err()
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[code]
	if !ok {
		return model.URL{}, false, nil
	}
	item.Clicks++
	s.items[code] = item
	return item, true, nil
}

func newTestRouter(primary service.URLRepository, rdb *redis.Client, ttl time.Duration) http.Handler {
	cached := store.NewCachedURLStore(primary, rdb, ttl)
	svc := service.NewURLService(cached, "http://localhost:8080")
	urlHandler := handler.NewURLHandler(svc)
	healthHandler := handler.NewHealthHandler(nil)
	createLimiter := ratelimit.NewRedisFixedWindow(
		rdb,
		20,
		time.Minute,
		200*time.Millisecond,
	)
	return routes.NewRouter(urlHandler, healthHandler, routes.Config{
		CreateLimiter: createLimiter,
		TrustProxy:    false,
	})
}

func TestCachedURLStore_CacheMissThenHit(t *testing.T) {
	fakeRedis := newFakeRedisServer(t)
	rdb := fakeRedis.Client()
	defer rdb.Close()

	// Simulate Postgres/Neon round-trip latency so miss vs hit latency is measurable.
	primary := newStubPrimaryStore(25 * time.Millisecond)
	primary.seed(model.URL{
		ShortCode: "abc1234",
		LongURL:   "https://example.com/landing",
	})

	router := newTestRouter(primary, rdb, 24*time.Hour)

	// 1st GET: Cache miss -> queries Postgres, populates Redis with TTL, redirects 302.
	start1 := time.Now()
	req1 := httptest.NewRequest(http.MethodGet, "/url/abc1234", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	lat1 := time.Since(start1)

	if rec1.Code != http.StatusFound {
		t.Fatalf("1st GET status = %d, want 302", rec1.Code)
	}
	if loc := rec1.Header().Get("Location"); loc != "https://example.com/landing" {
		t.Fatalf("1st GET Location = %q, want %q", loc, "https://example.com/landing")
	}
	if got := primary.incrementCalls.Load(); got != 1 {
		t.Fatalf("after 1st GET primary IncrementClicks calls = %d, want 1", got)
	}

	// 2nd GET: Cache hit -> reads directly from Redis without waiting on Postgres.
	start2 := time.Now()
	req2 := httptest.NewRequest(http.MethodGet, "/url/abc1234", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	lat2 := time.Since(start2)

	if rec2.Code != http.StatusFound {
		t.Fatalf("2nd GET status = %d, want 302", rec2.Code)
	}
	if loc := rec2.Header().Get("Location"); loc != "https://example.com/landing" {
		t.Fatalf("2nd GET Location = %q, want %q", loc, "https://example.com/landing")
	}

	t.Logf("latency comparison: miss=%v, hit=%v", lat1, lat2)
	if lat2 >= lat1 {
		t.Fatalf("expected cache hit latency (%v) to be faster than cache miss latency (%v)", lat2, lat1)
	}
	if fakeRedis.getCount.Load() != 2 {
		t.Fatalf("redis GET count = %d, want 2", fakeRedis.getCount.Load())
	}

	sets := fakeRedis.SetCalls()
	if len(sets) != 1 || sets[0].key != "url:abc1234" || sets[0].ttl != 24*time.Hour {
		t.Fatalf("unexpected redis SET calls: %+v", sets)
	}

	// Background goroutine should eventually increment clicks in Postgres to 2.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if primary.incrementCalls.Load() == 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := primary.incrementCalls.Load(); got != 2 {
		t.Fatalf("expected async click increment to reach 2, got %d", got)
	}
}

func TestCachedURLStore_FailOpenWhenRedisErrors(t *testing.T) {
	t.Run("redis disconnects mid-flight", func(t *testing.T) {
		fakeRedis := newFakeRedisServer(t)
		rdb := fakeRedis.Client()
		defer rdb.Close()

		primary := newStubPrimaryStore(0)
		primary.seed(model.URL{
			ShortCode: "fail01",
			LongURL:   "https://example.com/fail-open",
		})
		router := newTestRouter(primary, rdb, 24*time.Hour)

		// Shut down Redis to simulate connection failure.
		fakeRedis.Close()

		req := httptest.NewRequest(http.MethodGet, "/url/fail01", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("GET with dead Redis status = %d, want 302 (fail-open)", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://example.com/fail-open" {
			t.Fatalf("Location = %q, want %q", loc, "https://example.com/fail-open")
		}
		if primary.incrementCalls.Load() != 1 {
			t.Fatalf("expected fallback to primary store, got %d calls", primary.incrementCalls.Load())
		}
	})

	t.Run("redis unreachable", func(t *testing.T) {
		rdb := redis.NewClient(&redis.Options{
			Addr: "unreachable-redis:6379",
			Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return nil, errors.New("connection refused")
			},
			DialTimeout:  50 * time.Millisecond,
			ReadTimeout:  50 * time.Millisecond,
			WriteTimeout: 50 * time.Millisecond,
			MaxRetries:   0,
		})
		defer rdb.Close()

		primary := newStubPrimaryStore(0)
		primary.seed(model.URL{
			ShortCode: "fail02",
			LongURL:   "https://example.com/still-works",
		})
		router := newTestRouter(primary, rdb, 24*time.Hour)

		req := httptest.NewRequest(http.MethodGet, "/url/fail02", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("GET with unreachable Redis status = %d, want 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://example.com/still-works" {
			t.Fatalf("Location = %q, want %q", loc, "https://example.com/still-works")
		}
	})
}

func TestCachedURLStore_NegativeCachingAndTTL(t *testing.T) {
	fakeRedis := newFakeRedisServer(t)
	rdb := fakeRedis.Client()
	defer rdb.Close()

	primary := newStubPrimaryStore(0)
	primary.seed(model.URL{
		ShortCode: "valid1",
		LongURL:   "https://example.com/ok",
	})

	router := newTestRouter(primary, rdb, 24*time.Hour)

	// 1. Spamming a non-existent code 5 times should hit Postgres only once.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/url/missing99", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("attempt %d: status = %d, want 404", i+1, rec.Code)
		}
	}

	if got := primary.incrementCalls.Load(); got != 1 {
		t.Fatalf("primary DB was hit %d times for non-existent code, want 1 (negative cached)", got)
	}

	// 2. Hit a valid code so positive cache is also populated.
	reqValid := httptest.NewRequest(http.MethodGet, "/url/valid1", nil)
	recValid := httptest.NewRecorder()
	router.ServeHTTP(recValid, reqValid)
	if recValid.Code != http.StatusFound {
		t.Fatalf("valid GET status = %d, want 302", recValid.Code)
	}

	// 3. Every SET in Redis must have a positive TTL (no immortal keys).
	sets := fakeRedis.SetCalls()
	if len(sets) != 2 {
		t.Fatalf("expected 2 Redis SET calls (1 negative, 1 positive), got %d: %+v", len(sets), sets)
	}
	for _, s := range sets {
		if s.ttl <= 0 {
			t.Fatalf("redis key %q was set without TTL (ttl=%v)", s.key, s.ttl)
		}
	}
	if sets[0].key != "url:missing99" || sets[0].ttl != 5*time.Minute {
		t.Fatalf("unexpected negative cache SET: %+v", sets[0])
	}
	if sets[1].key != "url:valid1" || sets[1].ttl != 24*time.Hour {
		t.Fatalf("unexpected positive cache SET: %+v", sets[1])
	}
}

func TestCachedURLStore_GetByLongURLReverseKey(t *testing.T) {
	fakeRedis := newFakeRedisServer(t)
	rdb := fakeRedis.Client()
	defer rdb.Close()

	primary := newStubPrimaryStore(0)
	cached := store.NewCachedURLStore(primary, rdb, 24*time.Hour)
	ctx := context.Background()

	item := model.URL{ShortCode: "abc1234", LongURL: "https://example.com/landing"}
	if err := cached.Create(ctx, item); err != nil {
		t.Fatalf("Create: %v", err)
	}
	primary.getCalls.Store(0)

	// Reverse key was written by Create, so this must be served from Redis.
	got, ok, err := cached.GetByLongURL(ctx, item.LongURL)
	if err != nil || !ok || got.ShortCode != "abc1234" {
		t.Fatalf("reverse-key hit = (%+v, %v, %v), want short code abc1234", got, ok, err)
	}
	if n := primary.getCalls.Load(); n != 0 {
		t.Fatalf("Postgres GetByLongURL calls = %d on reverse-key hit, want 0", n)
	}

	// Unknown URL: Redis misses, falls back to Postgres, which also misses.
	_, ok, err = cached.GetByLongURL(ctx, "https://example.com/unknown")
	if err != nil || ok {
		t.Fatalf("unknown URL = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
	if n := primary.getCalls.Load(); n != 1 {
		t.Fatalf("Postgres GetByLongURL calls = %d on fallback, want 1", n)
	}
}
