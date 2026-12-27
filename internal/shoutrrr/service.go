package shoutrrr

import (
	"errors"
	"sync"

	"github.com/containrrr/shoutrrr"
	"github.com/containrrr/shoutrrr/pkg/router"
)

type service struct {
	name    string
	address string

	sender *router.ServiceRouter // nil until the service is set up
	mutex  sync.Mutex
}

func (s *service) send(message string) (err error) {
	sender, err := s.getSender()
	if err != nil {
		return err
	}
	return errors.Join(sender.Send(message, nil)...)
}

// getSender sets up the service if this did not succeed before. This is not done
// when the program starts since it may connect to the service, which can be unreachable.
func (s *service) getSender() (sender *router.ServiceRouter, err error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.sender == nil {
		sender, err = shoutrrr.CreateSender(s.address)
		if err != nil {
			return nil, err
		}
		s.sender = sender
	}
	return s.sender, nil
}
