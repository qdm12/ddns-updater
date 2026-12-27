package update

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/qdm12/ddns-updater/internal/constants"
	"github.com/qdm12/ddns-updater/internal/models"
	"github.com/qdm12/ddns-updater/internal/provider"
	providerconstants "github.com/qdm12/ddns-updater/internal/provider/constants"
	"github.com/qdm12/ddns-updater/internal/records"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func Test_Updater_Update(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		providerName models.Provider
		domain       string
		settings     string
		errMessage   string
	}{
		"token_in_url_query": {
			providerName: providerconstants.DuckDNS,
			domain:       "domain.duckdns.org",
			settings:     `{"token":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}`,
			errMessage:   `Get "https://www.duckdns.org/***": connection refused`,
		},
		"token_in_url_path": {
			providerName: providerconstants.FreeDNS,
			domain:       "domain.com",
			settings:     `{"token":"token"}`,
			errMessage:   `doing http request: Get "https://sync.afraid.org/***": connection refused`,
		},
		"username_and_password_in_url": { //nolint:gosec // the credentials are invented
			providerName: providerconstants.INWX,
			domain:       "domain.com",
			settings:     `{"username":"username","password":"password"}`,
			errMessage:   `doing http request: Get "https://username:***@dyndns.inwx.com/***": connection refused`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			recordProvider, err := provider.New(testCase.providerName, json.RawMessage(testCase.settings),
				testCase.domain, "@", ipversion.IP4, netip.Prefix{})
			require.NoError(t, err)

			const id = uint(1)
			now := time.Unix(1, 0)
			record := records.Record{Provider: recordProvider}
			updatingRecord := record
			updatingRecord.Status = constants.UPDATING
			updatingRecord.Time = now
			failedRecord := updatingRecord
			failedRecord.Status = constants.FAIL
			failedRecord.Message = testCase.errMessage
			database := NewMockDatabase(ctrl)
			gomock.InOrder(
				database.EXPECT().Select(id).Return(record, nil),
				database.EXPECT().Update(id, updatingRecord).Return(nil),
				database.EXPECT().Update(id, failedRecord).Return(nil),
			)

			dialContext := func(_ context.Context, _, _ string) (net.Conn, error) {
				return nil, errors.New("connection refused")
			}
			updater := &Updater{
				db:      database,
				client:  &http.Client{Transport: &http.Transport{DialContext: dialContext}},
				timeNow: func() time.Time { return now },
			}

			err = updater.Update(t.Context(), id, netip.AddrFrom4([4]byte{1, 2, 3, 4}))

			assert.EqualError(t, err, testCase.errMessage)
		})
	}
}

func Test_hideURLDetails(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		err        error
		errMessage string
	}{
		"no_url": {
			err:        errors.New("bad authentication"),
			errMessage: "bad authentication",
		},
		"url_with_port": {
			err: &url.Error{
				Op:  "Get",
				URL: "https://domain.com:8443/update?token=token",
				Err: errors.New("connection refused"),
			},
			errMessage: `Get "https://domain.com:8443/***": connection refused`,
		},
		"password_in_url": {
			err: &url.Error{
				Op:  "Get",
				URL: "https://user%40domain.com:password@domain.com/update",
				Err: errors.New("connection refused"),
			},
			errMessage: `Get "https://user%40domain.com:***@domain.com/***": connection refused`,
		},
		"username_without_password": {
			err: &url.Error{
				Op:  "Get",
				URL: "https://token@domain.com/update",
				Err: errors.New("connection refused"),
			},
			errMessage: `Get "https://domain.com/***": connection refused`,
		},
		"malformed_url": {
			err: &url.Error{
				Op:  "Get",
				URL: "https://domain.com:port/update?token=token",
				Err: errors.New("connection refused"),
			},
			errMessage: `Get "": connection refused`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := hideURLDetails(testCase.err)

			assert.EqualError(t, err, testCase.errMessage)
		})
	}
}
