package ws

import (
	"fmt"
	"github.com/DawnKosmos/bybit-go5/models"
	"log"
	"sync"
	"time"
)

//Help functions

// heartBeat pings the WSS Endpoint every 20 secs, to keep the Connection Alive
func (s *Stream) heartBeat() {
	// WHY snapshot: start() replaces heartCancel on reconnect; reading
	// the field unsynchronized races that assignment.
	s.mu.RLock()
	cancel := s.heartCancel
	s.mu.RUnlock()
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			err := s.Ping()
			if err != nil {
				fmt.Println(err)
			}
		case <-cancel:
			return
		}
	}

}

func (s *Stream) Ping() error {
	err := s.Send(models.WsPing{
		Op: "ping",
	})
	return err
}

func (s *Stream) setIsConnected(state bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isConnected = state
}

func (s *Stream) IsConnected() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isConnected
}

func (s *Stream) reconnect() {
	s.mu.RLock()
	notify := s.disconnect
	heartCancel := s.heartCancel
	s.mu.RUnlock()
	<-notify
	s.setIsConnected(false)
	log.Println("disconnect, reconnect...")
	if heartCancel != nil {
		close(heartCancel)
	}
	time.Sleep(1 * time.Second)
	if err := s.start(); s.debugMode && err != nil {
		log.Println(err)
	}

	if err := s.resubscribe(); s.debugMode && err != nil {
		log.Println(err)
	}
}

func (s *Stream) ReturnSyncMap() *sync.Map {
	return s.sm
}

func (s *Stream) manageSubscription(op string, reqId string) {
	if s.debugMode {
		log.Println(op, reqId)
	}

	// WHY mu: Read calls this while GetSubscriptions/resubscribe read
	// the same map from other goroutines (concurrent map writes crash).
	s.mu.Lock()
	defer s.mu.Unlock()
	switch op {
	case "subscribe":
		s.subscriptions[reqId] = void
	case "unsubscribe":
		delete(s.subscriptions, reqId)
	default:
		log.Println(op, reqId)
	}
}
