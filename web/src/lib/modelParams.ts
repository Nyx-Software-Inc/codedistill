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

// The knobs a role set on its model (docs/design/model-parameters.md), as the
// UI reads them. Mirrors domain.ModelParams: a map by knob key; empty is the
// model's own defaults.

import type { Knob, ModelParams } from './api';

/** Nothing set. */
export const isZero = (p?: ModelParams | null): boolean => !p || Object.keys(p).length === 0;

/** "thinking off · temperature 0.2 · top_p 0.9", or "" for nothing set.
 *  Labels come from the knobs when given, so a card reads as the form does. */
export function summary(p?: ModelParams | null, knobs?: Knob[]): string {
  if (!p) return '';
  const label = (k: string) => knobs?.find((x) => x.key === k)?.label.toLowerCase() ?? k;
  return Object.keys(p).sort().map((k) => {
    const v = p[k];
    if (k === 'think' && typeof v === 'boolean') return v ? 'thinking on' : 'thinking off';
    if (typeof v === 'boolean') return `${label(k)} ${v ? 'on' : 'off'}`;
    return `${label(k)} ${String(v)}`;
  }).join(' · ');
}

/** What the model said it runs at, for a card: "temperature 0.6 · top_p 0.95". */
export function defaultsSummary(d?: Record<string, unknown> | null): string {
  if (!d) return '';
  return Object.keys(d).sort().map((k) => `${k} ${String(d[k])}`).join(' · ');
}
