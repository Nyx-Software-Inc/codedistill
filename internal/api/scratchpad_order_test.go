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
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"codedistill/internal/domain"
)

func padNames(list []*domain.Scratchpad) string {
	var n []string
	for _, p := range list {
		n = append(n, p.Name)
	}
	return strings.Join(n, ",")
}

func TestOrderScratchpads(t *testing.T) {
	// Oldest first, as the store returns them.
	list := []*domain.Scratchpad{
		{ID: "1", Name: "v0.20.2"}, {ID: "2", Name: "Backlog"}, {ID: "3", Name: "v0.9"},
		{ID: "4", Name: "analysis"}, {ID: "5", Name: "Sprint 10"}, {ID: "6", Name: "Sprint 2"},
	}
	for _, c := range []struct {
		name string
		o    padOrder
		want string
	}{
		{"oldest is the list as given", padOrder{Mode: padOrderOldest}, "v0.20.2,Backlog,v0.9,analysis,Sprint 10,Sprint 2"},
		{"an unknown order is oldest", padOrder{Mode: "sideways"}, "v0.20.2,Backlog,v0.9,analysis,Sprint 10,Sprint 2"},
		{"alphabetical: capitals ignored, numbers as numbers", padOrder{Mode: padOrderAlpha}, "analysis,Backlog,Sprint 2,Sprint 10,v0.9,v0.20.2"},
		{"alphabetical ignores a manual list kept for later", padOrder{Mode: padOrderAlpha, Manual: []string{"6", "1"}}, "analysis,Backlog,Sprint 2,Sprint 10,v0.9,v0.20.2"},
		{"my order, with the ones not arranged yet at the end, oldest first", padOrder{Mode: padOrderManual, Manual: []string{"4", "2", "6"}}, "analysis,Backlog,Sprint 2,v0.20.2,v0.9,Sprint 10"},
		{"my order survives ids that no longer exist, and repeats", padOrder{Mode: padOrderManual, Manual: []string{"gone", "3", "3", "1"}}, "v0.9,v0.20.2,Backlog,analysis,Sprint 10,Sprint 2"},
		{"my order with nothing arranged is oldest", padOrder{Mode: padOrderManual}, "v0.20.2,Backlog,v0.9,analysis,Sprint 10,Sprint 2"},
	} {
		got := orderScratchpads(list, c.o)
		if padNames(got) != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, padNames(got), c.want)
		}
		if len(got) != len(list) {
			t.Errorf("%s: %d scratchpads in, %d out", c.name, len(list), len(got))
		}
	}
	if padNames(list) != "v0.20.2,Backlog,v0.9,analysis,Sprint 10,Sprint 2" {
		t.Error("the caller's list was reordered in place")
	}
}

func TestNaturalLess(t *testing.T) {
	for _, c := range []struct{ a, b string }{
		{"v0.9", "v0.20"}, {"v0.20", "v0.20.2"}, {"Sprint 2", "Sprint 10"}, {"apple", "Banana"},
		{"Backlog", "backlog 2"}, {"item 007", "item 8"}, {"a", "ab"}, {"2 fast", "10 slow"},
	} {
		if !naturalLess(c.a, c.b) || naturalLess(c.b, c.a) {
			t.Errorf("%q should come before %q", c.a, c.b)
		}
	}
	if naturalLess("Same", "Same") {
		t.Error("a name is not before itself")
	}
}

// The interface asks for the caller's order; everything else, agents and
// scripts among them, gets creation order whatever the preference says.
func TestScratchpadOrder_OnlyWhenAskedFor(t *testing.T) {
	srv, _, store := setupWithStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	store.CreateProject(ctx, &domain.Project{ID: "p1", Name: "P", CreatedAt: now})
	for i, n := range []string{"zebra", "Apple", "mango"} {
		store.CreateScratchpad(ctx, &domain.Scratchpad{ID: n, ProjectID: "p1", Name: n, ClassificationMode: "full",
			CreatedAt: now.Add(time.Duration(i) * time.Second)})
	}
	list := func(query string) string {
		resp, err := http.Get(srv.URL + "/api/v1/projects/p1/scratchpads" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var got []*domain.Scratchpad
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		return padNames(got)
	}
	set := func(value string) {
		store.SetUserSetting(ctx, &domain.UserSetting{UserID: localUserID, Key: padOrderKeyPrefix + "p1",
			Value: json.RawMessage(value), UpdatedAt: now})
	}
	if got := list("?order=mine"); got != "zebra,Apple,mango" {
		t.Errorf("no preference yet: %s", got)
	}
	set(`{"mode":"alpha"}`)
	if got := list("?order=mine"); got != "Apple,mango,zebra" {
		t.Errorf("alphabetical: %s", got)
	}
	if got := list(""); got != "zebra,Apple,mango" {
		t.Errorf("not asked for, so creation order: %s", got)
	}
	set(`{"mode":"manual","manual":["mango","zebra"]}`)
	if got := list("?order=mine"); got != "mango,zebra,Apple" {
		t.Errorf("my order: %s", got)
	}
	set(`not json`)
	if got := list("?order=mine"); got != "zebra,Apple,mango" {
		t.Errorf("an unreadable preference must not break the list: %s", got)
	}
	// Another project's preference is its own.
	if got := s2(t, srv.URL, store, now); got != "b,a" {
		t.Errorf("a second project took the first one's order: %s", got)
	}
}

func s2(t *testing.T, base string, store interface {
	CreateProject(context.Context, *domain.Project) error
	CreateScratchpad(context.Context, *domain.Scratchpad) error
}, now time.Time) string {
	t.Helper()
	ctx := context.Background()
	store.CreateProject(ctx, &domain.Project{ID: "p2", Name: "Q", CreatedAt: now})
	for i, n := range []string{"b", "a"} {
		store.CreateScratchpad(ctx, &domain.Scratchpad{ID: "p2-" + n, ProjectID: "p2", Name: n, ClassificationMode: "full",
			CreatedAt: now.Add(time.Duration(i) * time.Second)})
	}
	resp, err := http.Get(base + "/api/v1/projects/p2/scratchpads?order=mine")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got []*domain.Scratchpad
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return padNames(got)
}
