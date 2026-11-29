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

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ModelParams is how a model runs for one role: the knobs a user set on the
// agent-plus-model binding, by knob key (docs/design/model-parameters.md).
//
// A map, not a struct: the knobs are data the protocol adapter publishes
// (Knob) and the model's description filters, so a knob a vendor adds next
// month is a catalogue entry, not a schema change. Empty means the model's
// own defaults, which is what every binding stored before this meant.
type ModelParams map[string]any

// IsZero: nothing set.
func (p ModelParams) IsZero() bool { return len(p) == 0 }

// Over lays o over p: whatever o sets wins. Neither argument is changed.
func (p ModelParams) Over(o ModelParams) ModelParams {
	if len(p) == 0 && len(o) == 0 {
		return nil
	}
	out := ModelParams{}
	for k, v := range p {
		out[k] = v
	}
	for k, v := range o {
		out[k] = v
	}
	return out
}

// ParseModelParams reads the stored JSON form. Empty, "{}" and anything
// unreadable are nothing set: a bad row must not keep a model from running
// at all. It runs on its defaults, as it did before the row existed.
func ParseModelParams(s string) ModelParams {
	if s == "" || s == "{}" {
		return nil
	}
	var p ModelParams
	if json.Unmarshal([]byte(s), &p) != nil || len(p) == 0 {
		return nil
	}
	return p
}

// JSON is the stored form: "{}" for nothing set.
func (p ModelParams) JSON() string {
	if len(p) == 0 {
		return "{}"
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Summary is p as a person reads it on a card: "thinking off · temperature
// 0.2 · top_p 0.9". "" for nothing set.
func (p ModelParams) Summary() string {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		v := p[k]
		if k == KnobThink {
			if b, ok := v.(bool); ok {
				if b {
					parts = append(parts, "thinking on")
				} else {
					parts = append(parts, "thinking off")
				}
				continue
			}
		}
		parts = append(parts, fmt.Sprintf("%s %v", k, v))
	}
	return strings.Join(parts, " · ")
}

// KnobThink is the one knob every protocol spells its own way: whether a
// hybrid model reasons before it answers. One key on the user's side; each
// adapter puts it on its wire (Ollama's think, Anthropic's and Gemini's
// budgets, OpenAI's reasoning effort).
const KnobThink = "think"

// Knob is one setting a protocol's wire accepts, published as data so the
// form is generated rather than written per knob — the way WorkflowParam
// drives the submission dialog.
type Knob struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Type: bool | number | int | enum | text.
	Type    string   `json:"type"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Step    float64  `json:"step,omitempty"`
	Options []string `json:"options,omitempty"` // enum
	// Needs is a capability the model must report for this knob to apply
	// ("thinking"). Empty: every model on this protocol.
	Needs string `json:"needs,omitempty"`

	// Filled per model from its description. Default is the model's own
	// value when it reported one; DefaultSource says who said so: "model",
	// "vendor" (the protocol's documented default) or "" (nobody knows).
	Default       any    `json:"default,omitempty"`
	DefaultSource string `json:"default_source,omitempty"`
}

// ModelDescription is what a model said about itself when asked: what it
// can do and how it runs by default. Stored on the provider, read-only;
// nothing here is a user's choice.
type ModelDescription struct {
	Capabilities []string       `json:"capabilities,omitempty"`
	Defaults     map[string]any `json:"defaults,omitempty"`
	// Source is how this was learned ("api/show", "models"); "" when the
	// vendor said nothing.
	Source      string     `json:"source,omitempty"`
	DescribedAt *time.Time `json:"described_at,omitempty"`
}

// Can reports whether the model said it has a capability.
func (d ModelDescription) Can(capability string) bool {
	for _, c := range d.Capabilities {
		if c == capability {
			return true
		}
	}
	return false
}

// ParseModelDescription reads the stored JSON form; unreadable is unknown.
func ParseModelDescription(s string) ModelDescription {
	var d ModelDescription
	if s == "" || s == "{}" {
		return d
	}
	_ = json.Unmarshal([]byte(s), &d)
	return d
}

// JSON is the stored form.
func (d ModelDescription) JSON() string {
	b, err := json.Marshal(d)
	if err != nil {
		return "{}"
	}
	return string(b)
}
