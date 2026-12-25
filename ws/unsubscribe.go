package ws

// Unsubscribe removes a topic only after the server confirms cancellation.
func (s *Stream) Unsubscribe(topic string) error {
	s.operations.Lock()
	defer s.operations.Unlock()
	ss, err := s.connectedSession()
	if err != nil {
		return err
	}
	if err := s.command(ss, "unsubscribe", []string{topic}, []string{topic}); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.subscriptions, topic)
	s.mu.Unlock()
	s.sm.Delete(topic)
	return nil
}
