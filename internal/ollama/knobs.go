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

package ollama

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"codedistill/internal/domain"
)

// The knob catalogue (docs/design/model-parameters.md): what each protocol's
// wire accepts, as data. No vendor serves its request schema, so this is the
// one piece that has to be known here; everything else about a knob — whether
// it applies to this model, what its default is — comes from the model's own
// description. The chat adapters in chat.go put each key on its wire.

func f(v float64) *float64 { return &v }

var (
	tempKnob = domain.Knob{Key: "temperature", Label: "Temperature", Type: "number", Min: f(0), Max: f(2), Step: 0.1,
		Help: "0 answers the same way every time, which is what verification wants; higher is more varied."}
	topPKnob = domain.Knob{Key: "top_p", Label: "Top p", Type: "number", Min: f(0), Max: f(1), Step: 0.05,
		Help: "Sample from the smallest set of tokens whose probabilities add up to this."}
	topKKnob = domain.Knob{Key: "top_k", Label: "Top k", Type: "int", Min: f(0), Max: f(500), Step: 1,
		Help: "Sample from this many most likely tokens."}
	thinkKnob = domain.Knob{Key: domain.KnobThink, Label: "Thinking", Type: "bool", Needs: "thinking",
		Help: "Reason before each answer. On an agent loop of many short tool turns, off is several times faster; on is better where judgment is the whole job."}
	seedKnob = domain.Knob{Key: "seed", Label: "Seed", Type: "int", Min: f(0), Step: 1,
		Help: "The same seed and temperature 0 reproduce an answer exactly."}
)

// Catalogue is what a protocol's wire accepts, in the order a form shows it.
func Catalogue(p Protocol) []domain.Knob {
	switch p {
	case ProtocolOllama:
		return []domain.Knob{thinkKnob, tempKnob, topPKnob, topKKnob,
			{Key: "num_predict", Label: "Answer cap", Type: "int", Min: f(1), Step: 256, Help: "Tokens per answer. Blank: the agent's default."},
			{Key: "repeat_penalty", Label: "Repeat penalty", Type: "number", Min: f(0), Max: f(2), Step: 0.05, Help: "Above 1 discourages repeating; 1 is off."},
			{Key: "min_p", Label: "Min p", Type: "number", Min: f(0), Max: f(1), Step: 0.01, Help: "Drop tokens less likely than this fraction of the most likely one."},
			{Key: "presence_penalty", Label: "Presence penalty", Type: "number", Min: f(-2), Max: f(2), Step: 0.1},
			{Key: "frequency_penalty", Label: "Frequency penalty", Type: "number", Min: f(-2), Max: f(2), Step: 0.1},
			seedKnob,
			{Key: "num_keep", Label: "Keep tokens", Type: "int", Min: f(0), Step: 1, Help: "Tokens at the start of the prompt kept when the context fills."},
		}
	case ProtocolOpenAI, ProtocolAzure:
		return []domain.Knob{
			{Key: domain.KnobThink, Label: "Thinking", Type: "bool", Needs: "thinking",
				Help: "Sent as reasoning effort: on is high, off is low. Only a reasoning model does anything with it."},
			tempKnob, topPKnob,
			{Key: "max_tokens", Label: "Answer cap", Type: "int", Min: f(1), Step: 256, Help: "Tokens per answer. Some servers refuse the field; blank sends nothing."},
			{Key: "presence_penalty", Label: "Presence penalty", Type: "number", Min: f(-2), Max: f(2), Step: 0.1},
			{Key: "frequency_penalty", Label: "Frequency penalty", Type: "number", Min: f(-2), Max: f(2), Step: 0.1},
			seedKnob,
		}
	case ProtocolAnthropic:
		return []domain.Knob{
			{Key: domain.KnobThink, Label: "Thinking", Type: "bool", Needs: "thinking",
				Help: "Extended thinking, with the budget below. Temperature is fixed at 1 while it is on."},
			{Key: "thinking_budget", Label: "Thinking budget", Type: "int", Min: f(1024), Step: 1024, Needs: "thinking",
				Help: "Tokens the model may spend reasoning per answer. Default 4,096 when thinking is on."},
			{Key: "temperature", Label: "Temperature", Type: "number", Min: f(0), Max: f(1), Step: 0.1, Help: tempKnob.Help},
			topPKnob, topKKnob,
		}
	case ProtocolGemini:
		return []domain.Knob{
			{Key: domain.KnobThink, Label: "Thinking", Type: "bool", Needs: "thinking",
				Help: "Sent as a thinking budget: off is 0, on is the budget below or the model's dynamic default."},
			{Key: "thinking_budget", Label: "Thinking budget", Type: "int", Min: f(0), Step: 1024, Needs: "thinking",
				Help: "Tokens the model may spend reasoning per answer; blank lets the model decide."},
			tempKnob, topPKnob, topKKnob,
			seedKnob,
		}
	case ProtocolBedrock:
		return []domain.Knob{tempKnob, topPKnob}
	}
	return nil
}

// KnobsFor is the catalogue for one model: the protocol's knobs that the
// model's description allows, with the model's own defaults filled in. A
// model that reported nothing gets the protocol's knobs with no defaults
// claimed, and Needs-gated knobs left out — a knob nobody can vouch for is
// not offered.
func KnobsFor(p Protocol, d domain.ModelDescription) []domain.Knob {
	var out []domain.Knob
	for _, k := range Catalogue(p) {
		if k.Needs != "" && !d.Can(k.Needs) {
			continue
		}
		if v, ok := d.Defaults[k.Key]; ok {
			k.Default, k.DefaultSource = v, "model"
		} else if v, ok := vendorDefault(p, k.Key); ok {
			k.Default, k.DefaultSource = v, "vendor"
		}
		out = append(out, k)
	}
	return out
}

// vendorDefault is a protocol's documented default, where one is documented.
// Labelled as the vendor's, never shown as a fact the model stated.
func vendorDefault(p Protocol, key string) (any, bool) {
	switch p {
	case ProtocolOllama:
		switch key {
		case "temperature":
			return 0.8, true
		case "top_p":
			return 0.9, true
		case "top_k":
			return 40, true
		case "repeat_penalty":
			return 1.1, true
		}
	case ProtocolAnthropic:
		switch key {
		case "temperature":
			return 1.0, true
		case "thinking_budget":
			return 4096, true
		}
	case ProtocolOpenAI, ProtocolAzure:
		switch key {
		case "temperature":
			return 1.0, true
		case "top_p":
			return 1.0, true
		}
	}
	return nil, false
}

// ValidateParams checks a role's knobs against what this model takes: every
// key must be a knob the model offers, of the right type and in range.
// Returns what is wrong, or "".
func ValidateParams(p Protocol, d domain.ModelDescription, params domain.ModelParams) string {
	if len(params) == 0 {
		return ""
	}
	byKey := map[string]domain.Knob{}
	for _, k := range KnobsFor(p, d) {
		byKey[k.Key] = k
	}
	for key, v := range params {
		k, ok := byKey[key]
		if !ok {
			if key == "num_ctx" || key == "context_tokens" {
				return "set the context window on the model instead of a knob"
			}
			for _, c := range Catalogue(p) {
				if c.Key == key && c.Needs != "" {
					return fmt.Sprintf("this model did not report %s, so %q does nothing on it", c.Needs, key)
				}
			}
			return fmt.Sprintf("%q is not a setting the %s protocol takes", key, p)
		}
		switch k.Type {
		case "bool":
			if _, ok := v.(bool); !ok {
				return fmt.Sprintf("%s must be on or off", k.Label)
			}
		case "number", "int":
			n, ok := asNumber(v)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
				return fmt.Sprintf("%s must be a number", k.Label)
			}
			if k.Type == "int" && n != math.Trunc(n) {
				return fmt.Sprintf("%s must be a whole number", k.Label)
			}
			if k.Min != nil && n < *k.Min {
				return fmt.Sprintf("%s cannot be below %g", k.Label, *k.Min)
			}
			if k.Max != nil && n > *k.Max {
				return fmt.Sprintf("%s cannot be above %g", k.Label, *k.Max)
			}
		case "enum":
			s, _ := v.(string)
			found := false
			for _, o := range k.Options {
				found = found || o == s
			}
			if !found {
				return fmt.Sprintf("%s must be one of %s", k.Label, strings.Join(k.Options, ", "))
			}
		}
	}
	return ""
}

// PruneParams keeps the knobs this model offers and drops the rest, in key
// order. A role's knobs were set against one model; moved to another, a
// knob the new model does not take would sit on the binding doing nothing
// and be shown as if it did (thinking off, on a Claude model that was never
// asked). The caller tells the user what was dropped.
func PruneParams(p Protocol, d domain.ModelDescription, params domain.ModelParams) (kept domain.ModelParams, dropped []string) {
	if len(params) == 0 {
		return nil, nil
	}
	offered := map[string]bool{}
	for _, k := range KnobsFor(p, d) {
		offered[k.Key] = true
	}
	for key, v := range params {
		if offered[key] {
			if kept == nil {
				kept = domain.ModelParams{}
			}
			kept[key] = v
		} else {
			dropped = append(dropped, key)
		}
	}
	sort.Strings(dropped)
	return kept, dropped
}

func asNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	}
	return 0, false
}

// knobNumber reads a numeric knob a role set, or ok=false.
func (c *Client) knobNumber(key string) (float64, bool) {
	v, ok := c.params[key]
	if !ok {
		return 0, false
	}
	return asNumber(v)
}

// knobBool reads a boolean knob a role set, or ok=false.
func (c *Client) knobBool(key string) (bool, bool) {
	v, ok := c.params[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}
