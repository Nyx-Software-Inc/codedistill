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
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"codedistill/internal/pipeline"
)

func pipelineRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "web"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "web", "package.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var head string
	for _, args := range [][]string{
		{"init", "--quiet"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--quiet", "-m", "start"},
		{"rev-parse", "HEAD"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		head = strings.TrimSpace(string(out))
	}
	return repo, head
}

// A clean copy has no installed packages, so the pipeline's setup for a
// directory runs before that directory's checks, once, in the same copy.
func TestPipelineChecks_RunsSetupFirst(t *testing.T) {
	repo, head := pipelineRepo(t)
	pl := pipeline.Pipeline{Files: []string{"Jenkinsfile"}, Commands: []pipeline.Command{
		{Source: "Jenkinsfile", Dir: "web", Run: "echo x >> installed", Setup: true},
		{Source: "Jenkinsfile", Dir: "web", Run: "test -f installed"},
		{Source: "Jenkinsfile", Dir: "web", Run: "test \"$(wc -l < installed)\" -eq 1"},
	}}
	got := pipelineChecks(context.Background(), repo, head, pl, "go test ./...")
	if len(got) != 2 {
		t.Fatalf("checks = %+v, want the two checks and not the setup", got)
	}
	for _, c := range got {
		if !c.Pass || c.NA {
			t.Errorf("%s: pass=%v na=%v %s", c.Name, c.Pass, c.NA, c.Detail)
		}
	}
}

// A setup that fails here says nothing about the fix: its checks are not
// applicable, with the reason, and other directories still run.
func TestPipelineChecks_FailedSetupIsNotAFailure(t *testing.T) {
	repo, head := pipelineRepo(t)
	pl := pipeline.Pipeline{Files: []string{"Jenkinsfile"}, Commands: []pipeline.Command{
		{Source: "Jenkinsfile", Dir: "web", Run: "echo no network >&2; exit 3", Setup: true},
		{Source: "Jenkinsfile", Dir: "web", Run: "true"},
		{Source: "Jenkinsfile", Run: "echo broken here; exit 1"},
	}}
	got := pipelineChecks(context.Background(), repo, head, pl, "")
	if len(got) != 2 {
		t.Fatalf("checks = %+v", got)
	}
	if web := got[0]; web.Pass || !web.NA || !strings.Contains(web.Detail, "no network") {
		t.Errorf("web check = %+v, want not applicable with the setup's reason", web)
	}
	if root := got[1]; root.Pass || root.NA || !strings.Contains(root.Detail, "broken here") {
		t.Errorf("root check = %+v, want a failure that says why", root)
	}
}
