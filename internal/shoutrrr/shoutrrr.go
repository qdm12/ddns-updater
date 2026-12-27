package shoutrrr

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Client struct {
	services []*service
	logger   Erroer
	timeout  time.Duration
}

func New(settings Settings) (client *Client, err error) {
	settings.setDefaults()
	err = settings.validate()
	if err != nil {
		return nil, fmt.Errorf("validating settings: %w", err)
	}

	services := make([]*service, len(settings.Addresses))
	for i, address := range settings.Addresses {
		services[i] = &service{
			name:    strings.Split(address, ":")[0],
			address: addDefaultTitle(address, settings.DefaultTitle),
		}
	}

	// The sender times out by itself after 10 seconds, the rest is to set up the service.
	const timeout = 20 * time.Second
	return &Client{
		services: services,
		logger:   settings.Logger,
		timeout:  timeout,
	}, nil
}

// Notify sends the message to all the services, and logs an error for
// each service which fails or does not finish before the timeout.
func (c *Client) Notify(message string) {
	var wg sync.WaitGroup
	for _, service := range c.services {
		wg.Go(func() {
			// Buffered so the goroutine can finish after the timeout.
			result := make(chan error, 1)
			go func() {
				result <- service.send(message)
			}()

			timer := time.NewTimer(c.timeout)
			defer timer.Stop()
			var err error
			select {
			case err = <-result:
			case <-timer.C:
				err = errors.New("timed out")
			}
			if err != nil {
				c.logger.Error(service.name + ": " + err.Error())
			}
		})
	}
	wg.Wait()
}

func addDefaultTitle(address, defaultTitle string) (updatedAddress string) {
	u, err := url.Parse(address)
	if err != nil {
		// address should already be validated
		panic(fmt.Sprintf("parsing address as url: %s", err))
	}

	urlValues := u.Query()
	if urlValues.Has("title") {
		return address
	}

	urlValues.Set("title", defaultTitle)
	u.RawQuery = urlValues.Encode()
	return u.String()
}
