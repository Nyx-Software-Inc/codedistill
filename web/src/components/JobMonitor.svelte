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
  import { onMount, onDestroy } from 'svelte';
  import * as api from '../lib/api';
  import type { Job, JobDetail, JobPriority, Workflow } from '../lib/api';
  import { can, myId } from '../lib/session.svelte';
  import FixJobCard from './FixJobCard.svelte';
  import JobAnalytics from './JobAnalytics.svelte';

  // The job monitor.
  //
  // The question this exists to answer is "should I be worried?" — not "what
  // happened", which is history. At minute 25 of a 40-minute decomposition you
  // want to know whether this is normal or stuck, and everything here is
  // arranged around that.
  //
  // Which is why the typical-run comparison is not decoration: "12 minutes"
  // carries no verdict until you know the usual run is 34. It is the one
  // number that turns a progress bar into something actionable.

  type Props = {
    projectId: string;
    /** Opens the submission dialog. Starting a job belongs next to the list of
     *  running ones — that is where someone is standing when they want another. */
    onNewJob?: () => void;
    /** Bumped by the submitter. A new run should appear at once rather than
     *  after the next poll — several seconds of nothing reads as a failure. */
    reloadKey?: number;
    /** Open the review for a finished decompose. A run whose proposals have
     *  nowhere to be accepted is a job that did not finish. */
    onReview?: (jobId: string) => void;
    /** Open a work item from a run that worked on it (Fix scanner findings). */
    onOpenItem?: (ownerType: string, ownerId: string) => void;
  };
  let { projectId, onNewJob, reloadKey = 0, onReview, onOpenItem }: Props = $props();

  type Tab = 'running' | 'history';
  let tab = $state<Tab>('running');

  let jobs = $state<Job[]>([]);
  let workflows = $state<Workflow[]>([]);
  let detail = $state<JobDetail | null>(null);
  let openJob = $state<string | null>(null);
  let error = $state('');
  let loaded = $state(false);
  /** What happened when someone acted on a job, shown on that job's card
   *  and gone after a few seconds: with several jobs, a message at the top of
   *  the pane would not say which one it meant, and it stayed. */
  let notes = $state<Record<string, { text: string; bad?: boolean }>>({});
  const NOTE_MS = 6000;
  const noteTimers: Record<string, ReturnType<typeof setTimeout>> = {};
  function noteOn(jobId: string, text: string, bad = false) {
    clearTimeout(noteTimers[jobId]);
    notes = { ...notes, [jobId]: { text, bad } };
    noteTimers[jobId] = setTimeout(() => {
      const { [jobId]: _gone, ...rest } = notes;
      notes = rest;
    }, NOTE_MS);
  }

  // Poll rather than stream. A job changes phase every few minutes, so a
  // five-second poll is indistinguishable from live and needs no connection to
  // keep alive across a laptop sleeping — which this product has learned about
  // the hard way.
  let timer: ReturnType<typeof setInterval> | null = null;
  // The countdown on a job waiting for a usage limit to reset.
  let nowMs = $state(Date.now());
  let clockTimer: ReturnType<typeof setInterval> | null = null;
  const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  function until(iso: string): string {
    const s = Math.round((new Date(iso).getTime() - nowMs) / 1000);
    if (s <= 0) return '';
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60);
    if (h > 0) return `${h}h ${m}m`;
    return m > 0 ? `${m}m ${s % 60}s` : `${s}s`;
  }

  // Waiting jobs belong with the running ones, after them, in line order: they
  // are what the machine does next (docs/design/job-queue.md).
  const live = (j: Job) => j.status === 'running' || j.status === 'paused' || j.status === 'queued';
  const running = $derived([
    ...jobs.filter((j) => j.status === 'running' || j.status === 'paused'),
    ...jobs.filter((j) => j.status === 'queued').sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  ]);
  const finished = $derived(jobs.filter((j) => !live(j)));
  const waitingCount = $derived(running.filter((j) => j.status === 'queued').length);
  const busyCount = $derived(running.length - waitingCount);
  const shown = $derived(tab === 'running' ? running : finished);

  async function load() {
    try {
      // Workflows come along for the NAME: a run's type is an id, and
      // "decompose" on a card is worse than "Decompose a document".
      const [js, wfs] = await Promise.all([
        api.listJobs(projectId, undefined, 100),
        api.listWorkflows(),
      ]);
      jobs = js ?? [];
      workflows = wfs ?? [];
      error = '';
      if (openJob) detail = await api.getJob(openJob);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loaded = true;
    }
  }

  onMount(() => {
    load();
    timer = setInterval(load, 5000);
    clockTimer = setInterval(() => (nowMs = Date.now()), 1000);
  });

  // A submission reloads at once rather than waiting for the next poll: several
  // seconds of nothing happening after pressing Start reads as a failure.
  let lastKey = 0;
  $effect(() => {
    if (reloadKey !== lastKey) {
      lastKey = reloadKey;
      tab = 'running';
      void load();
    }
  });
  onDestroy(() => {
    if (timer) clearInterval(timer);
    if (clockTimer) clearInterval(clockTimer);
  });

  async function open(id: string) {
    openJob = openJob === id ? null : id;
    detail = null;
    if (openJob) {
      try {
        detail = await api.getJob(openJob);
      } catch (e) {
        error = e instanceof Error ? e.message : String(e);
      }
    }
  }

  async function act(kind: 'pause' | 'cancel' | 'resume', j: Job) {
    try {
      if (kind === 'resume') {
        const p = await api.resumeJob(j.id);
        noteOn(j.id, p.starts_now ? 'Resuming where it stopped.' : `Back in line to resume, ${ordinal(p.position)}.`);
        tab = 'running';
      } else if (kind === 'pause') {
        const r = await api.pauseJob(j.id);
        // Say what actually happens. A model call is atomic, so the stop lands
        // at the next checkpoint and the button must not imply otherwise.
        if (r.note) noteOn(j.id, r.note);
      } else {
        await api.cancelJob(j.id);
      }
      await load();
    } catch (e) {
      noteOn(j.id, e instanceof Error ? e.message : String(e), true);
    }
  }

  async function reprioritise(j: Job, p: JobPriority) {
    try {
      await api.setJobPriority(j.id, p);
      await load();
    } catch (e) {
      noteOn(j.id, e instanceof Error ? e.message : String(e), true);
    }
  }

  /** Whether this person may pause, resume, cancel or reprioritise a job:
   *  their own with "manage their own jobs", anyone's with "manage
   *  everyone's jobs". The server decides regardless. */
  function mayControl(j: Job): boolean {
    return can('manage_all_jobs') || ((j.created_by ?? '') === myId() && can('manage_own_jobs'));
  }

  function ordinal(n: number): string {
    const s = ['th', 'st', 'nd', 'rd'];
    const v = n % 100;
    return n + (s[(v - 20) % 10] || s[v] || s[0]);
  }

  function workflowOf(j: Job): Workflow | undefined {
    return workflows.find((w) => w.id === j.type);
  }

  function dur(sec: number): string {
    if (sec < 60) return `${sec}s`;
    const m = Math.floor(sec / 60);
    if (m < 60) return `${m}m`;
    return `${Math.floor(m / 60)}h ${m % 60}m`;
  }

  /** The verdict, not the number. Elapsed alone says nothing; elapsed against
   *  the usual says whether to worry. */
  function pace(j: Job, medianSec: number): { label: string; cls: string } | null {
    if (!medianSec || j.status !== 'running') return null;
    const r = j.elapsed_seconds / medianSec;
    if (r < 1.2) return { label: `typical: ${dur(medianSec)}`, cls: 'ok' };
    if (r < 2) return { label: `slower than usual (${dur(medianSec)})`, cls: 'warn' };
    return { label: `far over the usual ${dur(medianSec)}`, cls: 'bad' };
  }

  function medianFor(j: Job): number {
    // The whole-run norm is the sum of its phases' medians: each phase is
    // measured separately, so a run's expected cost is their total.
    if (!detail || detail.job.id !== j.id) return 0;
    return detail.norms.reduce((n, x) => n + x.median_sec, 0);
  }

  /** Today shows a clock; anything older shows a date. The whole point is that
   *  a run from last week must not look like one from five minutes ago. */
  function startedLabel(j: Job): string {
    const d = new Date(j.started_at);
    if (Number.isNaN(d.getTime())) return '';
    const now = new Date();
    const time = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
    if (d.toDateString() === now.toDateString()) return `today ${time}`;
    const yesterday = new Date(now);
    yesterday.setDate(now.getDate() - 1);
    if (d.toDateString() === yesterday.toDateString()) return `yesterday ${time}`;
    return `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })} ${time}`;
  }

  const STATUS_LABEL: Record<string, string> = {
    queued: 'waiting', running: 'running', paused: 'paused', succeeded: 'succeeded',
    failed: 'failed', cancelled: 'cancelled', interrupted: 'interrupted',
  };
</script>

<div class="monitor">
  <!-- No <h2> and no close button: this renders inside a PaneFrame whose tab
       strip already says "Jobs" and already carries the ×. Two titles and two
       close buttons stacked is what made the pane chrome unreadable. -->
  <header>
    <nav class="tabs">
      <button class:active={tab === 'running'} onclick={() => (tab = 'running')}>
        Running{busyCount ? ` (${busyCount})` : ''}{waitingCount ? ` · ${waitingCount} waiting` : ''}
      </button>
      <button class:active={tab === 'history'} onclick={() => (tab = 'history')}>History</button>
    </nav>
    <span class="spacer"></span>
    {#if onNewJob}
      <button class="newjob" onclick={onNewJob} title="Start a job">+ New</button>
    {/if}
  </header>

  <!-- How full the job slots are, the tokens used and the machine: shared by
       every project, so it shows on both tabs. -->
  <JobAnalytics />
  {#if error}<p class="err" role="alert">{error}</p>{/if}

  <!-- ── Runs ─────────────────────────────────────────────────────────── -->
  {#if !loaded}
    <p class="muted">Loading…</p>
  {:else if shown.length === 0}
    <p class="muted">
      {tab === 'running' ? 'Nothing running.' : 'No runs yet.'}
    </p>
  {:else}
    {#each shown as j (j.id)}
      {@const wf = workflowOf(j)}
      {@const p = pace(j, medianFor(j))}
      <div class="job" class:open={openJob === j.id}>
        <!-- One card per run, with a visible edge. A flat list of rows made two
             runs nine days apart read as one job duplicated. -->
        <button class="jobrow" onclick={() => open(j.id)}>
          <span class="chev">{openJob === j.id ? '▾' : '▸'}</span>
          <span class="scope" title={j.scope_label || j.scope_id || j.type}>
            {j.scope_label || j.scope_id || j.type}
          </span>
          <span class="st {j.status}">{STATUS_LABEL[j.status] ?? j.status}</span>
        </button>

        <!-- WHEN. Absent, a run from last week is indistinguishable from a
             duplicate of today's — which is exactly how one got reported as a
             phantom second job. -->
        <div class="when">
          <span title={j.started_at}>{startedLabel(j)}</span>
          <span class="sep">·</span>
          {#if j.status === 'queued'}
            <span>waiting {dur(j.elapsed_seconds)}</span>
            {#if j.position}<span class="sep">·</span><span class="place">{ordinal(j.position)} in line</span>{/if}
          {:else}
            <span>{j.status === 'running' ? `${dur(j.elapsed_seconds)} so far` : `took ${dur(j.elapsed_seconds)}`}</span>
          {/if}
          {#if j.eta_seconds > 0}<span class="sep">·</span><span>ETA {dur(j.eta_seconds)}</span>{/if}
          {#if j.status === 'running' && j.percent >= 0}
            <span class="sep">·</span><span>{j.done}/{j.total}{j.phase ? ` ${j.phase}` : ''}</span>
          {:else if j.status === 'running' && j.phase}
            <span class="sep">·</span><span>{j.phase}</span>
          {/if}
        </div>
        {#if j.status === 'queued' && j.paused_by === 'queue'}
          <div class="why">Paused to make room for an Immediate job; resumes where it stopped when a slot frees.</div>
        {:else if j.status === 'queued' && j.paused_by === 'restart'}
          <div class="why">Stopped by a restart; resumes where it stopped when a slot frees.</div>
        {/if}

        <!-- WHAT IT PRODUCED. A decompose that "succeeded" has not finished
             doing anything useful until someone has judged what it found. -->
        {#if j.proposals}
          <div class="yield">
            <strong>{j.proposals}</strong> proposal{j.proposals === 1 ? '' : 's'}
            {#if j.awaiting_review}
              <span class="awaiting">{j.awaiting_review} awaiting your review</span>
            {:else}
              <span class="muted">all reviewed</span>
            {/if}
          </div>
        {/if}

        <div class="meta">
          {#if j.provider_name}
            <span class="who">{j.worker_type} → {j.provider_name}</span>
            {#if j.provider_local === false}
              <span class="tag remote">off this machine</span>
            {/if}
          {:else if j.model}
            <span class="who">{j.model}</span>
          {/if}
          {#if p}<span class="pace {p.cls}">{p.label}</span>{/if}
          {#if j.tokens_in > 0}
            <span>{(j.tokens_in / 1000).toFixed(0)}k in / {(j.tokens_out / 1000).toFixed(0)}k out</span>
          {/if}
        </div>

        <div class="acts">
          {#if j.awaiting_review && onReview}
            <button class="btn primary" onclick={() => onReview(j.id)}>Review {j.awaiting_review}</button>
          {:else if j.status === 'succeeded' && j.type === 'decompose' && onReview}
            <button class="btn" onclick={() => onReview(j.id)}>See proposals</button>
          {/if}
          {#if !mayControl(j) && (j.status === 'queued' || j.status === 'running' || j.status === 'paused')}
            <span class="prio">Started by someone else</span>
          {:else if j.status === 'queued' && wf?.fixed_priority}
            <!-- The workflow keeps its jobs at the priority they were given. -->
            <span class="prio">Priority: {(j.priority ?? 'medium')[0].toUpperCase() + (j.priority ?? 'medium').slice(1)} (fixed)</span>
            <button class="btn danger" onclick={() => act('cancel', j)}>Cancel</button>
          {:else if j.status === 'queued'}
            <!-- Moves it in the line, no higher than its workflow allows. -->
            <label class="prio">Priority
              <select value={j.priority ?? 'medium'}
                      onchange={(e) => reprioritise(j, (e.currentTarget as HTMLSelectElement).value as JobPriority)}>
                {#if wf?.max_priority === 'immediate' && can('manage_all_jobs')}<option value="immediate">Immediate</option>{/if}
                <option value="high">High</option>
                <option value="medium">Medium</option>
                <option value="low">Low</option>
              </select>
            </label>
            <button class="btn danger" onclick={() => act('cancel', j)}>Cancel</button>
          {:else if j.status === 'running'}
            {#if wf?.resumable}
              <button class="btn" onclick={() => act('pause', j)}>Pause</button>
            {/if}
            <button class="btn danger" onclick={() => act('cancel', j)}>Cancel</button>
          {:else if j.status === 'paused'}
            {#if j.can_resume}<button class="btn primary" onclick={() => act('resume', j)}>Resume</button>{/if}
            <button class="btn" onclick={() => act('cancel', j)}>Cancel</button>
          {:else if j.can_resume}
            <!-- Interrupted by a restart before resuming existed, or by a
                 crash: it can still carry on where it stopped. -->
            <button class="btn" onclick={() => act('resume', j)}>Resume</button>
          {/if}
        </div>
        {#if notes[j.id]}
          <p class="jobnote" class:bad={notes[j.id].bad} role="status">{notes[j.id].text}</p>
        {/if}

        {#if j.error}<p class="joberr">{j.error}</p>{/if}
        {#if j.status === 'paused' && j.paused_by === 'limit'}
          <!-- Out of allowance with the provider. Nothing to fix: it clears by
               itself, and the job goes back in line when it does. -->
          <p class="jobhint">
            {#if j.resume_at}
              Out of allowance. Resumes on its own at {clock(j.resume_at)}{until(j.resume_at) ? ` (in ${until(j.resume_at)})` : ' (any moment now)'}, with the items it had not reached. Resume tries again now.
            {:else}
              Out of allowance. Resume tries again; the job carries on with the items it had not reached.
            {/if}
          </p>
        {:else if j.status === 'paused' && j.paused_by === 'problem'}
          <!-- Paused because a role could not start: every item would have
               failed the same way. Its items are kept in line. -->
          <p class="jobhint">Fix this in Settings (Workflows or Models), then Resume: the job carries on with the items it had not reached.</p>
        {/if}

        {#if openJob === j.id && j.type === 'fix_findings'}
          <!-- A fix run's story is its items, not its phases: what each came
               to, how it was checked, and what it cost. -->
          <FixJobCard jobId={j.id} running={j.status === 'running'} {onOpenItem} />
        {:else if openJob === j.id && detail && detail.job.id === j.id}
          <div class="phases">
            {#each detail.phases as ph (ph.id)}
              {@const norm = detail.norms.find((n) => n.phase === ph.phase)}
              <div class="ph">
                <span class="phname">
                  {ph.phase}
                  {#if ph.worker_type}<span class="muted"> · {ph.worker_type}</span>{/if}
                  {#if ph.round}<span class="muted"> · round {ph.round}</span>{/if}
                </span>
                <span class="phbar">
                  <!-- Bar against the norm, not against 100%: the useful
                       comparison is this run versus the usual one. -->
                  {#if norm?.median_sec}
                    <span
                      class="fill"
                      class:over={ph.seconds > norm.median_sec * 1.2}
                      style={`width:${Math.min(100, (ph.seconds / norm.median_sec) * 100)}%`}
                    ></span>
                  {/if}
                </span>
                <span class="phtime">{dur(ph.seconds)}{ph.running ? '…' : ''}</span>
                <span class="phnorm">
                  {#if norm?.median_sec}usually {dur(norm.median_sec)} (n={norm.runs}){/if}
                </span>
                {#if ph.error}<span class="pace bad">{ph.error}</span>{/if}
              </div>
            {/each}
            {#if detail.phases.length === 0}
              <p class="muted">No phases recorded for this run.</p>
            {/if}
          </div>
        {/if}
      </div>
    {/each}
  {/if}
</div>

<style>
  /* The pane's body hides what overflows it, so the monitor scrolls itself.
     Its rows must not shrink to fit: a card with overflow hidden would be
     squeezed to nothing instead of pushing the list past the edge. */
  .monitor { display: flex; flex-direction: column; gap: 1rem; padding: 1rem;
             flex: 1 1 auto; min-height: 0; overflow-y: auto; }
  .monitor > :global(*) { flex-shrink: 0; }
  header { display: flex; align-items: baseline; justify-content: space-between; gap: 1rem; }
  .tabs { display: flex; gap: 0.25rem; }
  .tabs button { background: none; border: 1px solid transparent; border-radius: 6px;
                 padding: 0.25rem 0.6rem; color: var(--text-dim); font: inherit;
                 font-size: 0.85rem; cursor: pointer; }
  .tabs button.active { border-color: var(--border); color: var(--text); }
  .muted { color: var(--text-dim); font-size: 0.85rem; }
  .err { color: var(--danger, #f88); font-size: 0.85rem; }
  .note { color: #d69b30; font-size: 0.85rem; }
  .jobhint { margin: -0.3rem 0.7rem 0.5rem 2.3rem; font-size: 0.76rem; color: var(--p-999999); }
  .jobnote { margin: 0 0.7rem 0.4rem 2.3rem; font-size: 0.78rem; color: var(--ok, #4caf72); }
  .jobnote.bad { color: var(--danger, #e74c3c); }

  .spacer { flex: 1; }
  .sm.review { border-color: var(--accent); color: var(--accent); }
  .newjob {
    border: 1px solid var(--p-3a3a3a); background: var(--p-2a2a2a);
    color: var(--text); border-radius: 4px; padding: 0.15rem 0.5rem;
    font-size: 0.78rem; cursor: pointer;
  }
  .newjob:hover { background: var(--p-333333); }
  /* One card per run. The old flat rows gave two runs nine days apart the
     same visual weight as two lines of the same job. */
  .job {
    border: 1px solid var(--border);
    border-radius: 8px;
    margin-bottom: 0.5rem;
    padding: 0.1rem 0 0.45rem;
    background: var(--p-1c1c1c);
    /* min-width:0 on a flex/grid child is what actually stops long content
       pushing the panel wider than its column and clipping the right edge. */
    min-width: 0;
    overflow: hidden;
  }
  .job.open { border-color: var(--p-4a4a4a); }

  .jobrow {
    display: flex; align-items: center; gap: 0.45rem;
    width: 100%; min-width: 0;
    background: none; border: 0; color: var(--text);
    padding: 0.45rem 0.6rem 0.2rem; cursor: pointer; text-align: left;
    font-size: 0.86rem;
  }
  .chev { color: var(--p-777777); flex: 0 0 auto; }
  /* The label truncates; everything after it keeps its place. Previously the
     row was laid out so a long filename pushed the status off the edge. */
  .scope { flex: 1 1 auto; min-width: 0; overflow: hidden;
           text-overflow: ellipsis; white-space: nowrap; }
  .st {
    flex: 0 0 auto; font-size: 0.68rem; text-transform: uppercase;
    letter-spacing: 0.04em; border: 1px solid currentColor;
    border-radius: 3px; padding: 0 0.3rem; color: var(--p-888888);
  }
  .st.running   { color: var(--accent); }
  .st.succeeded { color: var(--ok, #4caf72); }
  .st.failed    { color: var(--danger, #e74c3c); }
  .st.paused    { color: var(--warn, #e0a030); }
  .st.queued    { color: var(--text-dim); }
  .place { color: var(--text); }
  .why { font-size: 0.74rem; color: var(--text-dim); padding: 0.1rem 0.6rem 0.15rem 2rem; }
  .prio { display: inline-flex; align-items: center; gap: 0.3rem; font-size: 0.75rem; color: var(--text-dim); }
  .prio select { font: inherit; font-size: 0.75rem; }

  .when, .meta {
    display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem;
    padding: 0 0.6rem 0 2rem; min-width: 0;
    font-size: 0.75rem; color: var(--text-dim);
  }
  .when { padding-top: 0.05rem; }
  .meta { padding-top: 0.2rem; }
  .sep { color: var(--p-555555); }
  .who { font-family: ui-monospace, monospace; }

  .yield {
    padding: 0.25rem 0.6rem 0 2rem;
    font-size: 0.78rem; color: var(--text-dim);
  }
  .yield strong { color: var(--text); }
  /* The whole point of the panel for a finished decompose: 49 things found and
     none of them are work until someone says so. */
  .awaiting { margin-left: 0.4rem; color: var(--warn, #e0a030); }

  .acts {
    display: flex; flex-wrap: wrap; gap: 0.35rem;
    padding: 0.45rem 0.6rem 0 2rem;
  }
  /* Actual buttons. Pause and Cancel read as plain text before, which is a
     poor thing for a control that stops a forty-minute run. */
  .btn {
    border: 1px solid var(--p-3a3a3a); background: var(--p-2a2a2a);
    color: var(--text); border-radius: 4px;
    padding: 0.2rem 0.6rem; font-size: 0.76rem;
    font-family: inherit; cursor: pointer;
  }
  .btn:hover { background: var(--p-333333); }
  .btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
  .btn.primary:hover { filter: brightness(1.12); }
  .btn.danger { color: var(--danger, #e74c3c); border-color: var(--p-4a3030); }
  .btn.danger:hover { background: var(--p-3a2020); }

  .tag.remote { color: var(--warn, #e0a030); border: 1px solid currentColor;
                border-radius: 3px; padding: 0 0.25rem; font-size: 0.66rem; }
  .pace.ok { color: var(--p-777777); }
  .pace.warn { color: var(--warn, #e0a030); }
  .pace.bad { color: var(--danger, #e74c3c); }

  .joberr { margin: 0 0.7rem 0.5rem 2.3rem; font-size: 0.8rem; color: var(--danger, #f88); }
  .sm { font-size: 0.75rem; padding: 0.15rem 0.5rem; border: 1px solid var(--border);
        border-radius: 5px; background: none; color: inherit; cursor: pointer; }
  .sm.danger { color: var(--danger, #f88); }

  .phases { padding: 0.2rem 0.7rem 0.7rem 2.3rem; display: flex; flex-direction: column; gap: 0.3rem; }
  .ph { display: grid; grid-template-columns: 11rem 8rem 4rem 1fr; gap: 0.6rem;
        align-items: center; font-size: 0.78rem; }
  .phname { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .phbar { height: 6px; background: var(--border); border-radius: 3px; overflow: hidden; }
  .fill { display: block; height: 100%; background: #4caf7d; }
  .fill.over { background: #d69b30; }
  .phtime { font-variant-numeric: tabular-nums; }
  .phnorm { color: var(--text-dim); }

  @media (max-width: 800px) {
    .jobrow { grid-template-columns: 1.2rem 1fr auto; }
    .phase, .prog, .eta { display: none; }
    .ph { grid-template-columns: 1fr 4rem; }
    .phbar, .phnorm { display: none; }
  }
</style>
