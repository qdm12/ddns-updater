package provider

import (
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/qdm12/ddns-updater/internal/provider/constants"
	"github.com/qdm12/ddns-updater/pkg/publicip/ipversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_New(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		providerName string
		data         string
	}{
		"dnsimple": {
			providerName: "dnsimple",
			data:         `{"token": "token", "account_id": "1010"}`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			providerName := constants.DNSimple
			require.EqualValues(t, testCase.providerName, providerName)
			assert.Contains(t, constants.ProviderChoices(), providerName)

			provider, err := New(providerName, json.RawMessage(testCase.data),
				"example.com", "www", ipversion.IP4, netip.Prefix{})

			require.NoError(t, err)
			assert.Equal(t, "www.example.com", provider.BuildDomainName())
		})
	}
}
