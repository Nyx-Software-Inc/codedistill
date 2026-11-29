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

package mcp

import "testing"

func TestToolFailures(t *testing.T) {
	var f ToolFailures
	var u LiveUsage
	f.Add("read_file", true, "no such file")
	f.Add("read_file", false, "")
	for i := 0; i < 3; i++ {
		f.Add("record_verdicts", true, "verdicts is missing")
	}
	f.Into(&u)
	if u.Failed != 4 || u.FailedRun != 3 || u.LastFailure != "record_verdicts: verdicts is missing" {
		t.Fatalf("usage = %+v", u)
	}
	f.Add("record_verdicts", true, "another error")
	f.Into(&u)
	if u.FailedRun != 1 {
		t.Errorf("a different error starts a new run: %+v", u)
	}
}
