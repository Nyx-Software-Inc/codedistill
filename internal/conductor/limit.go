// =============================================================================
//  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.
//
//  CodeDistill
//
//  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
//  Public License v3.0 (see the LICENSE file) and, separately, a commercial
//  license available from Nyx Software, Inc. Use outside the terms of one of those
//  licenses is prohibited.
//
//  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
// =============================================================================

package conductor

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A provider that refuses the account says when it will take requests again:
// Claude's "You've hit your 5-hour limit · resets 12:30pm (America/New_York)".
// A job paused on that goes back in line on its own at that time, so a run
// left overnight carries on without anyone watching for the new window.

const (
	// limitRetry is how long to wait when the provider gave no time that
	// could be read, and after a reset that has only just passed.
	limitRetry = 15 * time.Minute
	// limitMargin is added to the provider's time: its clock and ours differ,
	// and a request a few seconds early is refused again.
	limitMargin = time.Minute
	// limitFar is further than any limit resets (the longest is a week).
	limitFar = 8 * 24 * time.Hour
)

var resetAt = regexp.MustCompile(`(?i)resets?\s+(?:at\s+)?(?:([a-z]{3,9})\.?\s+(\d{1,2}),?\s+(?:at\s+)?)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?:\s*\(([^)]+)\))?`)

var months = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

// LimitReset is when a job refused with why may try again: the time the
// provider named, a little after; else a short wait, to ask again.
func LimitReset(why string, now time.Time) time.Time {
	m := resetAt.FindStringSubmatch(why)
	if m == nil {
		return now.Add(limitRetry)
	}
	loc := now.Location()
	if m[6] != "" {
		if l, err := time.LoadLocation(strings.TrimSpace(m[6])); err == nil {
			loc = l
		}
	}
	hour, _ := strconv.Atoi(m[3])
	minute, _ := strconv.Atoi(m[4])
	if hour < 1 || hour > 12 || minute > 59 {
		return now.Add(limitRetry)
	}
	hour %= 12
	if strings.EqualFold(m[5], "pm") {
		hour += 12
	}
	local := now.In(loc)
	at := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, loc)
	if len(m[1]) >= 3 {
		// A date too: a weekly limit says "resets Dec 3, 9am".
		mon, ok := months[strings.ToLower(m[1][:3])]
		day, _ := strconv.Atoi(m[2])
		if !ok || day < 1 || day > 31 {
			return now.Add(limitRetry)
		}
		at = time.Date(local.Year(), mon, day, hour, minute, 0, 0, loc)
		if at.Before(now.Add(-24 * time.Hour)) {
			at = at.AddDate(1, 0, 0) // December's message read in January
		}
	} else if !at.After(now) {
		// The time named has passed today. Just passed means the limit is
		// resetting now, not tomorrow: ask again shortly.
		if now.Sub(at) < 2*limitRetry {
			return now.Add(limitRetry)
		}
		at = at.AddDate(0, 0, 1)
	}
	at = at.Add(limitMargin)
	if !at.After(now) || at.Sub(now) > limitFar {
		return now.Add(limitRetry)
	}
	return at
}
