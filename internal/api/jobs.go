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

package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"codedistill/internal/domain"
	"codedistill/internal/jobqueue"
	"codedistill/internal/ollama"
)

// The jobs monitor: what is running, what it is running ON, and how far along.
//
// Four private job systems existed before the jobs table — an in-memory
// classify queue, verification runs, analysis scans, architecture drafting —
// and none of them could answer "what is this machine doing right now" in one
// place. That question is the whole feature.

// jobView is a job plus what only the server can compute: an ETA measured from
// observed throughput, and the worker actually serving it.
type jobView struct {
	*domain.Job

	// Percent is -1 when the total is not yet known. The UI must render that
	// as indeterminate rather than as zero: a bar pinned at 0% for four
	// minutes reads as broken, and one that jumps when the denominator arrives
	// reads as a lie.
	Percent    int `json:"percent"`
	ETASeconds int `json:"eta_seconds"`

	// WorkerType and ProviderName say which model is doing the work. A job that
	// has been running for twenty minutes is a different conversation depending
	// on whether it is a local 7B or a hosted model.
	WorkerType    string `json:"worker_type,omitempty"`
	ProviderName  string `json:"provider_name,omitempty"`
	ProviderLocal bool   `json:"provider_local,omitempty"`

	ElapsedSeconds int `json:"elapsed_seconds"`

	// Position is a waiting job's place in the job queue, from 1; absent for
	// any other job. Its priority, once aged, decides it.
	Position int `json:"position,omitempty"`

	// CanResume: paused or interrupted, and a kind of job that carries on
	// where it stopped. The monitor offers Resume on exactly these.
	CanResume bool `json:"can_resume,omitempty"`

	// What the run PRODUCED, for workflows whose output waits on a person.
	//
	// A decompose that "succeeded" has not finished doing anything useful: it
	// found 49 things and none of them are work until someone says so. Reporting
	// the status alone is how a run can look complete while its entire output
	// sits in a table nobody has been told about.
	Proposals      int `json:"proposals,omitempty"`
	AwaitingReview int `json:"awaiting_review,omitempty"`
}

// workerForJob maps a workflow to the worker type that serves it.
//
// A table rather than a column on the job: today each workflow has exactly one
// worker, and writing that down here is honest about it. When the epistemic
// pair arrives a job will have several, and this becomes a lookup into a
// per-job worker list rather than a constant.
var workerForJob = map[string]string{
	domain.JobDecompose: domain.WorkerDecomposer,
	domain.JobArchDraft: domain.WorkerReviewer,
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		writeMsg(w, http.StatusBadRequest, "project_id is required")
		return
	}
	var statuses []string
	if q := r.URL.Query().Get("status"); q != "" {
		statuses = append(statuses, q)
	}
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = n
	}

	jobs, err := s.store.ListJobs(r.Context(), projectID, statuses, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	now := time.Now().UTC()
	// Provider names are resolved once per worker type rather than per job: a
	// list of fifty jobs is usually two or three distinct workers.
	providerCache := map[string]*domain.ModelProvider{}

	// One query for the whole page rather than one per job.
	runsByJob := map[string]*domain.DecomposeRunSummary{}
	if runs, err := s.store.ListDecomposeRuns(r.Context(), projectID, 200); err == nil {
		for _, run := range runs {
			runsByJob[run.JobID] = run
		}
	}

	// The line is the whole installation's, not this project's: a job's place
	// counts every project's waiting jobs.
	var line []*domain.Job
	aging := s.jobAging(r.Context())
	for _, j := range jobs {
		if j.Status == domain.JobQueued {
			line, _ = s.store.ListQueuedJobs(r.Context())
			break
		}
	}

	out := make([]jobView, 0, len(jobs))
	for _, j := range jobs {
		v := jobView{
			Job: j, Percent: j.Percent(), ETASeconds: j.ETASeconds(now),
			WorkerType: workerForJob[j.Type],
		}
		if j.Status == domain.JobQueued {
			v.Position = jobqueue.Position(line, j.ID, now, aging, s.fixedPriority)
		}
		v.CanResume = (j.Status == domain.JobPaused || j.Status == domain.JobInterrupted) && s.canPause(j.Type)
		end := now
		if j.FinishedAt != nil {
			end = *j.FinishedAt
		}
		v.ElapsedSeconds = int(end.Sub(j.StartedAt).Seconds())

		if run := runsByJob[j.ID]; run != nil {
			v.Proposals, v.AwaitingReview = run.Total, run.Pending
		}

		if v.WorkerType != "" {
			p, seen := providerCache[v.WorkerType]
			if !seen {
				p, _ = s.store.ResolveWorkerModel(r.Context(), v.WorkerType, projectID)
				providerCache[v.WorkerType] = p
			}
			if p != nil {
				v.ProviderName, v.ProviderLocal = p.Name, p.IsLocal
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

// jobDetail is one run's full shape: where its time went, and what that
// usually costs.
//
// The norms are the point. Elapsed time carries no verdict on its own — "12
// minutes" means nothing until you know the usual reading pass is 24 — and
// that comparison is what turns a progress bar into something a person can act
// on at minute 25 of a long run.
func (s *Server) jobDetail(w http.ResponseWriter, r *http.Request) {
	j, err := s.store.GetJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if j == nil {
		writeMsg(w, http.StatusNotFound, "no such job")
		return
	}
	phases, err := s.store.ListJobPhases(r.Context(), j.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if phases == nil {
		phases = []*domain.JobPhase{}
	}
	// Failing to compute norms must not fail the detail view: a first run has
	// no history and that is the normal case, not an error.
	norms, _ := s.store.PhaseNorms(r.Context(), j.ProjectID, j.Type)
	if norms == nil {
		norms = []domain.PhaseNorm{}
	}

	now := time.Now().UTC()
	type phaseView struct {
		*domain.JobPhase
		Seconds int  `json:"seconds"`
		Running bool `json:"running"`
	}
	views := make([]phaseView, 0, len(phases))
	for _, ph := range phases {
		views = append(views, phaseView{JobPhase: ph, Seconds: ph.Seconds(now), Running: ph.Running()})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"job":    jobView{Job: j, Percent: j.Percent(), ETASeconds: j.ETASeconds(now), WorkerType: workerForJob[j.Type]},
		"phases": views,
		"norms":  norms,
	})
}

// pauseJob stops a run that is expected to continue.
//
// NOT instant, and the response says so: a model call is atomic, so a
// ten-minute generate cannot be interrupted and the pause takes effect at the
// next checkpoint. Refused for a workflow that has not declared itself
// resumable, because a Pause button that silently means Cancel is worse than
// no button.
func (s *Server) pauseJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.store.GetJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if j == nil {
		writeMsg(w, http.StatusNotFound, "no such job")
		return
	}
	if !s.allowJobControl(w, r, j) {
		return
	}
	if j.Status == domain.JobQueued {
		writeMsg(w, http.StatusConflict, "this job is still waiting in line, so there is nothing to pause — cancel it, or leave it waiting")
		return
	}
	if !j.Active() {
		w.WriteHeader(http.StatusNoContent) // already stopped; two clicks are not an error
		return
	}
	wf, err := s.store.GetWorkflow(r.Context(), j.Type)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if wf == nil || !wf.Resumable {
		writeMsg(w, http.StatusConflict,
			"this workflow cannot be resumed, so pausing it would lose the run — cancel it instead")
		return
	}
	now := time.Now().UTC()
	if _, err := s.store.PauseJob(r.Context(), j.ID, domain.PausedByPerson, now); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	_ = s.store.FinishJobPhases(r.Context(), j.ID, "", now)
	if run := s.currentArchRun(j.ProjectID); run != nil && run.jobID == j.ID {
		run.cancel()
	}
	// A run this server started stops at its next checkpoint. One started from
	// the command line is not ours to stop — its row says paused and the
	// process will notice on its own.
	s.stopJob(j.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"status": domain.JobPaused,
		"note":   "stopping at the next checkpoint — a model call in flight will finish first",
	})
}

// cancelJob stops a running job, or takes a waiting one out of the line.
//
// It records the intent; the worker notices on its next cancellation check.
// Deliberately not waiting for that: a job mid-model-call may take minutes to
// return, and a UI that hangs until it does is worse than one that says
// "cancelling".
func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if j == nil {
		writeMsg(w, http.StatusNotFound, "no such job")
		return
	}
	if !s.allowJobControl(w, r, j) {
		return
	}
	if !j.Pending() {
		// Already finished. Not an error: two clicks on a slow list should not
		// produce a failure.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.store.FinishJob(r.Context(), id, domain.JobCancelled, "", time.Now().UTC()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Architecture drafting holds a cancel func in memory for its own run.
	if run := s.currentArchRun(j.ProjectID); run != nil && run.jobID == id {
		run.cancel()
	}
	s.stopJob(id)
	// A slot may be free now: the next in line need not wait for the poll.
	s.jobQueue().Kick()
	w.WriteHeader(http.StatusNoContent)
}

// listWorkflows returns the definitions with their steps and resolved models.
func (s *Server) listWorkflows(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListWorkflows(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []*domain.Workflow{}
	}
	writeJSON(w, http.StatusOK, rows)
}

// setStepProvider points one step of a workflow at a model. This is where
// worker configuration lives now: "decompose runs on Claude" is a fact about
// decomposing, not about the list of connections.
// setCoordination handles PUT /api/v1/workflows/{id}/coordination: who
// coordinates the workflow's jobs, a model ("agent") or the built-in "rules",
// and which challenger lenses review each change (docs/design/
// coordinator-agent.md). The Security Exploiter is not a lens to choose: it
// reviews every change.
func (s *Server) setCoordination(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Coordinator string   `json:"coordinator"`
		Lenses      []string `json:"lenses"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Coordinator != domain.CoordinatorAgent && req.Coordinator != domain.CoordinatorRules {
		writeMsg(w, http.StatusBadRequest, "coordinator must be agent or rules")
		return
	}
	if err := validLenses(req.Lenses); err != "" {
		writeMsg(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetWorkflowCoordination(r.Context(), r.PathValue("id"), req.Coordinator, req.Lenses, time.Now().UTC()); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setLensProvider handles PUT /api/v1/workflows/{id}/lenses/{lens}/provider:
// the model one challenger runs on. An empty provider_id puts it back on the
// challenger step's model.
func (s *Server) setLensProvider(w http.ResponseWriter, r *http.Request) {
	lens := r.PathValue("lens")
	if !validLens(lens) {
		writeMsg(w, http.StatusBadRequest, "no such challenger: "+lens)
		return
	}
	var req struct {
		ProviderID string `json:"provider_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var prov *domain.ModelProvider
	if req.ProviderID != "" {
		p, err := s.store.GetModelProvider(r.Context(), req.ProviderID)
		if err != nil || p == nil {
			writeMsg(w, http.StatusBadRequest, "no such model")
			return
		}
		prov = p
	}
	var before domain.ModelParams
	if wf, err := s.store.GetWorkflow(r.Context(), r.PathValue("id")); err == nil && wf != nil {
		before = wf.LensParams[lens]
	}
	if err := s.store.SetLensProvider(r.Context(), r.PathValue("id"), lens, req.ProviderID); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	dropped := []string{}
	if prov != nil && len(before) > 0 {
		// The knobs were set against the old model. Keep what the new one
		// takes; say what it does not.
		kept, gone := ollama.PruneParams(ollama.ParseProtocol(prov.Protocol), prov.Described, before)
		if len(gone) > 0 {
			_ = s.store.SetLensParams(r.Context(), r.PathValue("id"), lens, kept)
			dropped = gone
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dropped": dropped})
}

// knobsOK checks a role's knobs against the model its binding points at:
// every key a knob that model offers, of the right type, in range. "" when
// fine; otherwise what is wrong, in the user's terms.
func knobsOK(p *domain.ModelProvider, params domain.ModelParams) string {
	if p == nil {
		return "choose a model for it first: the settings are the model's"
	}
	return ollama.ValidateParams(ollama.ParseProtocol(p.Protocol), p.Described, params)
}

// setLensParams handles PUT /api/v1/workflows/{id}/lenses/{lens}/params: the
// knobs a challenger sets on its own model. The lens must have a model of its
// own; one without runs on the challenger step's model with that step's.
func (s *Server) setLensParams(w http.ResponseWriter, r *http.Request) {
	lens := r.PathValue("lens")
	if !validLens(lens) {
		writeMsg(w, http.StatusBadRequest, "no such challenger: "+lens)
		return
	}
	var p domain.ModelParams
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var prov *domain.ModelProvider
	if wf, err := s.store.GetWorkflow(r.Context(), r.PathValue("id")); err == nil && wf != nil {
		if id := wf.LensProviders[lens]; id != "" {
			prov, _ = s.store.GetModelProvider(r.Context(), id)
		}
	}
	if msg := knobsOK(prov, p); msg != "" {
		writeMsg(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.SetLensParams(r.Context(), r.PathValue("id"), lens, p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setStepParams handles PUT /api/v1/workflows/{id}/steps/{ordinal}/params:
// the knobs a step sets on its model. An empty object clears them.
func (s *Server) setStepParams(w http.ResponseWriter, r *http.Request) {
	ordinal, err := strconv.Atoi(r.PathValue("ordinal"))
	if err != nil {
		writeMsg(w, http.StatusBadRequest, "ordinal must be a number")
		return
	}
	var p domain.ModelParams
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var prov *domain.ModelProvider
	if wf, err := s.store.GetWorkflow(r.Context(), r.PathValue("id")); err == nil && wf != nil {
		for _, st := range wf.Steps {
			if st.Ordinal == ordinal && st.ProviderID != "" {
				prov, _ = s.store.GetModelProvider(r.Context(), st.ProviderID)
			}
		}
	}
	if msg := knobsOK(prov, p); msg != "" {
		writeMsg(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.SetStepParams(r.Context(), r.PathValue("id"), ordinal, p, time.Now().UTC()); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setStepProvider(w http.ResponseWriter, r *http.Request) {
	ordinal, err := strconv.Atoi(r.PathValue("ordinal"))
	if err != nil {
		writeMsg(w, http.StatusBadRequest, "ordinal must be a number")
		return
	}
	var req struct {
		ProviderID string `json:"provider_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var before domain.ModelParams
	if wf, err := s.store.GetWorkflow(r.Context(), r.PathValue("id")); err == nil && wf != nil {
		for _, st := range wf.Steps {
			if st.Ordinal == ordinal {
				before = st.Params
			}
		}
	}
	if err := s.store.SetStepProvider(r.Context(), r.PathValue("id"), ordinal,
		req.ProviderID, time.Now().UTC()); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	dropped := []string{}
	if req.ProviderID != "" && len(before) > 0 {
		if p, err := s.store.GetModelProvider(r.Context(), req.ProviderID); err == nil && p != nil {
			kept, gone := ollama.PruneParams(ollama.ParseProtocol(p.Protocol), p.Described, before)
			if len(gone) > 0 {
				_ = s.store.SetStepParams(r.Context(), r.PathValue("id"), ordinal, kept, time.Now().UTC())
				dropped = gone
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dropped": dropped})
}
