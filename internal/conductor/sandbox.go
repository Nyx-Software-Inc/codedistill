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
	"path/filepath"
	"strings"
)

// splitReadOnly orders the read-only paths around the writable ones.
//
// A sandbox layers its rules: on Linux a later bind mount shadows an earlier
// one, on macOS a later SBPL rule wins. A read-only path INSIDE a writable
// one (the checkout's git hooks) must therefore come after the writable
// bind, so it wins there. A read-only path that CONTAINS a writable one must
// come before, or it makes the writable path read-only too.
//
// That second case is what silenced every built-in agent's stats and left
// its TestBuilder unable to write a test: the built-in worker's own
// directory was marked read-only, and when the binary lives at the project
// root that directory holds the conductor's snapshots, run directories and
// cache. Mounted last, it swallowed them all. The fix in the caller stops
// marking it; the ordering here makes sure no other ancestor ever can.
func splitReadOnly(writable, readOnly []string) (above, within []string) {
	for _, r := range readOnly {
		isAbove := false
		for _, w := range writable {
			if contains(r, w) {
				isAbove = true
				break
			}
		}
		if isAbove {
			above = append(above, r)
		} else {
			within = append(within, r)
		}
	}
	return above, within
}

// contains reports whether path dir is a strict ancestor of path p.
func contains(dir, p string) bool {
	dir, p = filepath.Clean(dir), filepath.Clean(p)
	if dir == p {
		return false
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}
