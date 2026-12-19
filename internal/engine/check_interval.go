package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ParseCheckInterval parses an image check interval of at least one minute.
// Durations use Go syntax. Positive integers with a d or w suffix specify days or weeks.
func ParseCheckInterval(value string) (time.Duration, error) {
	var interval time.Duration
	if strings.HasSuffix(value, "d") || strings.HasSuffix(value, "w") {
		unit := 24 * time.Hour
		if strings.HasSuffix(value, "w") {
			unit = 7 * 24 * time.Hour
		}
		count, err := strconv.ParseUint(value[:len(value)-1], 10, 64)
		if nil != err || 0 == count {
			return 0, fmt.Errorf("invalid check interval %q", value)
		}
		if uint64(math.MaxInt64)/uint64(unit) < count {
			return 0, fmt.Errorf("check interval %q is too large", value)
		}
		interval = time.Duration(count) * unit
	} else {
		var err error
		interval, err = time.ParseDuration(value)
		if nil != err {
			return 0, fmt.Errorf("invalid check interval %q: %w", value, err)
		}
	}
	if time.Minute > interval {
		return 0, fmt.Errorf("check interval %q must be at least 1m", value)
	}
	return interval, nil
}
