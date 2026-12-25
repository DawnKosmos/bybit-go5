package ws

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/models"
)

// Authentication waits for server acceptance and does not log authentication payloads.
func (s *Stream) Authentication() error {
	s.operations.Lock()
	defer s.operations.Unlock()
	ss, err := s.connectedSession()
	if err != nil {
		return err
	}
	return s.authenticate(ss)
}

func (s *Stream) authenticate(ss *session) error {
	if s.a == nil {
		return errors.New("websocket authentication requires credentials")
	}
	expires := time.Now().UnixMilli() + s.expires
	signature := hmac.New(sha256.New, []byte(s.a.SecretKey))
	signature.Write([]byte(fmt.Sprintf("GET/realtime%d", expires)))
	return s.command(ss, "auth", []any{s.a.PublicKey, expires, hex.EncodeToString(signature.Sum(nil))}, nil)
}

func (s *Stream) Position(fn func(e *models.WsPosition)) error {
	topic := "position"
	return subscribe(s, topic, fn)
}

func (s *Stream) Execution(fn func(e *models.WsExecution)) error {
	topic := "execution"
	return subscribe(s, topic, fn)
}

func (s *Stream) Order(fn func(e *models.WsOrder)) error {
	topic := "order"
	return subscribe(s, topic, fn)
}

func (s *Stream) Wallet(fn func(e *models.WsWallet)) error {
	topic := "wallet"
	return subscribe(s, topic, fn)
}

func (s *Stream) Greek(fn func(e *models.WsGreek)) error {
	topic := "greeks"
	return subscribe(s, topic, fn)
}
