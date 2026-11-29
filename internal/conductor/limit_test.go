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
	"testing"
	"time"
)

func TestLimitReset(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zone data")
	}
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, ny)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ name, why, now, want string }{
		{"later today", "You've hit your 5-hour limit · resets 12:30pm (America/New_York)", "2026-11-27 08:53", "2026-11-27 12:31"},
		{"after midnight", "You've hit your 5-hour limit · resets 1am (America/New_York)", "2026-11-27 22:10", "2026-11-28 01:01"},
		{"noon and midnight", "limit reached, resets 12am (America/New_York)", "2026-11-27 22:10", "2026-11-28 00:01"},
		{"just passed: ask again soon, not tomorrow", "resets 12:30pm (America/New_York)", "2026-11-27 12:32", "2026-11-27 12:47"},
		{"a dated weekly limit", "You've hit your weekly limit · resets Dec 3, 9am (America/New_York)", "2026-11-27 08:53", "2026-12-03 09:01"},
		{"no time given", "usage limit reached", "2026-11-27 08:53", "2026-11-27 09:08"},
		{"nonsense time", "resets 25:99pm", "2026-11-27 08:53", "2026-11-27 09:08"},
	} {
		if got := LimitReset(c.why, at(c.now)); !got.Equal(at(c.want)) {
			t.Errorf("%s: %s, want %s", c.name, got.In(ny).Format("2006-01-02 15:04"), c.want)
		}
	}
	// The provider's zone, not this machine's.
	utc := at("2026-11-27 08:53").UTC()
	if got := LimitReset("resets 12:30pm (America/New_York)", utc); !got.Equal(at("2026-11-27 12:31")) {
		t.Errorf("from UTC: %s", got)
	}
}
