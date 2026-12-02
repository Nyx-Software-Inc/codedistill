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

// codedistill-launcher is the executable behind CodeDistill.app on macOS.
// It replaces the former shell-script launcher: notarisation and the
// hardened runtime want a Mach-O main executable, and a signed binary is
// what Gatekeeper checks. It does exactly what the script did: keep the
// database under ~/Library/Application Support/CodeDistill, open the UI in
// the default browser once the server has had a moment to start, and then
// become the server process, so macOS treats the app as running until it
// is quit from the Dock.
//
// One CodeDistill at a time. Before starting, it looks at who has the port:
// this version already running is simply shown; another version is stopped
// and replaced; a different program is named in an alert. Without that, a
// server left running by an older version kept the port, the new one failed
// to start without a word, and the browser opened against the old one
// (2026-12-01: a 1.8.6 server answering for a freshly installed 1.8.7).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// version is this bundle's, set at build time (-X main.version).
var version = "dev"

// The server listens on this machine only (it adds ::1 itself). It listened
// on every interface (":8080") until the server began protecting reads on any
// address that is not local (v1.8.0): from then on the Mac app was "a server
// reached over the network" to itself, and its own browser was asked for an
// access token. The browser is sent to localhost, the address a CodeDistill
// installed from the browser as an app was installed under.
const (
	port = "8080"
	addr = "127.0.0.1:" + port
	url  = "http://localhost:" + port
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	dir := filepath.Dir(exe)
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
	}
	support := filepath.Join(home, "Library", "Application Support", "CodeDistill")
	if err := os.MkdirAll(support, 0o700); err != nil {
		fail(err)
	}
	db := filepath.Join(support, "codedistill.db")

	switch who, ver := whoHasPort(port); who {
	case portFree:
	case portOurs:
		if ver == version {
			// Already running: show it, and leave the server that is there alone.
			_ = exec.Command("open", url).Run()
			return
		}
		if why := replaceRunning(port); why != "" {
			alert(fmt.Sprintf("CodeDistill %s is already running and could not be stopped (%s). Quit it, then open CodeDistill again.", orUnknown(ver), why))
			os.Exit(1)
		}
	case portOther:
		alert("Another program is using port " + port + ", which CodeDistill needs" + holderName(port) + ". Quit it, then open CodeDistill again.")
		os.Exit(1)
	}

	// The browser opener is a detached child, so it survives the exec below.
	_ = exec.Command("/bin/sh", "-c", "sleep 2 && open "+url).Start()

	server := filepath.Join(dir, "codedistill-bin")
	args := []string{"codedistill-bin", "-db", db, "-addr", addr, "serve"}
	fail(syscall.Exec(server, args, os.Environ())) // only returns on error
}

const (
	portFree  = iota // nothing is listening
	portOurs         // a CodeDistill server answers
	portOther        // something else has it
)

// whoHasPort says what, if anything, is listening on the port on this
// machine, and a CodeDistill server's version.
func whoHasPort(port string) (int, string) {
	listening := false
	for _, host := range []string{"127.0.0.1", "::1"} {
		hp := net.JoinHostPort(host, port)
		c, err := net.DialTimeout("tcp", hp, 500*time.Millisecond)
		if err != nil {
			continue
		}
		c.Close()
		listening = true
		if v, ok := serverVersion("http://" + hp); ok {
			return portOurs, v
		}
	}
	if listening {
		return portOther, ""
	}
	return portFree, ""
}

// serverVersion asks a CodeDistill server who it is (GET /api/v1/version,
// which needs no sign-in). False for anything that does not answer as one.
func serverVersion(base string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/version", nil)
	if err != nil {
		return "", false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var v struct {
		Version   *string `json:"version"`
		BuildDate *string `json:"build_date"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&v) != nil || v.Version == nil || v.BuildDate == nil {
		return "", false
	}
	return *v.Version, true
}

// replaceRunning stops the CodeDistill server that has the port and waits for
// the port to come free. It returns why it could not, or "". It asks (SIGTERM)
// and never forces: a server killed mid-write is worse than one left running.
func replaceRunning(port string) string {
	pids := listeners(port)
	if len(pids) == 0 {
		return "its process could not be found"
	}
	for _, pid := range pids {
		if name := processName(pid); !isCodeDistill(name) {
			return "the port belongs to " + name
		}
	}
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if who, _ := whoHasPort(port); who == portFree {
			return ""
		}
	}
	return "it did not stop when asked"
}

// listeners are the processes listening on the port (lsof, which macOS has).
func listeners(port string) []int {
	out, err := exec.Command("lsof", "-nP", "-t", "-iTCP:"+port, "-sTCP:LISTEN").Output()
	if err != nil {
		return nil
	}
	var pids []int
	for _, f := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(f); err == nil && pid > 1 && pid != os.Getpid() {
			pids = append(pids, pid)
		}
	}
	return pids
}

func processName(pid int) string {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	if err != nil {
		return "an unknown program"
	}
	return strings.TrimSpace(string(out))
}

// isCodeDistill reports whether a process name is CodeDistill's server: the
// bundle's codedistill-bin, or a codedistill started by hand.
func isCodeDistill(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	return base == "codedistill-bin" || base == "codedistill"
}

func holderName(port string) string {
	for _, pid := range listeners(port) {
		return " (" + filepath.Base(processName(pid)) + ")"
	}
	return ""
}

func orUnknown(v string) string {
	if v == "" {
		return "(an unknown version)"
	}
	return v
}

// alert tells the person, who started the app from the Dock and sees no
// terminal. Also written to stderr, for Console and for other systems.
func alert(msg string) {
	fmt.Fprintln(os.Stderr, "CodeDistill launcher:", msg)
	_ = exec.Command("osascript", "-e", "display alert \"CodeDistill\" message "+strconv.Quote(msg)).Run()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "CodeDistill launcher:", err)
	os.Exit(1)
}
