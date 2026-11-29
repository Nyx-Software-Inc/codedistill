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

import { describe, expect, it } from 'vitest';
import { defaultsSummary, isZero, summary } from './modelParams';

describe('model knobs', () => {
  it('summarises as the server does, with knob labels when it has them', () => {
    expect(summary({ think: false, temperature: 0.2, top_p: 0.9 })).toBe('temperature 0.2 · thinking off · top_p 0.9');
    expect(summary({ top_p: 0.9 }, [{ key: 'top_p', label: 'Top p', type: 'number' }])).toBe('top p 0.9');
    expect(summary({})).toBe('');
    expect(isZero({})).toBe(true);
    expect(isZero({ think: false })).toBe(false);
  });
  it('shows what the model said it runs at', () => {
    expect(defaultsSummary({ top_p: 0.95, temperature: 0.6 })).toBe('temperature 0.6 · top_p 0.95');
    expect(defaultsSummary(undefined)).toBe('');
  });
});
