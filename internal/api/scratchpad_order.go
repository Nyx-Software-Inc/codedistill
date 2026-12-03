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

package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"unicode"

	"codedistill/internal/domain"
)

// The order a person sees a project's scratchpads in.
//
// It is one person's, per project: scratchpads can be shared, and one person
// rearranging a list must not reshuffle everyone else's. It is a preference
// of the interface and nothing more. The interface asks for the list in "my
// order" (GET …/scratchpads?order=mine); anything that does not ask (agents,
// the MCP tools, a script with an API token) gets the order of creation, as
// it always did, and never learns the preference exists.
//
// Three orders:
//
//   - oldest (the default): by creation date;
//   - alpha: by name, the way a person reads names, and it stays sorted as
//     scratchpads are added and renamed;
//   - manual: the person's own list. A scratchpad not on it yet (new, or newly
//     shared) goes at the end, oldest first among those.
//
// The manual list is kept while another order is in use, so switching away
// and back loses nothing.

const (
	padOrderOldest = "oldest"
	padOrderAlpha  = "alpha"
	padOrderManual = "manual"
)

// padOrderKeyPrefix + project id is the per-user setting that holds a padOrder.
const padOrderKeyPrefix = "ui.scratchpad_order."

type padOrder struct {
	Mode   string   `json:"mode"`
	Manual []string `json:"manual,omitempty"`
}

// padOrderFor reads the caller's order for a project. Anything missing or
// unreadable is the default: a preference must never break a list.
func (s *Server) padOrderFor(r *http.Request, projectID string) padOrder {
	o := padOrder{Mode: padOrderOldest}
	st, err := s.store.GetUserSetting(r.Context(), s.currentUser(r), padOrderKeyPrefix+projectID)
	if err != nil || st == nil {
		return o
	}
	var got padOrder
	if json.Unmarshal(st.Value, &got) != nil {
		return o
	}
	switch got.Mode {
	case padOrderAlpha, padOrderManual:
		o.Mode = got.Mode
	}
	o.Manual = got.Manual
	return o
}

// orderScratchpads puts a list, given oldest first, in the order asked for.
// It returns a new slice and never drops or repeats a scratchpad.
func orderScratchpads(list []*domain.Scratchpad, o padOrder) []*domain.Scratchpad {
	out := append([]*domain.Scratchpad(nil), list...)
	switch o.Mode {
	case padOrderAlpha:
		sort.SliceStable(out, func(i, j int) bool { return naturalLess(out[i].Name, out[j].Name) })
	case padOrderManual:
		place := map[string]int{}
		for i, id := range o.Manual {
			if _, seen := place[id]; !seen {
				place[id] = i
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			pi, iOK := place[out[i].ID]
			pj, jOK := place[out[j].ID]
			switch {
			case iOK && jOK:
				return pi < pj
			case iOK != jOK:
				return iOK // arranged ones first; the rest keep creation order after them
			}
			return false
		})
	}
	return out
}

// naturalLess orders names the way a person reads them: without regard to
// capitals, and with runs of digits compared as numbers, so "v0.9" comes
// before "v0.20" and "Sprint 2" before "Sprint 10".
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(strings.TrimSpace(a))), []rune(strings.ToLower(strings.TrimSpace(b)))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			si, sj := i, j
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na, nb := strings.TrimLeft(string(ra[si:i]), "0"), strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	if len(ra)-i != len(rb)-j {
		return len(ra)-i < len(rb)-j
	}
	return strings.TrimSpace(a) < strings.TrimSpace(b) // same but for capitals: a fixed order all the same
}
