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

package domain

import "testing"

// A role's knobs lay over whatever is under them key by key; neither side
// is changed; nothing set is nil, not an empty map, so JSON stays "{}".
func TestModelParamsOverAndZero(t *testing.T) {
	under := ModelParams{"think": true, "temperature": 0.7, "seed": 1}
	role := ModelParams{"think": false, "seed": 7}
	got := under.Over(role)
	if got["think"] != false || got["temperature"] != 0.7 || got["seed"] != 7 {
		t.Errorf("over = %v", got)
	}
	if under["think"] != true || under["seed"] != 1 || len(role) != 2 {
		t.Errorf("Over changed its arguments: %v %v", under, role)
	}
	var z ModelParams
	if !z.IsZero() || z.JSON() != "{}" || z.Summary() != "" || z.Over(nil) != nil {
		t.Errorf("zero value: IsZero=%v JSON=%q Summary=%q", z.IsZero(), z.JSON(), z.Summary())
	}
	for _, s := range []string{"", "{}", "not json", "[1,2]"} {
		if ParseModelParams(s) != nil {
			t.Errorf("%q must read as nothing set: a bad row must not stop a model running", s)
		}
	}
}

func TestModelParamsSummaryAndRoundTrip(t *testing.T) {
	p := ParseModelParams(`{"think":false,"temperature":0.2,"top_p":0.9}`)
	if got := p.Summary(); got != "temperature 0.2 · thinking off · top_p 0.9" {
		t.Errorf("summary = %q", got)
	}
	if ParseModelParams(p.JSON()).Summary() != p.Summary() {
		t.Error("JSON did not round-trip")
	}
}

func TestModelDescriptionCan(t *testing.T) {
	d := ParseModelDescription(`{"capabilities":["completion","tools","thinking"],"defaults":{"temperature":0.6},"source":"api/show"}`)
	if !d.Can("thinking") || d.Can("vision") || d.Defaults["temperature"] != 0.6 {
		t.Errorf("description = %+v", d)
	}
	if ParseModelDescription("garbage").Can("thinking") {
		t.Error("garbage described a capability")
	}
}
