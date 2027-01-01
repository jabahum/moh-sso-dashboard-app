// Package quiethours decides when an email to someone inside the daily quiet
// hours set in their notification preferences may go out.
package quiethours

import (
	"strconv"
	"strings"
	"time"
)

// EastAfrica is used when the configured zone is not in the system's timezone
// database (Uganda has no daylight saving).
var EastAfrica = time.FixedZone("EAT", 3*60*60)

// Location is the zone quiet hours are read in: the named zone, Africa/Kampala
// when the name is empty, and EastAfrica when the zone is unknown.
func Location(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Africa/Kampala"
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return EastAfrica
	}
	return location
}

// End reports whether now falls in the daily quiet hours from start to end
// ("HH:MM", in now's zone) and, if so, when they end. A window whose end is
// before its start runs overnight; equal or invalid times mean none.
func End(now time.Time, start, end string) (time.Time, bool) {
	startMinute, okStart := minuteOfDay(start)
	endMinute, okEnd := minuteOfDay(end)
	if !okStart || !okEnd || startMinute == endMinute {
		return time.Time{}, false
	}

	minute := now.Hour()*60 + now.Minute()
	var quiet bool
	if startMinute < endMinute {
		quiet = minute >= startMinute && minute < endMinute
	} else {
		quiet = minute >= startMinute || minute < endMinute
	}
	if !quiet {
		return time.Time{}, false
	}

	until := time.Date(now.Year(), now.Month(), now.Day(), endMinute/60, endMinute%60, 0, 0, now.Location())
	if !until.After(now) {
		until = until.AddDate(0, 0, 1)
	}
	return until, true
}

func minuteOfDay(value string) (int, bool) {
	hours, minutes, ok := strings.Cut(strings.TrimSpace(value), ":")
	if !ok {
		return 0, false
	}
	h, errH := strconv.Atoi(hours)
	m, errM := strconv.Atoi(minutes)
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
