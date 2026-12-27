package shoutrrr

import (
	"fmt"
	"net/url"

	"github.com/containrrr/shoutrrr"
	"github.com/qdm12/gosettings"
)

type Settings struct {
	Addresses    []string
	DefaultTitle string
	Logger       Erroer
}

func (s *Settings) setDefaults() {
	s.Addresses = gosettings.DefaultSlice(s.Addresses, []string{})
	s.DefaultTitle = gosettings.DefaultComparable(s.DefaultTitle, "DDNS Updater")
	s.Logger = gosettings.DefaultComparable[Erroer](s.Logger, &noopLogger{})
}

func (s Settings) validate() (err error) {
	return ValidateAddresses(s.Addresses)
}

// ValidateAddresses validates the addresses without connecting to their services.
func ValidateAddresses(addresses []string) (err error) {
	for _, address := range addresses {
		serviceURL, err := url.Parse(address)
		if err != nil {
			return fmt.Errorf("shoutrrr address: %w", err)
		}

		if serviceURL.Scheme == "matrix" {
			// Creating the sender logs in to the server if there is a username.
			serviceURL.User = nil
		}

		_, err = shoutrrr.CreateSender(serviceURL.String())
		if err != nil {
			return fmt.Errorf("shoutrrr address: %w", err)
		}
	}
	return nil
}

type noopLogger struct{}

func (l noopLogger) Error(_ string) {}
