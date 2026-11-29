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

package modelprobe

import "testing"

// Ollama's /api/show "parameters" is the Modelfile's text: one "name value"
// per line. Numbers become numbers, stop sequences are the template's
// business, and a model that stated nothing yields nil, not an empty map.
func TestParseOllamaParameters(t *testing.T) {
	text := "repeat_penalty                 1\nstop                           \"<|im_start|>\"\nstop                           \"<|im_end|>\"\ntemperature                    0.6\ntop_k                          20\ntop_p                          0.95\nnum_ctx                        40960"
	got := parseOllamaParameters(text)
	if got["temperature"] != 0.6 || got["top_k"] != 20.0 || got["top_p"] != 0.95 || got["repeat_penalty"] != 1.0 {
		t.Errorf("defaults = %v", got)
	}
	if _, has := got["stop"]; has {
		t.Error("stop sequences are not a knob")
	}
	if parseOllamaParameters("") != nil {
		t.Error("nothing stated must be nil")
	}
}
