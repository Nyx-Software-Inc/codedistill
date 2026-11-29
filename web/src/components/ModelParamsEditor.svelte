<!-- =============================================================================
  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.

  CodeDistill

  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
  Public License v3.0 (see the LICENSE file) and, separately, a commercial
  license available from Nyx Software, Inc. Use outside the terms of one of those
  licenses is prohibited.

  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
============================================================================= -->

<!--
  The knobs a role sets on its model (docs/design/model-parameters.md),
  drawn from the model's own knob list: what its protocol accepts, filtered
  by what the model said it can do, with the model's own defaults as the
  placeholders. Nothing here is written per knob — a knob a vendor adds is a
  catalogue entry, and this form draws it.

  Blank means the model's default. Only what is set is saved.
-->
<script lang="ts">
  import type { Knob, ModelParams } from '../lib/api';

  let {
    value,
    knobs,
    compact = false,
    disabled = false,
    onchange,
  }: {
    value: ModelParams;
    knobs: Knob[];
    compact?: boolean;
    disabled?: boolean;
    onchange: (p: ModelParams) => void;
  } = $props();

  /** What blank means for this knob, in words. */
  function blankMeans(k: Knob): string {
    if (k.default === undefined || k.default === null) return "the model's default";
    const v = k.type === 'bool' ? (k.default ? 'on' : 'off') : String(k.default);
    return k.default_source === 'model' ? `the model's: ${v}` : `${v} (the vendor's default)`;
  }

  function emit(key: string, v: unknown) {
    const next: ModelParams = { ...value };
    if (v === undefined) delete next[key];
    else next[key] = v;
    onchange(next);
  }

  function setBool(k: Knob, s: string) {
    emit(k.key, s === '' ? undefined : s === 'on');
  }
  function setNumber(k: Knob, s: string) {
    const t = s.trim();
    if (t === '') return emit(k.key, undefined);
    let n = Number(t);
    if (Number.isNaN(n)) return emit(k.key, undefined);
    if (k.min !== undefined) n = Math.max(k.min, n);
    if (k.max !== undefined) n = Math.min(k.max, n);
    if (k.type === 'int') n = Math.round(n);
    emit(k.key, n);
  }
  function setText(k: Knob, s: string) {
    emit(k.key, s.trim() === '' ? undefined : s.trim());
  }
  const boolValue = (k: Knob) => (value[k.key] === undefined ? '' : value[k.key] ? 'on' : 'off');
</script>

<div class="params" class:compact>
  {#if knobs.length === 0}
    <p class="none">This model's protocol takes no settings here.</p>
  {/if}
  {#each knobs as k (k.key)}
    <label title={compact ? k.help : undefined}>
      <span class="k">{k.label}</span>
      {#if k.type === 'bool'}
        <select value={boolValue(k)} {disabled} onchange={(e) => setBool(k, e.currentTarget.value)}>
          <option value="">— {blankMeans(k)} —</option>
          <option value="on">on</option>
          <option value="off">off</option>
        </select>
      {:else if k.type === 'enum'}
        <select value={(value[k.key] as string) ?? ''} {disabled} onchange={(e) => setText(k, e.currentTarget.value)}>
          <option value="">— {blankMeans(k)} —</option>
          {#each k.options ?? [] as o (o)}<option value={o}>{o}</option>{/each}
        </select>
      {:else if k.type === 'text'}
        <input type="text" {disabled} value={(value[k.key] as string) ?? ''} placeholder={blankMeans(k)}
               onchange={(e) => setText(k, e.currentTarget.value)} />
      {:else}
        <input type="number" {disabled} min={k.min} max={k.max} step={k.step || (k.type === 'int' ? 1 : 0.1)}
               value={(value[k.key] as number) ?? ''} placeholder={blankMeans(k)}
               onchange={(e) => setNumber(k, e.currentTarget.value)} />
      {/if}
      {#if !compact && k.help}<span class="hint">{k.help}</span>{/if}
    </label>
  {/each}
</div>

<style>
  .params { display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  .params.compact { grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: 0.4rem 0.6rem; max-width: 44rem; }
  label { display: flex; flex-direction: column; gap: 0.2rem; font-size: 0.8rem; min-width: 0; }
  .compact label { font-size: 0.74rem; }
  .k { color: var(--text-dim); }
  select, input {
    width: 100%; box-sizing: border-box;
    background: var(--p-1e1e1e); color: var(--text);
    border: 1px solid var(--p-3a3a3a); border-radius: 4px;
    padding: 0.3rem 0.45rem; font-size: 0.82rem;
  }
  .compact select, .compact input { padding: 0.2rem 0.35rem; font-size: 0.76rem; }
  input::placeholder { color: var(--p-666666); }
  .hint { font-size: 0.72rem; color: var(--text-dim); }
  .none { margin: 0; font-size: 0.76rem; color: var(--text-dim); grid-column: 1 / -1; }
  @media (max-width: 640px) { .params { grid-template-columns: 1fr; } }
</style>
