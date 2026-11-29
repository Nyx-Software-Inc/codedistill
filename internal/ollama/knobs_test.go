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
	"testing"

	"codedistill/internal/domain"
)

// The knobs a model is offered are the protocol's, filtered by what the model
// said it can do, with the model's own defaults — never a default invented
// for it (docs/design/model-parameters.md).
func TestKnobsForFollowTheModelsDescription(t *testing.T) {
	thinker := domain.ModelDescription{Capabilities: []string{"completion", "tools", "thinking"},
		Defaults: map[string]any{"temperature": 0.6, "top_p": 0.95}}
	plain := domain.ModelDescription{Capabilities: []string{"completion", "tools"}}

	has := func(ks []domain.Knob, key string) *domain.Knob {
		for i := range ks {
			if ks[i].Key == key {
				return &ks[i]
			}
		}
		return nil
	}
	ks := KnobsFor(ProtocolOllama, thinker)
	if has(ks, "think") == nil {
		t.Error("a model that reports thinking was not offered the knob")
	}
	if k := has(ks, "temperature"); k == nil || k.Default != 0.6 || k.DefaultSource != "model" {
		t.Errorf("temperature default = %+v; want the model's 0.6", k)
	}
	if k := has(ks, "repeat_penalty"); k == nil || k.DefaultSource != "vendor" {
		t.Errorf("a default the model did not state must be labelled the vendor's: %+v", k)
	}
	if k := has(ks, "seed"); k == nil || k.Default != nil {
		t.Errorf("a default nobody stated must stay empty: %+v", k)
	}
	if has(KnobsFor(ProtocolOllama, plain), "think") != nil {
		t.Error("a model that did not report thinking was offered the knob")
	}
	if has(KnobsFor(ProtocolOllama, domain.ModelDescription{}), "think") != nil {
		t.Error("a model that said nothing was offered thinking")
	}
	// Every protocol has a catalogue, and each knob a type the form can draw.
	for _, p := range []Protocol{ProtocolOllama, ProtocolOpenAI, ProtocolAnthropic, ProtocolGemini, ProtocolBedrock, ProtocolAzure} {
		for _, k := range Catalogue(p) {
			switch k.Type {
			case "bool", "number", "int", "enum", "text":
			default:
				t.Errorf("%s/%s: type %q", p, k.Key, k.Type)
			}
		}
	}
}

func TestValidateParamsSpeaksTheUsersLanguage(t *testing.T) {
	thinker := domain.ModelDescription{Capabilities: []string{"thinking"}}
	plain := domain.ModelDescription{}
	cases := []struct {
		name   string
		d      domain.ModelDescription
		params domain.ModelParams
		wantOK bool
	}{
		{"fine", thinker, domain.ModelParams{"think": false, "temperature": 0.2, "top_k": 20.0}, true},
		{"nothing", plain, nil, true},
		{"think on a model that did not report it", plain, domain.ModelParams{"think": true}, false},
		{"unknown key", plain, domain.ModelParams{"frobnicate": 1}, false},
		{"context window as a knob", plain, domain.ModelParams{"num_ctx": 4096}, false},
		{"too hot", plain, domain.ModelParams{"temperature": 3.0}, false},
		{"fractional whole number", plain, domain.ModelParams{"top_k": 2.5}, false},
		{"think as text", thinker, domain.ModelParams{"think": "yes"}, false},
	}
	for _, c := range cases {
		msg := ValidateParams(ProtocolOllama, c.d, c.params)
		if (msg == "") != c.wantOK {
			t.Errorf("%s: %q", c.name, msg)
		}
	}
	if ValidateParams(ProtocolAnthropic, thinker, domain.ModelParams{"thinking_budget": 8192.0}) != "" {
		t.Error("Anthropic's budget knob refused")
	}
	if ValidateParams(ProtocolBedrock, plain, domain.ModelParams{"think": true}) == "" {
		t.Error("Bedrock has no thinking wire here and accepted the knob")
	}
}

// Moved to a model that does not take a knob, the knob is dropped and named;
// what the new model does take stays.
func TestPruneParamsFollowsTheNewModel(t *testing.T) {
	set := domain.ModelParams{"think": false, "temperature": 0.2, "repeat_penalty": 1.1}
	kept, dropped := PruneParams(ProtocolAnthropic, domain.ModelDescription{}, set)
	if len(kept) != 1 || kept["temperature"] != 0.2 {
		t.Errorf("kept = %v", kept)
	}
	if len(dropped) != 2 || dropped[0] != "repeat_penalty" || dropped[1] != "think" {
		t.Errorf("dropped = %v", dropped)
	}
	thinker := domain.ModelDescription{Capabilities: []string{"thinking"}}
	if kept, dropped := PruneParams(ProtocolOllama, thinker, set); len(kept) != 3 || dropped != nil {
		t.Errorf("same kind of model: kept %v dropped %v", kept, dropped)
	}
	if kept, dropped := PruneParams(ProtocolOllama, thinker, nil); kept != nil || dropped != nil {
		t.Error("nothing set stays nothing")
	}
}
