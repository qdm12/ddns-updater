package dogado

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	ddnserrors "github.com/qdm12/ddns-updater/internal/provider/errors"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rewriteTransport redirects all requests (to onehome.dogado.de) to the test
// server, without making the provider code test-aware.
type rewriteTransport struct {
	host string
	base http.RoundTripper
}

func (t rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request.URL.Scheme = "http"
	request.URL.Host = t.host
	return t.base.RoundTrip(request)
}

type errorTransport struct {
	err error
}

func (t errorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, t.err
}

func Test_New(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		data       string
		domain     string
		errMessage string
	}{
		"valid": {
			data:   `{"password":"password"}`,
			domain: "example.com",
		},
		"malformed_json": {
			data:       `{`,
			domain:     "example.com",
			errMessage: "json decoding provider specific settings",
		},
		"invalid_domain": {
			data:       `{"password":"password"}`,
			errMessage: "domain is not valid",
		},
		"password_not_set": {
			data:       `{}`,
			domain:     "example.com",
			errMessage: "password is not set",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ipv6Suffix := netip.MustParsePrefix("::1/64")
			provider, err := New([]byte(testCase.data), testCase.domain, "sub", ipversion.IP6, ipv6Suffix)

			if testCase.errMessage != "" {
				require.ErrorContains(t, err, testCase.errMessage)
				assert.Nil(t, provider)
				return
			}
			require.NoError(t, err)
			expectedProvider := &Provider{
				domain:     testCase.domain,
				owner:      "sub",
				ipVersion:  ipversion.IP6,
				ipv6Suffix: ipv6Suffix,
				password:   "password",
			}
			assert.Equal(t, expectedProvider, provider)
		})
	}
}

func Test_Provider_Update(t *testing.T) {
	t.Parallel()

	errTransport := errors.New("test transport error")

	testCases := map[string]struct {
		owner         string
		ipv6          bool
		expectedLogin string
		transportErr  error
		statusCode    int
		body          string
		errMessage    string
		errIs         error
	}{
		"success_subdomain": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusOK,
			body:          "IP updated for sub.example.com",
		},
		"success_ipv6": {
			owner:         "sub",
			ipv6:          true,
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusOK,
			body:          "IP updated for sub.example.com",
		},
		"success_root_domain": {
			owner:         "@",
			expectedLogin: "example.com",
			statusCode:    http.StatusOK,
			body:          "IP updated for example.com",
		},
		"record_not_found": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusNotFound,
			body:          "DynDNS record not found",
			errIs:         ddnserrors.ErrRecordNotFound,
		},
		"endpoint_not_found": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusNotFound,
			body:          "page missing",
			errMessage:    "HTTP status is not valid: 404: page missing",
		},
		"wrong_password": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusUnauthorized,
			body:          "Invalid credentials",
			errMessage:    "bad authentication: invalid credentials",
		},
		"unexpected_body": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusOK,
			body:          "something else",
			errMessage:    "unknown response received: something else",
		},
		"internal_server_error": {
			owner:         "sub",
			expectedLogin: "sub.example.com",
			statusCode:    http.StatusInternalServerError,
			body:          "IP updated for sub.example.com",
			errMessage:    "HTTP status is not valid: 500",
		},
		"transport_error": {
			owner:        "sub",
			transportErr: errTransport,
			errIs:        errTransport,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ip := netip.MustParseAddr("203.0.113.45")
			if testCase.ipv6 {
				ip = netip.MustParseAddr("2001:db8::45")
			}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/dynDns/update", r.URL.Path)
				query := r.URL.Query()
				assert.Equal(t, testCase.expectedLogin, query.Get("login"))
				assert.Equal(t, "p&ss word", query.Get("password"))
				assert.Equal(t, ip.String(), query.Get("ip"))
				w.WriteHeader(testCase.statusCode)
				_, _ = io.WriteString(w, testCase.body)
			}))
			defer server.Close()

			var transport http.RoundTripper = rewriteTransport{
				host: strings.TrimPrefix(server.URL, "http://"),
				base: http.DefaultTransport,
			}
			if testCase.transportErr != nil {
				transport = errorTransport{err: testCase.transportErr}
			}
			client := &http.Client{Transport: transport}

			provider := &Provider{
				domain:   "example.com",
				owner:    testCase.owner,
				password: "p&ss word",
			}

			newIP, err := provider.Update(t.Context(), client, ip)

			if testCase.errIs == nil && testCase.errMessage == "" {
				require.NoError(t, err)
				assert.Equal(t, ip, newIP)
				return
			}

			require.Error(t, err)
			if testCase.errIs != nil {
				require.ErrorIs(t, err, testCase.errIs)
			}
			assert.ErrorContains(t, err, testCase.errMessage)
			// The request URL contains the password.
			assert.NotContains(t, err.Error(), "password=")
			assert.Equal(t, netip.Addr{}, newIP)
		})
	}
}
