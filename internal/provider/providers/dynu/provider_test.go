package dynu

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// rewriteTransport redirects all requests (to api.dynu.com) to the
// test server, without making the provider code test-aware.
type rewriteTransport struct {
	host string
	base http.RoundTripper
}

func (t rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request.URL.Scheme = "http"
	request.URL.Host = t.host
	return t.base.RoundTrip(request)
}

func Test_Provider_Update(t *testing.T) {
	t.Parallel()

	ipv4 := netip.AddrFrom4([4]byte{1, 2, 3, 4})
	ipv6 := netip.AddrFrom16([16]byte{0x20, 0x01, 15: 1})

	makeQuery := func(hostname, myIP, myIPv6 string) url.Values {
		return url.Values{
			"username": {"username"},
			"password": {"password"},
			"location": {"group"},
			"hostname": {hostname},
			"myip":     {myIP},
			"myipv6":   {myIPv6},
		}
	}
	makeAliasQuery := func(alias, myIP, myIPv6 string) url.Values {
		query := makeQuery("domain.com", myIP, myIPv6)
		query.Set("alias", alias)
		return query
	}

	testCases := map[string]struct {
		owner      string
		ip         netip.Addr
		responses  []string
		queries    []url.Values
		newIP      netip.Addr
		errMessage string
	}{
		"root_domain_ipv4": {
			owner:     "@",
			ip:        ipv4,
			responses: []string{"good 1.2.3.4"},
			queries:   []url.Values{makeQuery("domain.com", "1.2.3.4", "no")},
			newIP:     ipv4,
		},
		"root_domain_ipv6": {
			owner:     "@",
			ip:        ipv6,
			responses: []string{"nochg"},
			queries:   []url.Values{makeQuery("domain.com", "no", "2001::1")},
			newIP:     ipv6,
		},
		"root_domain_bad_authentication": {
			owner:      "@",
			ip:         ipv4,
			responses:  []string{"badauth"},
			queries:    []url.Values{makeQuery("domain.com", "1.2.3.4", "no")},
			errMessage: "bad authentication",
		},
		"subdomain_registered_on_its_own": {
			owner:     "sub",
			ip:        ipv4,
			responses: []string{"good 1.2.3.4"},
			queries:   []url.Values{makeQuery("sub.domain.com", "1.2.3.4", "no")},
			newIP:     ipv4,
		},
		"subdomain_record_of_domain": {
			owner:     "a.b",
			ip:        ipv6,
			responses: []string{"badauth", "good 2001::1"},
			queries: []url.Values{
				makeQuery("a.b.domain.com", "no", "2001::1"),
				makeAliasQuery("a.b", "no", "2001::1"),
			},
			newIP: ipv6,
		},
		"subdomain_bad_authentication": {
			owner:     "sub",
			ip:        ipv4,
			responses: []string{"badauth", "badauth"},
			queries: []url.Values{
				makeQuery("sub.domain.com", "1.2.3.4", "no"),
				makeAliasQuery("sub", "1.2.3.4", "no"),
			},
			errMessage: "bad authentication",
		},
		"wildcard_bad_authentication": {
			owner:      "*",
			ip:         ipv4,
			responses:  []string{"badauth"},
			queries:    []url.Values{makeQuery("any.domain.com", "1.2.3.4", "no")},
			errMessage: "bad authentication",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var queries []url.Values
			handler := func(responseWriter http.ResponseWriter, request *http.Request) {
				response := testCase.responses[len(queries)]
				queries = append(queries, request.URL.Query())
				_, err := responseWriter.Write([]byte(response))
				assert.NoError(t, err)
			}
			server := httptest.NewServer(http.HandlerFunc(handler))
			t.Cleanup(server.Close)

			client := &http.Client{Transport: rewriteTransport{
				host: strings.TrimPrefix(server.URL, "http://"),
				base: http.DefaultTransport,
			}}
			provider := &Provider{
				domain:   "domain.com",
				owner:    testCase.owner,
				group:    "group",
				username: "username",
				password: "password",
			}

			newIP, err := provider.Update(t.Context(), client, testCase.ip)

			if testCase.errMessage == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, testCase.errMessage)
			}
			assert.Equal(t, testCase.newIP, newIP)
			assert.Equal(t, testCase.queries, queries)
		})
	}
}
