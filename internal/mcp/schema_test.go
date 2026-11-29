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

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

// A list argument is declared as a list. Declared as a string whose
// description asked for "a JSON array", models sent a string with the list
// serialised inside it, and an 8B model's quoting inside that string cost a
// whole challenger run. The schema is where a model reads the shape.
func TestListArgumentsAreDeclaredAsArrays(t *testing.T) {
	fx := newFixture(t)
	jobID := seedJob(t, fx)
	type tool struct {
		Name        string `json:"name"`
		InputSchema struct {
			Properties map[string]struct {
				Type        string         `json:"type"`
				Description string         `json:"description"`
				Items       map[string]any `json:"items"`
				Enum        []string       `json:"enum"`
			} `json:"properties"`
			Required []string `json:"required"`
		} `json:"inputSchema"`
	}
	// Each role gets its own tools; list them all, once per role.
	var tools []tool
	for _, role := range []string{"", RoleFixer, RoleChallenger, RoleCoordinator, RoleArbiter, RoleTestBuilder} {
		fx.tools.Job = JobScope{}
		if role != "" {
			fx.tools.Job = JobScope{ID: jobID, Role: role, OwnerType: ownerBugItem, OwnerID: fx.bugID}
		}
		srv := server.NewMCPServer("test", "0.0.0", server.WithToolCapabilities(true))
		fx.tools.Register(srv, true)
		raw := mustJSON(srv.HandleMessage(context.Background(), mustJSON(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/list"})))
		var env struct {
			Result struct {
				Tools []tool `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("tools/list as %q: %v\n%s", role, err, raw)
		}
		tools = append(tools, env.Result.Tools...)
	}
	lists := map[string][]string{
		"record_claims":         {"claims"},
		"record_verdicts":       {"verdicts", "problems"},
		"submit_decision":       {"rulings"},
		"complete_item":         {"files"},
		"record_implementation": {"files", "skills_used"},
		"record_tests":          {"tests"},
		"review_tests":          {"reviews"},
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		for name, p := range tool.InputSchema.Properties {
			if p.Type == "string" && strings.Contains(strings.ToLower(p.Description), "json array") {
				t.Errorf("%s.%s: a list declared as a string", tool.Name, name)
			}
		}
		for _, name := range lists[tool.Name] {
			seen[tool.Name+"."+name] = true
			p, ok := tool.InputSchema.Properties[name]
			if !ok {
				t.Errorf("%s has no %s", tool.Name, name)
				continue
			}
			if p.Type != "array" || p.Items["type"] != "object" {
				t.Errorf("%s.%s: type %q, items %v; want an array of objects", tool.Name, name, p.Type, p.Items)
			}
			if props, _ := p.Items["properties"].(map[string]any); len(props) == 0 {
				t.Errorf("%s.%s: the item has no fields", tool.Name, name)
			}
		}
	}
	for tool, names := range lists {
		for _, n := range names {
			if !seen[tool+"."+n] {
				t.Errorf("%s.%s was not listed; is the tool name right?", tool, n)
			}
		}
	}

	// A fixed vocabulary is an enum in the schema, not prose: a model that
	// read "change | setup" in a description wrote "code".
	enums := map[string][]string{
		"record_claims.claims.kind":         {"fact", "assumption", "decision"},
		"record_verdicts.verdicts.verdict":  {"holds", "false", "unclear"},
		"record_verdicts.problems.about":    {"change", "setup"},
		"record_verdicts.problems.severity": {"blocking", "minor", "note"},
		"submit_decision.rulings.ruling":    {"accept", "reject"},
		"record_tests.tests.purpose":        {"problem", "guard"},
	}
	for _, tool := range tools {
		for name, p := range tool.InputSchema.Properties {
			props, _ := p.Items["properties"].(map[string]any)
			for fname, f := range props {
				want, ok := enums[tool.Name+"."+name+"."+fname]
				if !ok {
					continue
				}
				fm, _ := f.(map[string]any)
				got, _ := fm["enum"].([]any)
				if len(got) != len(want) {
					t.Errorf("%s.%s.%s: enum %v; want %v", tool.Name, name, fname, got, want)
				}
			}
		}
	}
	scalars := map[string]int{"submit_decision.move": 4, "record_arbitration.ruling": 3}
	for _, tool := range tools {
		for name := range tool.InputSchema.Properties {
			if n, ok := scalars[tool.Name+"."+name]; ok {
				raw := mustJSON(tool.InputSchema.Properties[name])
				var p map[string]any
				_ = json.Unmarshal(raw, &p)
				if got, _ := p["enum"].([]any); len(got) != n {
					t.Errorf("%s.%s: enum %v; want %d values", tool.Name, name, got, n)
				}
			}
		}
	}
}
