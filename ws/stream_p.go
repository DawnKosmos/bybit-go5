package ws

import (
	"context"
	"errors"
	"fmt"
)

func (s *Stream) Ping() error {
	ss, err := s.connectedSession()
	if err != nil {
		return err
	}
	return s.command(ss, "ping", nil, nil)
}

// command serializes acknowledged commands because some Bybit responses omit
// req_id. Timing out invalidates the session so a late reply cannot acknowledge
// a later request of the same kind.
func (s *Stream) command(ss *session, op string, args any, topics []string) error {
	s.commands.Lock()
	defer s.commands.Unlock()
	if err := ss.ctx.Err(); err != nil {
		return err
	}
	s.sequence++
	pending := &pendingCommand{id: fmt.Sprintf("req-%d", s.sequence), op: op, result: make(chan Event, 1)}
	ss.pendingMu.Lock()
	ss.pending = pending
	ss.pendingMu.Unlock()
	defer func() { ss.pendingMu.Lock(); ss.pending = nil; ss.pendingMu.Unlock() }()
	ctx, cancel := context.WithTimeout(ss.ctx, s.cfg.RequestTimeout)
	defer cancel()
	request := map[string]any{"req_id": pending.id, "op": op}
	if args != nil {
		request["args"] = args
	}
	if err := s.write(ss, request); err != nil {
		ss.cancel()
		return err
	}
	select {
	case <-ctx.Done():
		ss.cancel()
		return fmt.Errorf("websocket %s acknowledgement: %w", op, ctx.Err())
	case response := <-pending.result:
		if response.Type == "COMMAND_RESP" {
			if len(response.Data.FailTopics) > 0 {
				return fmt.Errorf("websocket %s rejected topics: %v", op, response.Data.FailTopics)
			}
			succeeded := map[string]bool{}
			for _, topic := range response.Data.SuccessTopics {
				succeeded[topic] = true
			}
			for _, topic := range topics {
				if !succeeded[topic] {
					return fmt.Errorf("websocket %s did not acknowledge topic %s", op, topic)
				}
			}
			return nil
		}
		if op == "ping" && response.Op == "pong" {
			return nil
		}
		if !response.Success {
			return fmt.Errorf("websocket %s rejected: %s", op, response.RetMsg)
		}
		return nil
	}
}

func subscribe[T any](s *Stream, topic string, fn func(*T)) error {
	if fn == nil {
		return errors.New("websocket callback must not be nil")
	}
	s.operations.Lock()
	defer s.operations.Unlock()
	ss, err := s.connectedSession()
	if err != nil {
		return err
	}
	old, exists := s.sm.Load(topic)
	// Register before sending: the server can send a snapshot immediately.
	StoreFunc(s.sm, s.debugMode, topic, fn)
	s.mu.RLock()
	_, already := s.subscriptions[topic]
	s.mu.RUnlock()
	if already {
		return nil
	} // Replace a callback without subscribing twice.
	if err := s.command(ss, "subscribe", []string{topic}, []string{topic}); err != nil {
		if exists {
			s.sm.Store(topic, old)
		} else {
			s.sm.Delete(topic)
		}
		return err
	}
	s.mu.Lock()
	s.subscriptions[topic] = struct{}{}
	s.mu.Unlock()
	return nil
}

func (s *Stream) restore(ss *session) error {
	// Send topics separately to preserve server limits and topic acknowledgements.
	for _, topic := range s.GetSubscriptions() {
		if err := s.command(ss, "subscribe", []string{topic}, []string{topic}); err != nil {
			return err
		}
	}
	return nil
}
