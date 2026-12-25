package ws

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5"
	"github.com/DawnKosmos/bybit-go5/models"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

type request struct {
	Op   string            `json:"op"`
	ID   string            `json:"req_id"`
	Args []json.RawMessage `json:"args"`
}

func testServer(t *testing.T, fn func(context.Context, *websocket.Conn)) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		fn(ctx, conn)
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}
func config() Config {
	return Config{MaxAttempts: 1, RequestTimeout: 200 * time.Millisecond, ReconnectInterval: 10 * time.Millisecond}
}
func testStream(t *testing.T, cfg Config, url string) *Stream {
	t.Helper()
	s, err := newStream(cfg, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		select {
		case <-s.Done():
		case <-time.After(2 * time.Second):
			t.Error("stream did not stop")
		}
	})
	return s
}
func ack(ctx context.Context, conn *websocket.Conn, r request, success bool) error {
	return wsjson.Write(ctx, conn, map[string]any{"op": r.Op, "req_id": r.ID, "success": success, "ret_msg": "test response"})
}
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
		var zero T
		return zero
	}
}

func TestOrderedCallbacksAndSubscriptions(t *testing.T) {
	url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			if r.Op == "subscribe" {
				// A snapshot can arrive before the subscription acknowledgement.
				for i := 0; i < 20; i++ {
					if wsjson.Write(ctx, c, map[string]any{"topic": "orderbook.1.BTCUSDT", "ts": i, "data": map[string]any{"s": "BTCUSDT"}}) != nil {
						return
					}
				}
			}
			if ack(ctx, c, r, true) != nil {
				return
			}
		}
	})
	s := testStream(t, config(), url)
	events := make(chan int64, 20)
	if err := s.Orderbook("BTCUSDT", 1, func(m *models.WsOrderbook) { events <- m.Ts }); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if got := receive(t, events); got != int64(i) {
			t.Fatalf("out-of-order callback: %d, want %d", got, i)
		}
	}
	if !reflect.DeepEqual(s.GetSubscriptions(), []string{"orderbook.1.BTCUSDT"}) {
		t.Fatal("incorrect subscription state")
	}
	if err := s.Unsubscribe("orderbook.1.BTCUSDT"); err != nil {
		t.Fatal(err)
	}
	if len(s.GetSubscriptions()) != 0 {
		t.Fatal("subscription was not removed")
	}
	if _, ok := s.ReturnSyncMap().Load("orderbook.1.BTCUSDT"); ok {
		t.Fatal("callback was not removed")
	}
	s.Close()
	s.Close()
	receive(t, s.Done())
	if s.IsConnected() || !errors.Is(s.Send(map[string]string{"op": "ping"}), ErrNotConnected) {
		t.Fatal("closed stream still accepts writes")
	}
}

func TestRejectedSubscriptionAndUnsubscribe(t *testing.T) {
	url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			ok := true
			if r.Op == "subscribe" && strings.Contains(string(r.Args[0]), "bad") {
				ok = false
			}
			if r.Op == "unsubscribe" {
				ok = false
			}
			if ack(ctx, c, r, ok) != nil {
				return
			}
		}
	})
	s := testStream(t, config(), url)
	if err := s.PublicTrade("bad", func(*models.WsTrade) {}); err == nil {
		t.Fatal("accepted rejected subscription")
	}
	if len(s.GetSubscriptions()) != 0 {
		t.Fatal("failed subscription persisted")
	}
	if _, ok := s.ReturnSyncMap().Load("publicTrade.bad"); ok {
		t.Fatal("failed callback persisted")
	}
	if err := s.PublicTrade("BTCUSDT", func(*models.WsTrade) {}); err != nil {
		t.Fatal(err)
	}
	if err := s.Unsubscribe("publicTrade.BTCUSDT"); err == nil {
		t.Fatal("accepted rejected unsubscribe")
	}
	if len(s.GetSubscriptions()) != 1 {
		t.Fatal("rejected unsubscribe removed active topic")
	}
	if err := s.PublicTrade("ETHUSDT", nil); err == nil {
		t.Fatal("accepted nil callback")
	}
}

func TestReconnectRestoresTopics(t *testing.T) {
	var connections int32
	restored := make(chan []string, 1)
	url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
		n := atomic.AddInt32(&connections, 1)
		for {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			if r.Op == "subscribe" {
				if ack(ctx, c, r, true) != nil {
					return
				}
				if n == 1 {
					c.Close(websocket.StatusServiceRestart, "test restart")
					return
				}
				var topics []string
				for _, arg := range r.Args {
					var topic string
					json.Unmarshal(arg, &topic)
					topics = append(topics, topic)
				}
				restored <- topics
			} else if ack(ctx, c, r, true) != nil {
				return
			}
		}
	})
	cfg := config()
	cfg.AutoReconnect = true
	s := testStream(t, cfg, url)
	if err := s.PublicTrade("BTCUSDT", func(*models.WsTrade) {}); err != nil {
		t.Fatal(err)
	}
	if topics := receive(t, restored); !reflect.DeepEqual(topics, []string{"publicTrade.BTCUSDT"}) {
		t.Fatalf("incorrect restored topics: %v", topics)
	}
	if !reflect.DeepEqual(s.GetSubscriptions(), []string{"publicTrade.BTCUSDT"}) {
		t.Fatal("reconnect created a synthetic topic")
	}
	// State access is safe while sessions are replaced.
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				s.IsConnected()
				s.GetSubscriptions()
				s.LastError()
			}
		}()
	}
	wg.Wait()
}

func TestPrivateAuthentication(t *testing.T) {
	for _, accepted := range []bool{true, false} {
		t.Run(fmt.Sprint(accepted), func(t *testing.T) {
			checked := make(chan bool, 1)
			url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
				for {
					var r request
					if wsjson.Read(ctx, c, &r) != nil {
						return
					}
					if r.Op == "auth" {
						var key, signature string
						var expires int64
						if len(r.Args) != 3 {
							checked <- false
							return
						}
						json.Unmarshal(r.Args[0], &key)
						json.Unmarshal(r.Args[1], &expires)
						json.Unmarshal(r.Args[2], &signature)
						mac := hmac.New(sha256.New, []byte("secret"))
						mac.Write([]byte(fmt.Sprintf("GET/realtime%d", expires)))
						checked <- key == "key" && expires > time.Now().UnixMilli() && signature == hex.EncodeToString(mac.Sum(nil))
						// Private acknowledgements can omit req_id.
						wsjson.Write(ctx, c, map[string]any{"op": "auth", "success": accepted, "ret_msg": "auth response"})
					} else {
						wsjson.Write(ctx, c, map[string]any{"op": r.Op, "success": true})
					}
				}
			})
			cfg := config()
			cfg.Endpoint = PRIVATE
			cfg.A = &bybit.Account{PublicKey: "key", SecretKey: "secret"}
			cfg.AutoReconnect = true
			s, err := newStream(cfg, url)
			if !receive(t, checked) {
				t.Fatal("invalid auth signature or expiry")
			}
			if !accepted {
				if err == nil || s != nil {
					t.Fatal("constructor accepted failed auth")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Order(func(*models.WsOrder) {}); err != nil {
				t.Fatal(err)
			}
			s.Close()
			receive(t, s.Done())
		})
	}
}

func TestOptionAcknowledgement(t *testing.T) {
	url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			var topic string
			json.Unmarshal(r.Args[0], &topic)
			data := map[string]any{"successTopics": []string{topic}, "failTopics": []string{}}
			if strings.Contains(topic, "bad") {
				data = map[string]any{"successTopics": []string{}, "failTopics": []string{topic}}
			}
			wsjson.Write(ctx, c, map[string]any{"type": "COMMAND_RESP", "data": data})
		}
	})
	cfg := config()
	cfg.Endpoint = OPTION
	s := testStream(t, cfg, url)
	if err := s.PublicTrade("good", func(*models.WsTrade) {}); err != nil {
		t.Fatal(err)
	}
	if err := s.PublicTrade("bad", func(*models.WsTrade) {}); err == nil {
		t.Fatal("failed option topic was accepted")
	}
}

func TestCancellationAndAcknowledgementTimeout(t *testing.T) {
	t.Run("dial backoff", func(t *testing.T) {
		attempts := make(chan struct{}, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case attempts <- struct{}{}:
			default:
			}
			w.WriteHeader(503)
		}))
		defer server.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cfg := config()
		cfg.Ctx = ctx
		cfg.MaxAttempts = 3
		cfg.ReconnectInterval = time.Hour
		result := make(chan error, 1)
		go func() { _, err := newStream(cfg, "ws"+strings.TrimPrefix(server.URL, "http")); result <- err }()
		receive(t, attempts)
		cancel()
		if err := receive(t, result); !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancellation: %v", err)
		}
	})
	t.Run("missing ack", func(t *testing.T) {
		url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
			for {
				var r request
				if wsjson.Read(ctx, c, &r) != nil {
					return
				}
			}
		})
		s := testStream(t, config(), url)
		if err := s.PublicTrade("BTCUSDT", func(*models.WsTrade) {}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected ack deadline: %v", err)
		}
		receive(t, s.Done())
		if s.IsConnected() || len(s.GetSubscriptions()) != 0 {
			t.Fatal("timed-out session remained active")
		}
	})
	t.Run("heartbeat", func(t *testing.T) {
		pings := make(chan struct{}, 1)
		url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
			for {
				var r request
				if wsjson.Read(ctx, c, &r) != nil {
					return
				}
				if r.Op == "ping" {
					pings <- struct{}{}
				}
			}
		})
		cfg := config()
		cfg.PingInterval = 10 * time.Millisecond
		s := testStream(t, cfg, url)
		receive(t, pings)
		receive(t, s.Done())
		if !errors.Is(s.LastError(), context.DeadlineExceeded) {
			t.Fatalf("missing heartbeat timeout: %v", s.LastError())
		}
		if s.IsConnected() {
			t.Fatal("dead connection remained active")
		}
	})
}

func TestStoreFuncRejectsMalformedMessages(t *testing.T) {
	var sm sync.Map
	calls := 0
	StoreFunc(&sm, false, "test", func(v *struct{ Value int }) { calls++ })
	fn, _ := sm.Load("test")
	callback := fn.(func([]byte))
	callback([]byte(`{"Value":"bad"}`))
	callback([]byte(`{`))
	if calls != 0 {
		t.Fatal("callback received invalid JSON")
	}
	callback([]byte(`{"Value":2}`))
	if calls != 1 {
		t.Fatal("valid message was dropped")
	}
}

func TestCallbackPanicAndOverflow(t *testing.T) {
	t.Run("panic", func(t *testing.T) {
		url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			ack(ctx, c, r, true)
			for i := 0; i < 2; i++ {
				wsjson.Write(ctx, c, map[string]any{"topic": "tickers.BTCUSDT", "ts": i})
			}
			var next request
			wsjson.Read(ctx, c, &next)
		})
		s := testStream(t, config(), url)
		seen := make(chan struct{}, 1)
		if err := s.TickerSpot("BTCUSDT", func(v *models.WsTickerSpot) {
			if v.Ts == 0 {
				panic("test panic")
			}
			seen <- struct{}{}
		}); err != nil {
			t.Fatal(err)
		}
		receive(t, seen)
		if s.LastError() == nil || !strings.Contains(s.LastError().Error(), "callback panic") {
			t.Fatal("callback panic was not recorded")
		}
	})
	t.Run("overflow", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		defer close(release)
		url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
			var r request
			if wsjson.Read(ctx, c, &r) != nil {
				return
			}
			ack(ctx, c, r, true)
			wsjson.Write(ctx, c, map[string]any{"topic": "tickers.BTCUSDT", "ts": 0})
			<-started
			for i := 1; i < 5; i++ {
				wsjson.Write(ctx, c, map[string]any{"topic": "tickers.BTCUSDT", "ts": i})
			}
			var next request
			wsjson.Read(ctx, c, &next)
		})
		cfg := config()
		cfg.CallbackBuffer = 1
		s := testStream(t, cfg, url)
		if err := s.TickerSpot("BTCUSDT", func(v *models.WsTickerSpot) {
			if v.Ts == 0 {
				close(started)
				<-release
			}
		}); err != nil {
			t.Fatal(err)
		}
		receive(t, s.Done())
		if s.LastError() == nil || !strings.Contains(s.LastError().Error(), "buffer full") {
			t.Fatalf("overflow was not reported: %v", s.LastError())
		}
	})
}

func TestPingReplies(t *testing.T) {
	for _, op := range []string{"ping", "pong"} {
		t.Run(op, func(t *testing.T) {
			url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
				for {
					var r request
					if wsjson.Read(ctx, c, &r) != nil {
						return
					}
					wsjson.Write(ctx, c, map[string]any{"op": op, "success": op == "ping"})
				}
			})
			s := testStream(t, config(), url)
			if err := s.Ping(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCloseFromCallback(t *testing.T) {
	url := testServer(t, func(ctx context.Context, c *websocket.Conn) {
		var r request
		if wsjson.Read(ctx, c, &r) != nil {
			return
		}
		ack(ctx, c, r, true)
		wsjson.Write(ctx, c, map[string]any{"topic": "publicTrade.BTCUSDT", "data": []any{map[string]any{"s": "BTCUSDT"}}})
		var next request
		wsjson.Read(ctx, c, &next)
	})
	s := testStream(t, config(), url)
	if err := s.PublicTrade("BTCUSDT", func(*models.WsTrade) { s.Close() }); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	receive(t, s.Done())
}
