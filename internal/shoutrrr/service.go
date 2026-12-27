package shoutrrr

import (
	"errors"
	"fmt"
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
	err = s.setup()
	if err != nil {
		return fmt.Errorf("setting up service: %w", err)
	}
	return errors.Join(s.sender.Send(message, nil)...)
}

// setup sets up the service if this did not succeed before. This is not done
// when the program starts since it may connect to the service, which can be unreachable.
func (s *service) setup() (err error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.sender != nil {
		return nil
	}
	s.sender, err = shoutrrr.CreateSender(s.address)
	return err
}
