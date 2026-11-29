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
	"encoding/json"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// jsonArg is a list or object argument as JSON text, however the model sent
// it. The tools describe these arguments as JSON in a string, which is what
// Claude sends; a smaller model often sends the array itself, which reading
// the argument as a string turned into "". One local model spent 49 turns
// resending a verdict that was being read as nothing.
func jsonArg(req mcp.CallToolRequest, name string) string {
	v, ok := req.GetArguments()[name]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// listOf declares a tool argument that is a list of objects, as a list.
//
// These used to be declared as strings whose description asked for "a JSON
// array", and models did exactly that: they sent a string, with the list
// serialised inside it, and a small model's quoting inside a string is where
// a verdict went wrong (qwen3:8b, 2026-11-26: Python quotes, call refused,
// run ended with no verdict). A tool-calling model emits real JSON structure
// in its arguments reliably; the schema is where it reads the shape. jsonArg
// still takes a string, for a client that sends one anyway.
//
// props are the item's fields by name: a type ("string", "integer",
// "boolean") or a {type, description} map; required names the ones that
// must be present.
func listOf(name, description string, required bool, props map[string]any, requiredProps ...string) mcp.ToolOption {
	fields := map[string]any{}
	for k, v := range props {
		if t, ok := v.(string); ok {
			fields[k] = map[string]any{"type": t}
		} else {
			fields[k] = v
		}
	}
	item := map[string]any{"type": "object", "properties": fields}
	if len(requiredProps) > 0 {
		item["required"] = requiredProps
	}
	opts := []mcp.PropertyOption{mcp.Description(description), mcp.Items(item)}
	if required {
		opts = append(opts, mcp.Required())
	}
	return mcp.WithArray(name, opts...)
}

// field is one item property with a description.
func field(typ, description string) map[string]any {
	return map[string]any{"type": typ, "description": description}
}

// oneOf is a string property with a fixed vocabulary. The vocabulary goes
// in the schema as an enum, not only in the description: a model reads the
// enum and chooses from it; one that read "change | setup" in prose wrote
// "code" three times (qwen3:8b, 2026-11-26).
func oneOf(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": description}
}
