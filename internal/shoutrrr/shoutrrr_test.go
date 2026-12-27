package shoutrrr

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func Test_Client_Notify(t *testing.T) {
	t.Parallel()

	const loginFlowsRequest = "GET /_matrix/client/r0/login"
	const loginRequest = "POST /_matrix/client/r0/login"
	const joinedRoomsRequest = "GET /_matrix/client/r0/joined_rooms"
	const sendRequest = "POST /_matrix/client/r0/rooms/!room:server/send/m.room.message"

	testCases := map[string]struct {
		notResponding     bool
		firstRequestFails bool
		timeout           time.Duration
		loggedErrors      []string
		requests          []string
	}{
		"single_login_for_all_messages": {
			timeout: time.Hour,
			requests: []string{
				loginFlowsRequest, loginRequest,
				joinedRoomsRequest, sendRequest,
				joinedRoomsRequest, sendRequest,
			},
		},
		"server_available_for_the_second_message": {
			firstRequestFails: true,
			timeout:           time.Hour,
			loggedErrors: []string{
				"matrix: setting up service: error initializing router services: " +
					"failed to get login flows: got HTTP 502 Bad Gateway",
			},
			requests: []string{
				loginFlowsRequest,
				loginFlowsRequest, loginRequest,
				joinedRoomsRequest, sendRequest,
			},
		},
		"server_not_responding": {
			notResponding: true,
			timeout:       time.Nanosecond,
			loggedErrors:  []string{"matrix: timed out", "matrix: timed out"},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			responses := map[string]string{
				loginFlowsRequest:  `{"flows":[{"type":"m.login.password"}]}`,
				loginRequest:       `{"access_token":"token"}`,
				joinedRoomsRequest: `{"joined_rooms":["!room:server"]}`,
				sendRequest:        `{"event_id":"id"}`,
			}
			var requests []string
			var requestsMutex sync.Mutex
			testDone := make(chan struct{})
			handler := func(responseWriter http.ResponseWriter, request *http.Request) {
				if testCase.notResponding {
					<-testDone
					return
				}
				requestsMutex.Lock()
				defer requestsMutex.Unlock()
				methodAndPath := request.Method + " " + request.URL.Path
				requests = append(requests, methodAndPath)
				if testCase.firstRequestFails && len(requests) == 1 {
					responseWriter.WriteHeader(http.StatusBadGateway)
					return
				}
				_, err := responseWriter.Write([]byte(responses[methodAndPath]))
				assert.NoError(t, err)
			}
			server := httptest.NewServer(http.HandlerFunc(handler))
			t.Cleanup(server.Close)
			t.Cleanup(func() { close(testDone) })

			logger := NewMockErroer(ctrl)
			calls := make([]any, len(testCase.loggedErrors))
			for i, loggedError := range testCase.loggedErrors {
				calls[i] = logger.EXPECT().Error(loggedError)
			}
			gomock.InOrder(calls...)

			client, err := New(Settings{
				Addresses: []string{
					"matrix://user:password@" + strings.TrimPrefix(server.URL, "http://") + "?disableTLS=yes",
				},
				Logger: logger,
			})
			require.NoError(t, err)
			client.timeout = testCase.timeout

			client.Notify("first message")
			client.Notify("second message")

			requestsMutex.Lock()
			defer requestsMutex.Unlock()
			assert.Equal(t, testCase.requests, requests)
		})
	}
}

func Test_addDefaultTitle(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		address        string
		defaultTitle   string
		updatedAddress string
	}{
		"generic_with_empty_title": {
			address:        "generic://example.com?title=",
			defaultTitle:   "DDNS Updater",
			updatedAddress: "generic://example.com?title=",
		},
		"generic_with_title": {
			address:        "generic://example.com?title=MyTitle",
			defaultTitle:   "DDNS Updater",
			updatedAddress: "generic://example.com?title=MyTitle",
		},
		"generic_without_title": {
			address:        "generic://example.com",
			defaultTitle:   "DDNS Updater",
			updatedAddress: "generic://example.com?title=DDNS+Updater",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			updatedAddress := addDefaultTitle(testCase.address, testCase.defaultTitle)

			assert.Equal(t, testCase.updatedAddress, updatedAddress)
		})
	}
}
