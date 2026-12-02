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

//go:build unix

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestMain doubles as a stand-in server: run with CD_FAKE_SERVER=<port>, the
// test binary answers /api/v1/version as an old CodeDistill would and exits
// when asked to stop. The replace test runs it under the name "codedistill".
func TestMain(m *testing.M) {
	if p := os.Getenv("CD_FAKE_SERVER"); p != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"version":"1.8.6","git_sha":"88f6a32","build_date":"2026-11-29"}`)
		})
		srv := &http.Server{Addr: "127.0.0.1:" + p, Handler: mux}
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM)
		go func() { <-stop; srv.Close() }()
		_ = srv.ListenAndServe()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func portOf(t *testing.T, l net.Listener) string {
	t.Helper()
	_, p, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWhoHasPort(t *testing.T) {
	// Nothing listening.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := portOf(t, l)
	l.Close()
	if who, _ := whoHasPort(free); who != portFree {
		t.Errorf("a free port = %d", who)
	}

	// A CodeDistill server, by its version answer.
	cd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/version" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"version":"1.8.6","git_sha":"88f6a32","build_date":"2026-11-29"}`)
	}))
	defer cd.Close()
	if who, ver := whoHasPort(portOf(t, cd.Listener)); who != portOurs || ver != "1.8.6" {
		t.Errorf("a CodeDistill server = %d %q", who, ver)
	}

	// Something else that happens to answer HTTP, and with JSON.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"version":"9"}`)
	}))
	defer other.Close()
	if who, _ := whoHasPort(portOf(t, other.Listener)); who != portOther {
		t.Errorf("another program = %d, want it left alone", who)
	}
}

func TestIsCodeDistill(t *testing.T) {
	for name, want := range map[string]bool{
		"/Applications/CodeDistill.app/Contents/MacOS/codedistill-bin": true,
		"codedistill":           true,
		"./codedistill":         true,
		"node":                  false,
		"/usr/bin/python3":      false,
		"codedistill-launcher":  false,
		"an unknown program":    false,
		"/opt/codedistillish/x": false,
	} {
		if got := isCodeDistill(name); got != want {
			t.Errorf("%q = %v", name, got)
		}
	}
}

// A program that is not CodeDistill is never stopped, whatever it answers.
func TestReplaceRunning_LeavesOtherProgramsAlone(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("no lsof here")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// This test process holds the port; listeners leaves the caller itself
	// out, so there is nothing it may stop.
	if why := replaceRunning(portOf(t, l)); why == "" {
		t.Fatal("it claimed to have stopped the process holding the port")
	}
	if _, err := net.DialTimeout("tcp", l.Addr().String(), time.Second); err != nil {
		t.Errorf("the listener is gone: %v (pid %d)", err, os.Getpid())
	}
}

// An older CodeDistill holding the port is asked to stop, and the port comes
// free for the new one: the upgrade that failed silently on 2026-12-01.
func TestReplaceRunning_StopsAnOlderCodeDistill(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("no lsof here")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := portOf(t, l)
	l.Close()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(t.TempDir(), "codedistill")
	if err := os.WriteFile(fake, self, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(fake)
	cmd.Env = append(os.Environ(), "CD_FAKE_SERVER="+port)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	up := false
	for i := 0; i < 40 && !up; i++ {
		who, ver := whoHasPort(port)
		up = who == portOurs && ver == "1.8.6"
		if !up {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !up {
		t.Fatal("the stand-in server never answered")
	}
	if why := replaceRunning(port); why != "" {
		t.Fatalf("could not replace it: %s", why)
	}
	select {
	case <-exited:
	case <-time.After(3 * time.Second):
		t.Error("the old server is still running")
	}
	if who, _ := whoHasPort(port); who != portFree {
		t.Errorf("the port is not free: %d", who)
	}
}
