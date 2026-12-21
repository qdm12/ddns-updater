package records

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func Test_formatTimeSince(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	testCases := map[string]struct {
		duration time.Duration
		expected string
	}{
		"just_now":          {duration: 9 * time.Second, expected: "just now"},
		"seconds":           {duration: 42 * time.Second, expected: "42s ago"},
		"minutes":           {duration: 5*time.Minute + 30*time.Second, expected: "5m ago"},
		"hours_exact":       {duration: 3 * time.Hour, expected: "3h ago"},
		"hours_and_minutes": {duration: 3*time.Hour + 7*time.Minute, expected: "3h 7m ago"},
		"days_exact":        {duration: 48 * time.Hour, expected: "2d ago"},
		"days_and_hours":    {duration: 50*time.Hour + 59*time.Minute, expected: "2d 2h ago"},
		"weeks_exact":       {duration: 14 * 24 * time.Hour, expected: "2w ago"},
		"weeks_and_days":    {duration: 17 * 24 * time.Hour, expected: "2w 3d ago"},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			result := formatTimeSince(now.Add(-testCase.duration), now)
			assert.Equal(t, testCase.expected, result)
		})
	}
}
