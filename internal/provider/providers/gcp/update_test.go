package gcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type rewriteTransport struct {
	host string
	base http.RoundTripper
}

func (transport rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clonedRequest := request.Clone(request.Context())
	clonedRequest.URL.Scheme = "http"
	clonedRequest.URL.Host = transport.host
	return transport.base.RoundTrip(clonedRequest)
}

func Test_Provider_Update(t *testing.T) {
	t.Parallel()

	credentialsJSON := json.RawMessage(`{"type":"authorized_user",` +
		`"client_id":"id","client_secret":"secret","refresh_token":"refresh"}`)

	testCases := map[string]struct {
		domain       string
		owner        string
		ip           netip.Addr
		existingIP   string
		recordType   string
		expectedFQDN string
		wantMethod   string
		wantPath     string
	}{
		"root_domain_patch": {
			domain:       "domain.ca",
			owner:        "@",
			ip:           netip.MustParseAddr("10.10.10.250"),
			existingIP:   "10.10.10.251",
			recordType:   "A",
			expectedFQDN: "domain.ca.",
			wantMethod:   http.MethodPatch,
			wantPath:     "/dns/v1/projects/myproject/managedZones/myzone/rrsets/domain.ca./A",
		},
		"root_domain_create": {
			domain:       "domain.ca",
			owner:        "@",
			ip:           netip.MustParseAddr("10.10.10.250"),
			recordType:   "A",
			expectedFQDN: "domain.ca.",
			wantMethod:   http.MethodPost,
			wantPath:     "/dns/v1/projects/myproject/managedZones/myzone/rrsets",
		},
		"subdomain_patch": {
			domain:       "domain.ca",
			owner:        "sub",
			ip:           netip.MustParseAddr("10.10.10.250"),
			existingIP:   "10.10.10.251",
			recordType:   "A",
			expectedFQDN: "sub.domain.ca.",
			wantMethod:   http.MethodPatch,
			wantPath:     "/dns/v1/projects/myproject/managedZones/myzone/rrsets/sub.domain.ca./A",
		},
		"wildcard_patch": {
			domain:       "domain.ca",
			owner:        "*",
			ip:           netip.MustParseAddr("10.10.10.250"),
			existingIP:   "10.10.10.251",
			recordType:   "A",
			expectedFQDN: "*.domain.ca.",
			wantMethod:   http.MethodPatch,
			wantPath:     "/dns/v1/projects/myproject/managedZones/myzone/rrsets/*.domain.ca./A",
		},
		"root_domain_ipv6_patch": {
			domain:       "domain.ca",
			owner:        "@",
			ip:           netip.MustParseAddr("2001:db8::2"),
			existingIP:   "2001:db8::1",
			recordType:   "AAAA",
			expectedFQDN: "domain.ca.",
			wantMethod:   http.MethodPatch,
			wantPath:     "/dns/v1/projects/myproject/managedZones/myzone/rrsets/domain.ca./AAAA",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var getPath string
			var writeMethod string
			var writePath string
			var writtenRRSet recordResourceSet

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/token" {
					writer.Header().Set("Content-Type", "application/json")
					_, _ = writer.Write([]byte(`{"access_token":"test-token","token_type":"Bearer","expires_in":3600}`))
					return
				}

				switch request.Method {
				case http.MethodGet:
					getPath = request.URL.Path
					if testCase.existingIP == "" {
						writer.WriteHeader(http.StatusNotFound)
						_, _ = writer.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
						return
					}
					writer.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(writer).Encode(recordResourceSet{
						Name:    testCase.expectedFQDN,
						Rrdatas: []string{testCase.existingIP},
						Type:    testCase.recordType,
					})
				case http.MethodPost, http.MethodPatch:
					writeMethod = request.Method
					writePath = request.URL.Path
					_ = json.NewDecoder(request.Body).Decode(&writtenRRSet)
					writer.WriteHeader(http.StatusOK)
				default:
					writer.WriteHeader(http.StatusMethodNotAllowed)
				}
			}))
			defer server.Close()

			client := &http.Client{
				Transport: rewriteTransport{
					host: strings.TrimPrefix(server.URL, "http://"),
					base: server.Client().Transport,
				},
			}

			provider := &Provider{
				domain:      testCase.domain,
				owner:       testCase.owner,
				project:     "myproject",
				zone:        "myzone",
				credentials: credentialsJSON,
				credType:    google.AuthorizedUser,
			}

			ctx := context.WithValue(t.Context(), oauth2.HTTPClient, client)
			newIP, err := provider.Update(ctx, client, testCase.ip)
			require.NoError(t, err)
			assert.Equal(t, testCase.ip, newIP)

			expectedGetPath := "/dns/v1/projects/myproject/managedZones/myzone/rrsets/" +
				testCase.expectedFQDN + "/" + testCase.recordType
			assert.Equal(t, expectedGetPath, getPath)
			assert.Equal(t, testCase.wantMethod, writeMethod)
			assert.Equal(t, testCase.wantPath, writePath)
			assert.Equal(t, testCase.expectedFQDN, writtenRRSet.Name)
			assert.Equal(t, testCase.recordType, writtenRRSet.Type)
			assert.Equal(t, []string{testCase.ip.String()}, writtenRRSet.Rrdatas)
		})
	}
}
