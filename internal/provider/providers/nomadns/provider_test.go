package nomadns

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(request *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func Test_New(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		domain     string
		owner      string
		data       string
		errMessage string
	}{
		"subdomain":          {domain: "nomadns.net", owner: "home", data: `{"username":"u","password":"p"}`},
		"device":             {domain: "nomadns.net", owner: "nas.home", data: `{"username":"u","password":"p"}`},
		"registered_subzone": {domain: "home.nomadns.net", owner: "@", data: `{"username":"u","password":"p"}`},
		"root":               {domain: "nomadns.net", owner: "@", errMessage: "must be a subdomain"},
		"other_domain":       {domain: "example.com", owner: "home", errMessage: "must be within"},
		"lookalike_domain":   {domain: "notnomadns.net", owner: "home", errMessage: "must be within"},
		"wildcard":           {domain: "nomadns.net", owner: "*.home", errMessage: "owner cannot contain"},
		"no_username":        {domain: "nomadns.net", owner: "home", errMessage: "username is not set"},
		"no_password": {
			domain: "nomadns.net", owner: "home", data: `{"username":"u"}`,
			errMessage: "password is not set",
		},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := testCase.data
			if data == "" {
				data = "{}"
			}
			_, err := New([]byte(data), testCase.domain, testCase.owner, ipversion.IP4or6, netip.Prefix{})
			if testCase.errMessage != "" {
				require.ErrorContains(t, err, testCase.errMessage)
				return
			}
			require.NoError(t, err)
		})
	}
}

func Test_Provider_Update(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		ip         string
		status     int
		body       string
		errMessage string
	}{
		"good_ipv4": {ip: "203.218.80.114", status: 200, body: "good 203.218.80.114\n"},
		"good_ipv6": {ip: "2a01:e0a::7", status: 200, body: "good 2a01:e0a::7\n"},
		"nochg":     {ip: "203.218.80.114", status: 200, body: "nochg 203.218.80.114\n"},
		"ignored_address": {
			ip: "10.0.0.1", status: 200, body: "nochg 203.218.80.114,2a01:e0a::7\n",
			errMessage: "not published",
		},
		"badauth":    {ip: "203.218.80.114", status: 401, body: "badauth\n", errMessage: "bad authentication"},
		"nohost":     {ip: "203.218.80.114", status: 200, body: "nohost\n", errMessage: "hostname does not exist"},
		"notfqdn":    {ip: "203.218.80.114", status: 200, body: "notfqdn\n", errMessage: "hostname does not exist"},
		"abuse":      {ip: "203.218.80.114", status: 200, body: "abuse\n", errMessage: "banned due to abuse"},
		"badagent":   {ip: "2a01:e0a::7", status: 400, body: "badagent\n", errMessage: "bad request sent"},
		"911":        {ip: "203.218.80.114", status: 503, body: "911\n", errMessage: "server side error"},
		"bad_status": {ip: "203.218.80.114", status: 502, body: "x", errMessage: "HTTP status is not valid: 502: x"},
		"unknown":    {ip: "203.218.80.114", status: 200, body: "x", errMessage: "unknown response received: x"},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			provider, err := New([]byte(`{"username":"u","password":"p"}`),
				"nomadns.net", "home", ipversion.IP4or6, netip.Prefix{})
			require.NoError(t, err)

			client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				username, password, _ := request.BasicAuth()
				assert.Equal(t, "u", username)
				assert.Equal(t, "p", password)
				assert.Equal(t, "api.nomadns.net", request.URL.Host)
				assert.Equal(t, "home.nomadns.net", request.URL.Query().Get("hostname"))
				assert.Equal(t, testCase.ip, request.URL.Query().Get("myip"))
				return &http.Response{
					StatusCode: testCase.status,
					Body:       io.NopCloser(strings.NewReader(testCase.body)),
				}, nil
			})}

			ip := netip.MustParseAddr(testCase.ip)
			newIP, err := provider.Update(context.Background(), client, ip)
			if testCase.errMessage != "" {
				require.ErrorContains(t, err, testCase.errMessage)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, ip, newIP)
		})
	}
}
