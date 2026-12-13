package hetznercloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
)

func (p *Provider) waitAction(ctx context.Context, client *http.Client, id uint64) (err error) {
	if id == 0 {
		return fmt.Errorf("%w: action id is zero", ddnserrors.ErrReceivedNoResult)
	}

	const sleepDuration = time.Second
	// Poll immediately and allow ten one-second intervals for asynchronous DNS changes.
	const tries = 11
	for attempt := range tries {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleepDuration):
			}
		}
		parsed, err := p.pollAction(ctx, client, id)
		if err != nil {
			return err
		}
		action := parsed.Action
		switch action.Status {
		case "success":
			return nil
		case "running":
			continue
		case "error":
			err = fmt.Errorf("unsuccessful result: action id %d failed", action.ID)
			if action.Error != nil {
				err = fmt.Errorf("%w: %v", err, action.Error)
			}
			return err
		default:
			return fmt.Errorf("server side DNS error: unknown action status %q for action id %d", action.Status, action.ID)
		}
	}
	return fmt.Errorf("unsuccessful result: action id %d did not complete after %d tries", id, tries)
}

func (p *Provider) pollAction(ctx context.Context, client *http.Client, id uint64) (parsed actionResponse, err error) {
	url := fmt.Sprintf("https://api.hetzner.cloud/v1/zones/actions/%d", id)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return parsed, fmt.Errorf("creating http request: %w", err)
	}
	p.setHeaders(request)

	response, err := client.Do(request)
	if err != nil {
		return parsed, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return parsed, handleErrorResponse(response)
	}

	decoder := json.NewDecoder(response.Body)
	err = decoder.Decode(&parsed)
	if err != nil {
		return parsed, fmt.Errorf("json decoding response body: %w", err)
	}

	return parsed, nil
}
