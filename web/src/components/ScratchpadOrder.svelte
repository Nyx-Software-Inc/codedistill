<!-- =============================================================================
  Copyright (c) 2026 Nyx Software, Inc.  All rights reserved.

  CodeDistill

  Property of Nyx Software, Inc., provided under a dual license: the GNU Affero General
  Public License v3.0 (see the LICENSE file) and, separately, a commercial
  license available from Nyx Software, Inc. Use outside the terms of one of those
  licenses is prohibited.

  SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Nyx-Commercial
============================================================================= -->

<script lang="ts">
  // The order one person sees a project's scratchpads in, in every list of
  // them: oldest first, alphabetical, or their own arrangement. It is theirs
  // alone and saved as they change it (the server applies it:
  // internal/api/scratchpad_order.go). Shown in project settings, and from
  // the scratchpad picker's "Arrange…" link.
  import * as api from '../lib/api';
  import { LOCAL_USER } from '../lib/userSettings';

  type Mode = 'oldest' | 'alpha' | 'manual';
  type Pad = { id: string; name: string };
  type Props = { projectId: string };
  let { projectId }: Props = $props();

  const KEY_PREFIX = 'ui.scratchpad_order.';
  const MODES: { id: Mode; label: string; hint: string }[] = [
    { id: 'oldest', label: 'Oldest first', hint: 'In the order they were created.' },
    { id: 'alpha', label: 'Alphabetical', hint: 'By name, and it stays that way as scratchpads are added and renamed.' },
    { id: 'manual', label: 'My order', hint: 'Arranged by you. A new scratchpad goes at the end.' },
  ];

  let mode = $state<Mode>('oldest');
  /** The arrangement kept for "My order", also while another order is in use. */
  let manual = $state<string[]>([]);
  let pads = $state<Pad[]>([]);
  let loading = $state(true);
  let error = $state('');
  let dragging = $state<string | null>(null);
  let over = $state<string | null>(null);

  async function load(pid: string) {
    loading = true;
    error = '';
    try {
      const [st, list] = await Promise.all([
        api.getUserSetting(LOCAL_USER, KEY_PREFIX + pid).catch(() => undefined),
        api.listScratchpads(pid),
      ]);
      const v = (st?.value ?? {}) as { mode?: string; manual?: unknown };
      mode = v.mode === 'alpha' || v.mode === 'manual' ? v.mode : 'oldest';
      manual = Array.isArray(v.manual) ? v.manual.filter((x): x is string => typeof x === 'string') : [];
      pads = list;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }
  $effect(() => { if (projectId) void load(projectId); });

  async function save() {
    error = '';
    try {
      await api.setUserSetting(LOCAL_USER, KEY_PREFIX + projectId, { mode, manual });
      // The list as the server now orders it: the one place the rules live.
      pads = await api.listScratchpads(projectId);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  function choose(m: Mode) {
    if (m === mode) return;
    // The first time, "My order" starts from the order on screen, so sorting
    // A–Z and then adjusting is two steps and not a rebuild from nothing.
    if (m === 'manual' && manual.length === 0) manual = pads.map((p) => p.id);
    mode = m;
    void save();
  }

  function place(id: string, to: number) {
    const ids = pads.map((p) => p.id);
    const from = ids.indexOf(id);
    if (from < 0 || to < 0 || to >= ids.length || from === to) return;
    ids.splice(to, 0, ...ids.splice(from, 1));
    manual = ids;
    pads = ids.map((x) => pads.find((p) => p.id === x)!);
    void save();
  }
  const step = (id: string, by: number) => place(id, pads.findIndex((p) => p.id === id) + by);

  function drop(target: string) {
    if (dragging && dragging !== target) place(dragging, pads.findIndex((p) => p.id === target));
    dragging = null;
    over = null;
  }
</script>

<div class="order">
  <p class="hint">Only you see this order. It applies to every list of this project's scratchpads, and is saved as you change it.</p>
  <div class="modes" role="radiogroup" aria-label="Scratchpad order">
    {#each MODES as m (m.id)}
      <label class="mode" class:on={mode === m.id}>
        <input type="radio" name="scratchpad-order" checked={mode === m.id} onchange={() => choose(m.id)} disabled={loading} />
        <span><span class="mode-name">{m.label}</span><span class="mode-hint">{m.hint}</span></span>
      </label>
    {/each}
  </div>

  {#if error}<p class="err" role="alert">{error}</p>{/if}

  {#if loading}
    <p class="hint">Loading…</p>
  {:else if pads.length === 0}
    <p class="hint">This project has no scratchpads yet.</p>
  {:else}
    <ol class="pads" class:arranging={mode === 'manual'} aria-label={mode === 'manual' ? 'Your order: drag a scratchpad, or use its arrows' : 'The order you will see'}>
      {#each pads as p, i (p.id)}
        <li
          class:dragging={dragging === p.id}
          class:over={over === p.id && dragging !== p.id}
          draggable={mode === 'manual'}
          ondragstart={(e) => { dragging = p.id; e.dataTransfer?.setData('text/plain', p.id); if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'; }}
          ondragover={(e) => { if (dragging) { e.preventDefault(); over = p.id; } }}
          ondragleave={() => { if (over === p.id) over = null; }}
          ondrop={(e) => { e.preventDefault(); drop(p.id); }}
          ondragend={() => { dragging = null; over = null; }}
        >
          {#if mode === 'manual'}<span class="grip" aria-hidden="true">⋮⋮</span>{:else}<span class="num">{i + 1}</span>{/if}
          <span class="pad-name">{p.name}</span>
          {#if mode === 'manual'}
            <span class="arrows">
              <button type="button" onclick={() => step(p.id, -1)} disabled={i === 0} aria-label={`Move ${p.name} up`} title="Move up">↑</button>
              <button type="button" onclick={() => step(p.id, 1)} disabled={i === pads.length - 1} aria-label={`Move ${p.name} down`} title="Move down">↓</button>
            </span>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
</div>

<style>
  .order { display: flex; flex-direction: column; gap: 12px; }
  .hint { margin: 0; font-size: 12px; color: var(--p-888888); line-height: 1.45; }
  .err { margin: 0; font-size: 12px; color: var(--p-ff8a80, #ff8a80); }
  .modes { display: flex; flex-direction: column; gap: 6px; }
  .mode {
    display: flex; align-items: flex-start; gap: 8px; padding: 7px 9px; cursor: pointer;
    border: 1px solid var(--p-262626); border-radius: 4px;
  }
  .mode.on { border-color: var(--p-2d5578); background: var(--p-1e3a52, #1e3a52); }
  .mode input { margin-top: 2px; }
  .mode-name { display: block; font-size: 13px; color: var(--p-dddddd); }
  .mode-hint { display: block; font-size: 11.5px; color: var(--p-888888); margin-top: 1px; }
  .pads { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 3px; }
  .pads li {
    display: flex; align-items: center; gap: 8px; padding: 5px 8px; font-size: 13px; color: var(--p-aaaaaa);
    border: 1px solid transparent; border-radius: 3px;
  }
  .pads.arranging li { border-color: var(--p-262626); color: var(--p-dddddd); cursor: grab; background: var(--p-141414, #141414); }
  .pads li.dragging { opacity: 0.45; }
  .pads li.over { border-color: var(--p-99ccff); }
  .grip { color: var(--p-666666); font-size: 11px; letter-spacing: -2px; }
  .num { color: var(--p-666666); font-size: 11px; min-width: 1.2em; text-align: right; }
  .pad-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .arrows { display: flex; gap: 3px; }
  .arrows button {
    width: 22px; height: 20px; padding: 0; font-size: 12px; line-height: 1; cursor: pointer;
    background: transparent; color: var(--p-99ccff); border: 1px solid var(--p-333333); border-radius: 3px;
  }
  .arrows button:hover:not(:disabled) { background: var(--p-1e3a52); border-color: var(--p-2d5578); }
  .arrows button:disabled { opacity: 0.3; cursor: default; }
</style>
