package hetznercloud

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rewriteTransport redirects all requests (to api.hetzner.cloud) to the
// test server, without having to make the provider code test-aware.
type rewriteTransport struct {
	host string
	base http.RoundTripper
}

func (t rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request.URL.Scheme = "http"
	request.URL.Host = t.host
	return t.base.RoundTrip(request)
}

type actionTransport func(*http.Request) (*http.Response, error)

func (transport actionTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func Test_waitAction(t *testing.T) {
	t.Parallel()

	pollCases := map[string]struct {
		running   int
		wantPolls int
		wantErr   string
		cancel    bool
	}{
		"success_after_four_seconds": {running: 4, wantPolls: 5},
		"still_running_at_limit":     {running: 11, wantPolls: 11, wantErr: "did not complete"},
		"cancel_while_running":       {running: 1, wantPolls: 1, cancel: true, wantErr: context.Canceled.Error()},
	}
	for name, testCase := range pollCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				polls := 0
				client := &http.Client{Transport: actionTransport(func(request *http.Request) (*http.Response, error) {
					assert.Equal(t, http.MethodGet, request.Method)
					polls++
					status := "running"
					if polls > testCase.running {
						status = "success"
					}
					if testCase.cancel {
						cancel()
					}
					body := strings.NewReader(`{"action":{"id":42,"status":"` + status + `"}}`)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
				})}
				start := time.Now()
				provider := &Provider{token: "token"}
				err := provider.waitAction(ctx, client, 42)
				if testCase.wantErr != "" {
					require.ErrorContains(t, err, testCase.wantErr)
				} else {
					require.NoError(t, err)
				}
				assert.Equal(t, testCase.wantPolls, polls)
				assert.Equal(t, time.Duration(testCase.wantPolls-1)*time.Second, time.Since(start))
			})
		})
	}

	testCases := map[string]struct {
		actionID   uint64
		statusCode int
		body       string
		wantPath   string
		wantErr    string
	}{
		// Regression: the action of a set_records/create operation belongs to a
		// zone, so it must be polled at /v1/zones/actions/{id}.
		// Previously /v1/servers/actions/{id} was used by mistake, which 404s.
		"success_polls_zone_action_endpoint": {
			actionID:   42,
			statusCode: http.StatusOK,
			body:       `{"action":{"id":42,"status":"success"}}`,
			wantPath:   "/v1/zones/actions/42",
		},
		"error_status_is_reported": {
			actionID:   43,
			statusCode: http.StatusOK,
			body:       `{"action":{"id":43,"status":"error","error":{"code":"failed","message":"boom"}}}`,
			wantPath:   "/v1/zones/actions/43",
			wantErr:    "unsuccessful result",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var gotPath string
			handler := func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.WriteHeader(testCase.statusCode)
				_, _ = io.WriteString(w, testCase.body)
			}
			server := httptest.NewServer(http.HandlerFunc(handler))
			defer server.Close()

			client := &http.Client{Transport: rewriteTransport{
				host: strings.TrimPrefix(server.URL, "http://"),
				base: http.DefaultTransport,
			}}

			provider := &Provider{token: "token"}

			err := provider.waitAction(context.Background(), client, testCase.actionID)

			assert.Equal(t, testCase.wantPath, gotPath)
			if testCase.wantErr != "" {
				require.ErrorContains(t, err, testCase.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
