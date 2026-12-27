package shoutrrr

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_ValidateAddresses(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		addresses  []string
		errMessage string
	}{
		"no_address": {},
		"unreachable_services": {
			addresses: []string{
				"matrix://user:password@127.0.0.1:0",
				"gotify://127.0.0.1:0/Aaa.bbb.ccc.ddd",
			},
		},
		"malformed_address": {
			addresses:  []string{"matrix://user:password@127.0.0.1:port"},
			errMessage: "invalid port",
		},
		"unknown_service": {
			addresses:  []string{"generic://example.com", "unknown://example.com"},
			errMessage: `unknown service "unknown"`,
		},
		"invalid_option": {
			addresses:  []string{"matrix://user:password@127.0.0.1:0?unknown=1"},
			errMessage: "unknown is not a valid config key",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := ValidateAddresses(testCase.addresses)

			if testCase.errMessage == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, testCase.errMessage)
			}
		})
	}
}
