package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/DawnKosmos/bybit-go5"
	"github.com/tidwall/gjson"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

var ErrNotConnected = errors.New("websocket is not connected")

// Stream owns one endpoint connection. State is protected by mu; one lifecycle
// goroutine replaces sessions, and one dispatcher preserves callback ordering.
type Stream struct {
	ctx           context.Context
	cancel        context.CancelFunc
	Link          string // Treat as read-only after construction.
	autoReconnect bool
	debugMode     bool
	a             *bybit.Account
	expires       int64
	mu            sync.RWMutex
	session       *session
	isConnected   bool
	lastErr       error
	subscriptions map[string]struct{} // Desired, acknowledged topic subscriptions.
	sm            *sync.Map
	operations    sync.Mutex // Serializes subscription changes and restoration.
	commands      sync.Mutex // Some Bybit acknowledgements omit req_id.
	sequence      uint64     // Protected by commands.
	queue         chan message
	done          chan struct{}
	cfg           Config
}

type session struct {
	conn      *websocket.Conn
	ctx       context.Context
	cancel    context.CancelFunc
	readDone  chan struct{}
	readErr   error
	pendingMu sync.Mutex
	pending   *pendingCommand
}
type pendingCommand struct {
	id, op string
	result chan Event
}
type message struct {
	topic string
	data  []byte
}

type Config struct {
	Id                string
	Ctx               context.Context
	Expire            int64 // Authentication validity in seconds; defaults to 10.
	Endpoint          WsLink
	A                 *bybit.Account
	AutoReconnect     bool
	Debug             bool
	TestNet           bool
	DialTimeout       time.Duration // Defaults to 10 seconds.
	RequestTimeout    time.Duration // Writes and command acknowledgements; defaults to 10 seconds.
	ReconnectInterval time.Duration // Initial retry delay; doubles up to 30 seconds.
	PingInterval      time.Duration // Defaults to Bybit's recommended 20 seconds.
	MaxAttempts       int           // Attempts per connection; defaults to MAXTRYTIMES.
	ReadLimit         int64         // Defaults to READLIMIT.
	CallbackBuffer    int           // Defaults to 256 messages. Overflow disconnects rather than dropping deltas silently.
}

// New is the compatibility constructor. Prefer NewStream to receive dial/auth errors.
func New(cfg Config) *Stream {
	s, err := NewStream(cfg)
	if err != nil {
		if cfg.Debug {
			log.Printf("websocket connection failed: %v", err)
		}
		return nil
	}
	return s
}

// NewStream waits for a connection and, for private streams, a successful auth acknowledgement.
func NewStream(cfg Config) (*Stream, error) {
	return newStream(cfg, GetWsLink(cfg.Endpoint, cfg.TestNet))
}

func newStream(cfg Config, link string) (*Stream, error) {
	if link == "" {
		return nil, errors.New("invalid websocket endpoint")
	}
	if cfg.Expire < 0 || cfg.MaxAttempts < 0 || cfg.CallbackBuffer < 0 || cfg.ReadLimit < 0 || cfg.DialTimeout < 0 || cfg.RequestTimeout < 0 || cfg.ReconnectInterval < 0 || cfg.PingInterval < 0 {
		return nil, errors.New("websocket configuration values must not be negative")
	}
	if cfg.Ctx == nil {
		cfg.Ctx = context.Background()
	}
	if cfg.Expire == 0 {
		cfg.Expire = 10
	}
	if cfg.DialTimeout == 0 {
		cfg.DialTimeout = 10 * time.Second
	}
	if cfg.RequestTimeout == 0 {
		cfg.RequestTimeout = 10 * time.Second
	}
	if cfg.ReconnectInterval == 0 {
		cfg.ReconnectInterval = time.Second
	}
	if cfg.PingInterval == 0 {
		cfg.PingInterval = 20 * time.Second
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = MAXTRYTIMES
	}
	if cfg.MaxAttempts < 1 {
		return nil, errors.New("MaxAttempts must be at least one")
	}
	if cfg.ReadLimit == 0 {
		cfg.ReadLimit = READLIMIT
	}
	if cfg.CallbackBuffer == 0 {
		cfg.CallbackBuffer = 256
	}
	if cfg.Endpoint == PRIVATE && (cfg.A == nil || cfg.A.PublicKey == "" || cfg.A.SecretKey == "") {
		return nil, errors.New("private websocket requires API credentials")
	}
	ctx, cancel := context.WithCancel(cfg.Ctx)
	s := &Stream{ctx: ctx, cancel: cancel, Link: link, autoReconnect: cfg.AutoReconnect, debugMode: cfg.Debug, expires: cfg.Expire * 1000, subscriptions: map[string]struct{}{}, sm: &sync.Map{}, queue: make(chan message, cfg.CallbackBuffer), done: make(chan struct{}), cfg: cfg}
	if cfg.Endpoint == PRIVATE && cfg.A != nil {
		account := *cfg.A
		s.a = &account
	}
	ready := make(chan error, 1)
	go s.dispatch()
	go s.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Stream) run(ready chan<- error) {
	defer close(s.done)
	defer s.cancel()
	initial := true
	for {
		ss, err := s.dial()
		if err != nil {
			s.recordError(err)
			if initial {
				ready <- err
			}
			return
		}
		s.mu.Lock()
		s.session = ss
		s.mu.Unlock()
		go func() { ss.readErr = s.readSession(ss); close(ss.readDone); ss.cancel() }()
		s.operations.Lock()
		if s.a != nil {
			err = s.authenticate(ss)
		}
		if err == nil {
			err = s.restore(ss)
		}
		if err == nil {
			err = ss.ctx.Err()
		}
		if err == nil {
			s.mu.Lock()
			s.isConnected = true
			s.mu.Unlock()
		}
		s.operations.Unlock()
		failedStartup := initial && err != nil
		if initial {
			ready <- err
			initial = false
		}
		if err == nil {
			err = s.monitor(ss)
		}
		s.mu.Lock()
		s.isConnected = false
		s.session = nil
		s.mu.Unlock()
		ss.cancel()
		ss.conn.Close(websocket.StatusGoingAway, "")
		// The session reader must finish before another connection can be installed.
		// Cancellation unblocks reads before this join.
		s.joinReader(ss)
		if failedStartup || s.ctx.Err() != nil {
			return
		}
		s.recordError(err)
		if !s.autoReconnect {
			return
		}
		if !pause(s.ctx, s.cfg.ReconnectInterval) {
			return
		}
	}
}

func (s *Stream) dial() (*session, error) {
	delay := s.cfg.ReconnectInterval
	var last error
	for attempt := 0; attempt < s.cfg.MaxAttempts; attempt++ {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(s.ctx, s.cfg.DialTimeout)
		conn, _, err := websocket.Dial(ctx, s.Link, nil)
		cancel()
		if err == nil {
			conn.SetReadLimit(s.cfg.ReadLimit)
			ctx, cancel := context.WithCancel(s.ctx)
			return &session{conn: conn, ctx: ctx, cancel: cancel, readDone: make(chan struct{})}, nil
		}
		last = err
		if attempt+1 < s.cfg.MaxAttempts {
			if !pause(s.ctx, delay) {
				return nil, s.ctx.Err()
			}
			if delay < 15*time.Second {
				delay *= 2
			} else {
				delay = 30 * time.Second
			}
		}
	}
	return nil, fmt.Errorf("websocket dial failed after %d attempts: %w", s.cfg.MaxAttempts, last)
}

func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Stream) monitor(ss *session) error {
	ticker := time.NewTicker(s.cfg.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ss.readDone:
			return ss.readErr
		case <-ss.ctx.Done():
			<-ss.readDone
			return ss.readErr
		case <-ticker.C:
			if err := s.command(ss, "ping", nil, nil); err != nil {
				return err
			}
		}
	}
}

func (s *Stream) joinReader(ss *session) { <-ss.readDone }

func (s *Stream) write(ss *session, request any) error {
	ctx, cancel := context.WithTimeout(ss.ctx, s.cfg.RequestTimeout)
	defer cancel()
	return wsjson.Write(ctx, ss.conn, request)
}

func (s *Stream) connectedSession() (*session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.isConnected || s.session == nil || s.ctx.Err() != nil || s.session.ctx.Err() != nil {
		return nil, ErrNotConnected
	}
	return s.session, nil
}

func (s *Stream) Send(request any) error {
	ss, err := s.connectedSession()
	if err != nil {
		return err
	}
	return s.write(ss, request)
}

// Close is idempotent and cancels reads, writes, retry waits and heartbeats.
// It does not wait for callbacks; it is safe to call from a callback.
func (s *Stream) Close() error {
	s.cancel()
	s.mu.Lock()
	s.isConnected = false
	s.mu.Unlock()
	return nil
}

// Done closes after the connection lifecycle has stopped. Callbacks must return
// on their own; an application callback cannot be forcibly interrupted.
func (s *Stream) Done() <-chan struct{} { return s.done }
func (s *Stream) IsConnected() bool {
	_, err := s.connectedSession()
	return err == nil
}
func (s *Stream) LastError() error { s.mu.RLock(); defer s.mu.RUnlock(); return s.lastErr }
func (s *Stream) recordError(err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
	if s.debugMode {
		log.Printf("websocket: %v", err)
	}
}

// Event includes both standard acknowledgements and option COMMAND_RESP messages.
type Event struct {
	Op      string `json:"op,omitempty"`
	Success bool   `json:"success,omitempty"`
	ReqId   string `json:"req_id,omitempty"`
	Topic   string `json:"topic,omitempty"`
	RetMsg  string `json:"ret_msg,omitempty"`
	Type    string `json:"type,omitempty"`
	Data    struct {
		SuccessTopics []string `json:"successTopics"`
		FailTopics    []string `json:"failTopics"`
	} `json:"data,omitempty"`
}

func (s *Stream) readSession(ss *session) error {
	for {
		_, data, err := ss.conn.Read(ss.ctx)
		if err != nil {
			return err
		}
		// Inspect only the routing key. Registered messages are fully validated
		// once by their typed handler; control messages are decoded below.
		topic := messageTopic(data)
		if topic != "" {
			if _, ok := s.sm.Load(topic); !ok {
				continue
			}
			select {
			case s.queue <- message{topic: topic, data: data}:
			case <-ss.ctx.Done():
				return ss.ctx.Err()
			default:
				return errors.New("websocket callback buffer full; connection closed to avoid losing message order")
			}
			continue
		}
		var e Event
		if err := json.Unmarshal(data, &e); err != nil {
			s.recordError(fmt.Errorf("decode websocket event: %w", err))
			continue
		}
		ss.pendingMu.Lock()
		pending := ss.pending
		if pending != nil && (e.ReqId == pending.id || (e.ReqId == "" && (e.Op == pending.op || (pending.op == "ping" && e.Op == "pong") || (e.Type == "COMMAND_RESP" && (pending.op == "subscribe" || pending.op == "unsubscribe"))))) {
			select {
			case pending.result <- e:
			default:
			}
		}
		ss.pendingMu.Unlock()
	}
}

// messageTopic does not validate the complete document. StoreFunc validates
// topic payloads with json.Unmarshal before invoking application callbacks.
func messageTopic(data []byte) string {
	topic := gjson.GetBytes(data, "topic")
	if topic.Type != gjson.String {
		return ""
	}
	return topic.Str
}

// Read is retained for compatibility. Reading is started by the constructor;
// calling Read only waits for shutdown and never creates a competing reader.
func (s *Stream) Read() { <-s.done }

func (s *Stream) dispatch() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case msg := <-s.queue:
			if s.ctx.Err() != nil {
				return
			}
			if handler, ok := s.sm.Load(msg.topic); ok {
				if fn, ok := handler.(func([]byte)); ok {
					s.call(fn, msg.data)
				}
			}
		}
	}
}
func (s *Stream) call(fn func([]byte), data []byte) {
	defer func() {
		if value := recover(); value != nil {
			s.recordError(fmt.Errorf("websocket callback panic: %v", value))
		}
	}()
	fn(data)
}

func StoreFunc[T any](sm *sync.Map, debug bool, key string, fn func(*T)) {
	if fn == nil {
		sm.Delete(key)
		return
	}
	sm.Store(key, func(data []byte) {
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			if debug {
				log.Printf("decode websocket topic %s: %v", key, err)
			}
			return
		}
		fn(&value)
	})
}

func (s *Stream) GetSubscriptions() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.subscriptions))
	for topic := range s.subscriptions {
		out = append(out, topic)
	}
	sort.Strings(out)
	return out
}
func (s *Stream) ReturnSyncMap() *sync.Map { return s.sm }
