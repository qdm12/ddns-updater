package dnsimple

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// exchange is one request that the test expects, with the response to it.
type exchange struct {
	method       string
	url          string
	requestBody  string // empty means that the request has no body
	statusCode   int
	responseBody string
}

// fakeTransport examines each request against the next expected exchange.
type fakeTransport struct {
	t         *testing.T
	exchanges []exchange
	count     int
}

func (f *fakeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if f.count == len(f.exchanges) {
		f.t.Errorf("unexpected request: %s %s", request.Method, request.URL)
		return nil, errors.New("unexpected request")
	}
	expected := f.exchanges[f.count]
	f.count++

	assert.Equal(f.t, expected.method, request.Method)
	assert.Equal(f.t, expected.url, request.URL.String())
	assert.Equal(f.t, "Bearer token", request.Header.Get("Authorization"))
	assert.Equal(f.t, "application/json", request.Header.Get("Accept"))

	var requestBody []byte
	if request.Body != nil {
		var err error
		requestBody, err = io.ReadAll(request.Body)
		assert.NoError(f.t, err)
		assert.NoError(f.t, request.Body.Close())
	}
	if expected.requestBody == "" {
		assert.Empty(f.t, string(requestBody))
	} else {
		assert.JSONEq(f.t, expected.requestBody, string(requestBody))
	}

	return &http.Response{
		StatusCode: expected.statusCode,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(expected.responseBody)),
		Request:    request,
	}, nil
}

func Test_New(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		data        string
		expectedTTL *uint32
		errMessage  string
	}{
		"minimal_settings": {
			data: `{"token": "token", "account_id": "1010"}`,
		},
		"with_ttl": {
			data:        `{"token": "token", "account_id": "1010", "ttl": 600}`,
			expectedTTL: new(uint32(600)),
		},
		"malformed_json": {
			data:       `{`,
			errMessage: "unexpected end of JSON input",
		},
		"token_missing": {
			data:       `{"account_id": "1010"}`,
			errMessage: "token is not set",
		},
		"account_id_missing": {
			data:       `{"token": "token"}`,
			errMessage: "account ID is not set",
		},
		"account_id_with_letter": {
			data:       `{"token": "token", "account_id": "10a0"}`,
			errMessage: "account ID is not valid",
		},
		"account_id_with_sign": {
			data:       `{"token": "token", "account_id": "-1010"}`,
			errMessage: "account ID is not valid",
		},
		"account_id_with_path": {
			data:       `{"token": "token", "account_id": "1010/zones"}`,
			errMessage: "account ID is not valid",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, err := New(json.RawMessage(testCase.data), "example.com", "www",
				ipversion.IP4, netip.Prefix{})

			if testCase.errMessage != "" {
				require.ErrorContains(t, err, testCase.errMessage)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "example.com", provider.Domain())
			assert.Equal(t, "www", provider.Owner())
			assert.Equal(t, ipversion.IP4, provider.IPVersion())
			assert.Equal(t, testCase.expectedTTL, provider.TTL())
		})
	}
}

func Test_Provider_Update(t *testing.T) { //nolint:maintidx // The table has many test cases.
	t.Parallel()

	const (
		recordsURL = "https://api.dnsimple.com/v2/1010/zones/example.com/records"
		recordURL  = recordsURL + "/1"
		listWWWA   = recordsURL + "?name=www&per_page=100&type=A"
		ipv4       = "203.0.113.2"
		ipv6       = "2001:db8::2"
		oldRecord  = `{"id":1,"name":"www","type":"A","content":"203.0.113.1","ttl":3600}`
		newRecord  = `{"id":1,"name":"www","type":"A","content":"203.0.113.2","ttl":3600}`
		sameRecord = `{"data":[` + newRecord + `],"pagination":{"total_entries":1}}`
		oneOld     = `{"data":[` + oldRecord + `],"pagination":{"total_entries":1}}`
		noRecord   = `{"data":[],"pagination":{"total_entries":0}}`
	)

	list := func(url, responseBody string) exchange {
		return exchange{method: http.MethodGet, url: url, statusCode: http.StatusOK, responseBody: responseBody}
	}
	create := func(requestBody string, statusCode int, responseBody string) exchange {
		return exchange{
			method: http.MethodPost, url: recordsURL, requestBody: requestBody,
			statusCode: statusCode, responseBody: responseBody,
		}
	}
	patch := func(requestBody string, statusCode int, responseBody string) exchange {
		return exchange{
			method: http.MethodPatch, url: recordURL, requestBody: requestBody,
			statusCode: statusCode, responseBody: responseBody,
		}
	}

	testCases := map[string]struct {
		owner       string // defaults to www
		ip          string // defaults to ipv4
		ttl         uint32
		exchanges   []exchange
		errMessages []string
		expectedTTL *uint32
	}{
		"create_ipv4_subdomain": {
			exchanges: []exchange{
				list(listWWWA, noRecord),
				create(`{"name":"www","type":"A","content":"203.0.113.2"}`,
					http.StatusCreated, `{"data":`+newRecord+`}`),
			},
			expectedTTL: new(uint32(3600)),
		},
		"create_ipv6_apex_with_ttl": {
			owner: "@",
			ip:    ipv6,
			ttl:   600,
			exchanges: []exchange{
				list(recordsURL+"?name=&per_page=100&type=AAAA", noRecord),
				create(`{"name":"","type":"AAAA","content":"2001:db8::2","ttl":600}`, http.StatusCreated,
					`{"data":{"id":1,"name":"","type":"AAAA","content":"2001:db8::2","ttl":600}}`),
			},
			expectedTTL: new(uint32(600)),
		},
		"create_wildcard": {
			owner: "*",
			exchanges: []exchange{
				list(recordsURL+"?name=%2A&per_page=100&type=A", noRecord),
				create(`{"name":"*","type":"A","content":"203.0.113.2"}`, http.StatusCreated,
					`{"data":{"id":1,"name":"*","type":"A","content":"203.0.113.2","ttl":3600}}`),
			},
			expectedTTL: new(uint32(3600)),
		},
		"up_to_date_without_configured_ttl": {
			exchanges:   []exchange{list(listWWWA, sameRecord)},
			expectedTTL: new(uint32(3600)),
		},
		"up_to_date_with_equal_ttl": {
			ttl:         3600,
			exchanges:   []exchange{list(listWWWA, sameRecord)},
			expectedTTL: new(uint32(3600)),
		},
		"up_to_date_ipv6_in_other_notation": {
			ip: ipv6,
			exchanges: []exchange{
				list(recordsURL+"?name=www&per_page=100&type=AAAA",
					`{"data":[{"id":1,"name":"www","type":"AAAA","content":"2001:DB8:0:0:0:0:0:2","ttl":3600}]}`),
			},
			expectedTTL: new(uint32(3600)),
		},
		"update_content_and_keep_ttl": {
			exchanges: []exchange{
				list(listWWWA, oneOld),
				patch(`{"content":"203.0.113.2"}`, http.StatusOK, `{"data":`+newRecord+`}`),
			},
			expectedTTL: new(uint32(3600)),
		},
		"update_content_and_ttl": {
			ttl: 600,
			exchanges: []exchange{
				list(listWWWA, oneOld),
				patch(`{"content":"203.0.113.2","ttl":600}`, http.StatusOK,
					`{"data":{"id":1,"name":"www","type":"A","content":"203.0.113.2","ttl":600}}`),
			},
			expectedTTL: new(uint32(600)),
		},
		"update_ttl_only": {
			ttl: 600,
			exchanges: []exchange{
				list(listWWWA, sameRecord),
				patch(`{"content":"203.0.113.2","ttl":600}`, http.StatusOK,
					`{"data":{"id":1,"name":"www","type":"A","content":"203.0.113.2","ttl":600}}`),
			},
			expectedTTL: new(uint32(600)),
		},
		"apex_ignores_record_of_other_name": {
			owner: "@",
			exchanges: []exchange{
				list(recordsURL+"?name=&per_page=100&type=A", oneOld),
				create(`{"name":"","type":"A","content":"203.0.113.2"}`, http.StatusCreated,
					`{"data":{"id":2,"name":"","type":"A","content":"203.0.113.2","ttl":3600}}`),
			},
			expectedTTL: new(uint32(3600)),
		},
		"owner_in_other_case": {
			owner:       "WWW",
			exchanges:   []exchange{list(recordsURL+"?name=WWW&per_page=100&type=A", sameRecord)},
			expectedTTL: new(uint32(3600)),
		},
		"multiple_records": {
			exchanges: []exchange{
				list(listWWWA, `{"data":[`+oldRecord+`,`+
					`{"id":2,"name":"www","type":"A","content":"203.0.113.3","ttl":3600}]}`),
			},
			errMessages: []string{"wrong number of results received: 2"},
		},
		"create_returns_mismatching_ip": {
			exchanges: []exchange{
				list(listWWWA, noRecord),
				create(`{"name":"www","type":"A","content":"203.0.113.2"}`,
					http.StatusCreated, `{"data":`+oldRecord+`}`),
			},
			errMessages: []string{"mismatching IP address received"},
		},
		"create_returns_malformed_ip": {
			exchanges: []exchange{
				list(listWWWA, noRecord),
				create(`{"name":"www","type":"A","content":"203.0.113.2"}`,
					http.StatusCreated, `{"data":{"id":1,"content":"not-an-ip","ttl":3600}}`),
			},
			errMessages: []string{"malformed IP address received"},
		},
		"update_returns_mismatching_ip": {
			exchanges: []exchange{
				list(listWWWA, oneOld),
				patch(`{"content":"203.0.113.2"}`, http.StatusOK, `{"data":`+oldRecord+`}`),
			},
			errMessages: []string{"mismatching IP address received"},
		},
		"update_returns_malformed_ip": {
			exchanges: []exchange{
				list(listWWWA, oneOld),
				patch(`{"content":"203.0.113.2"}`, http.StatusOK,
					`{"data":{"id":1,"content":"not-an-ip","ttl":3600}}`),
			},
			errMessages: []string{"malformed IP address received"},
		},
		"list_unauthorized": {
			exchanges: []exchange{{
				method: http.MethodGet, url: listWWWA, statusCode: http.StatusUnauthorized,
				responseBody: `{"message":"Authentication failed"}`,
			}},
			errMessages: []string{"bad authentication", "401", "Authentication failed"},
		},
		"list_forbidden": {
			exchanges: []exchange{{
				method: http.MethodGet, url: listWWWA, statusCode: http.StatusForbidden,
				responseBody: `{"message":"Permission denied"}`,
			}},
			errMessages: []string{"bad authentication", "403", "Permission denied"},
		},
		"list_zone_not_found": {
			exchanges: []exchange{{
				method: http.MethodGet, url: listWWWA, statusCode: http.StatusNotFound,
				responseBody: `{"message":"Zone ` + "`example.com`" + ` not found"}`,
			}},
			errMessages: []string{"404", "Zone `example.com` not found"},
		},
		"create_validation_failed": {
			exchanges: []exchange{
				list(listWWWA, noRecord),
				create(`{"name":"www","type":"A","content":"203.0.113.2"}`, http.StatusBadRequest,
					`{"message":"Validation failed","errors":{"content":["is invalid"]}}`),
			},
			errMessages: []string{"400", "Validation failed", "content", "is invalid"},
		},
		"update_validation_failed": {
			ttl: 1,
			exchanges: []exchange{
				list(listWWWA, oneOld),
				patch(`{"content":"203.0.113.2","ttl":1}`, http.StatusBadRequest,
					`{"message":"Validation failed","errors":{"ttl":["is too low"]}}`),
			},
			errMessages: []string{"400", "Validation failed", "ttl", "is too low"},
		},
		"non_json_error_body": {
			exchanges: []exchange{{
				method: http.MethodGet, url: listWWWA, statusCode: http.StatusBadGateway,
				responseBody: "<html>\n<body>Bad gateway</body>\n</html>\n",
			}},
			errMessages: []string{"502", "<body>Bad gateway</body>"},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			owner := testCase.owner
			if owner == "" {
				owner = "www"
			}
			ip := netip.MustParseAddr(ipv4)
			if testCase.ip != "" {
				ip = netip.MustParseAddr(testCase.ip)
			}

			data, err := json.Marshal(map[string]any{
				"token":      "token",
				"account_id": "1010",
				"ttl":        testCase.ttl,
			})
			require.NoError(t, err)
			provider, err := New(data, "example.com", owner, ipversion.IP4or6, netip.Prefix{})
			require.NoError(t, err)

			transport := &fakeTransport{t: t, exchanges: testCase.exchanges}
			client := &http.Client{Transport: transport}

			newIP, err := provider.Update(t.Context(), client, ip)

			if len(testCase.errMessages) == 0 {
				require.NoError(t, err)
				assert.Equal(t, ip, newIP)
				assert.Equal(t, testCase.expectedTTL, provider.TTL())
			} else {
				require.Error(t, err)
				for _, errMessage := range testCase.errMessages {
					assert.ErrorContains(t, err, errMessage)
				}
				assert.NotContains(t, err.Error(), "\n")
			}
			assert.Equal(t, len(testCase.exchanges), transport.count, "requests sent")
		})
	}
}
