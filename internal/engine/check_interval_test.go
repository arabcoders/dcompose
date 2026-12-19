package engine_test

import (
	"testing"
	"time"

	"github.com/arabcoders/dcompose/internal/engine"
)

func TestParseCheckInterval(t *testing.T) {
	for _, test := range []struct {
		value    string
		interval time.Duration
	}{
		{"1m", time.Minute},
		{"30m", 30 * time.Minute},
		{"1h30m", 90 * time.Minute},
		{"1d", 24 * time.Hour},
		{"2w", 14 * 24 * time.Hour},
	} {
		interval, err := engine.ParseCheckInterval(test.value)
		if nil != err || test.interval != interval {
			t.Fatalf("interval %q: got %v, %v", test.value, interval, err)
		}
	}
	for _, value := range []string{
		"", "off", "59s", "0", "0d", "0w", "-1d", "-1h", "1.5d", "d", "w", "1D", "1W", "1d12h", "100000000d",
	} {
		t.Run(value, func(t *testing.T) {
			if _, err := engine.ParseCheckInterval(value); nil == err {
				t.Fatalf("accepted invalid interval %q", value)
			}
		})
	}
}
