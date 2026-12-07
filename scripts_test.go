package main

// Tests of the build and release scripts. They run the real scripts with
// stand-ins for the Mac-only tools (uname, xcrun, lipo, xcodebuild) and for
// the slow steps (the app build, the engine's tests, the smoke test), so they
// also run on Linux. Nothing here signs, notarizes or publishes anything.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"strom/internal/fsapi"
)

func needBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the build scripts run on macOS and Linux")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	return bash
}

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	writeExec(t, dst, string(data))
}

func readOr(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// buildTree is a copy of build-strom.sh in a folder of its own, with a fake
// scripts/build-mac.sh (buildMac is its body), a fake smoke test that
// records its arguments, and stand-ins for uname (Darwin), xcrun and go
// (which records what it was asked to do). Version 9.9.9, BUILD 59.
type buildTree struct {
	root, stubs, goLog, smokeLog string
}

func newBuildTree(t *testing.T, buildMac string) buildTree {
	t.Helper()
	bt := buildTree{root: t.TempDir(), stubs: t.TempDir()}
	bt.goLog = filepath.Join(bt.stubs, "go.log")
	bt.smokeLog = filepath.Join(bt.stubs, "smoke.log")
	copyFile(t, "build-strom.sh", filepath.Join(bt.root, "build-strom.sh"))
	writeExec(t, filepath.Join(bt.root, "main.go"), "package main\n\nconst version = \"9.9.9\"\n")
	writeExec(t, filepath.Join(bt.root, "BUILD"), "59\n")
	writeExec(t, filepath.Join(bt.root, "scripts", "build-mac.sh"), "#!/usr/bin/env bash\n"+buildMac)
	writeExec(t, filepath.Join(bt.root, "scripts", "smoke_build.py"), "import sys\nopen("+pyQuote(bt.smokeLog)+", 'a').write(' '.join(sys.argv[1:]) + '\\n')\n")
	writeExec(t, filepath.Join(bt.stubs, "uname"), "#!/bin/sh\necho Darwin\n")
	writeExec(t, filepath.Join(bt.stubs, "xcrun"), "#!/bin/sh\necho 'Swift version 6 (stand-in)'\n")
	writeExec(t, filepath.Join(bt.stubs, "go"), "#!/bin/sh\necho \"$*\" >> "+shQuote(bt.goLog)+"\n"+
		"case \"$1\" in version) echo 'go version go1.24 stand-in' ;; test) echo 'ok  \tstrom\t0.1s' ;; esac\n")
	return bt
}

// appBuild is a build-mac.sh body that makes a minimal bundle.
const appBuild = `echo "==> building"
mkdir -p dist/Strom.app/Contents/MacOS
printf '#!/bin/sh\n' > dist/Strom.app/Contents/MacOS/strom-server
chmod 755 dist/Strom.app/Contents/MacOS/strom-server
`

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func pyQuote(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

// run runs a bash command line in the tree with the stand-ins first on PATH.
func (bt buildTree) run(t *testing.T, line string, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(needBash(t), "-c", line)
	cmd.Dir = bt.root
	cmd.Env = append(os.Environ(), "PATH="+bt.stubs+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin", "ROOT="+bt.root)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestReleaseBuildRunsEveryTest runs build-strom.sh exactly as
// scripts/release-mac.sh does, after this version already passed the
// engine's tests here once (the marker that lets later builds of a version
// skip them). A release must still run the engine's tests on its own commit
// and must not accept a smoke test whose window part did not run.
func TestReleaseBuildRunsEveryTest(t *testing.T) {
	bt := newBuildTree(t, appBuild)
	os.MkdirAll(filepath.Join(bt.root, "dist"), 0o755)
	os.WriteFile(filepath.Join(bt.root, "dist", ".engine-tests-passed-9.9.9-59"), nil, 0o644)

	release, err := os.ReadFile(filepath.Join("scripts", "release-mac.sh"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^STROM_REQUIRE_UPDATES=1 .*build-strom\.sh.*$`).FindString(string(release))
	if line == "" {
		t.Fatal("release-mac.sh does not run build-strom.sh")
	}
	out, err := bt.run(t, line)
	if err != nil {
		t.Fatalf("%s: %v\n%s", line, err, out)
	}
	if !regexp.MustCompile(`(?m)^test `).MatchString(readOr(bt.goLog)) {
		t.Errorf("the release build skipped the engine's tests (go was asked: %q)\n%s", readOr(bt.goLog), out)
	}
	if !strings.Contains(readOr(bt.smokeLog), "--require-window") {
		t.Errorf("the release's smoke test may skip the window part: %q", readOr(bt.smokeLog))
	}

	// a developer build of a version that already passed keeps skipping them
	os.Remove(bt.goLog)
	os.Remove(bt.smokeLog)
	if out, err := bt.run(t, `bash "$ROOT/build-strom.sh" --no-install`); err != nil {
		t.Fatalf("developer build: %v\n%s", err, out)
	}
	if strings.Contains(readOr(bt.goLog), "test") || strings.Contains(readOr(bt.smokeLog), "--require-window") {
		t.Errorf("a developer build ran the full tests: go %q, smoke %q", readOr(bt.goLog), readOr(bt.smokeLog))
	}
	if out, err := bt.run(t, `bash "$ROOT/build-strom.sh" --no-install --skip-tests --all-tests`); err == nil {
		t.Errorf("--skip-tests together with --all-tests was accepted:\n%s", out)
	}
}

// TestBuildLogStaysInDist: build-strom.sh keeps the build log in the
// source folder's dist/, never at a fixed name in the shared /tmp (another
// account could plant a link there), and shows the note that the updater
// was left out.
func TestBuildLogStaysInDist(t *testing.T) {
	log := "dist/build.log"
	bt := newBuildTree(t, appBuild+`echo "    (in-app updates left out: Sparkle could not be downloaded (offline?))"
`)
	out, err := bt.run(t, `bash "$ROOT/build-strom.sh" --no-install --skip-tests`)
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	if !strings.Contains(out, "in-app updates left out") {
		t.Errorf("the note that the updater was left out is hidden:\n%s", out)
	}
	if !strings.Contains(readOr(filepath.Join(bt.root, log)), "in-app updates left out") {
		t.Errorf("no full log in %s", log)
	}

	bt = newBuildTree(t, `echo "==> building"
echo "detail line 7f3a"
exit 3
`)
	out, err = bt.run(t, `bash "$ROOT/build-strom.sh" --no-install`)
	if err == nil {
		t.Fatalf("a failed build was reported as done:\n%s", out)
	}
	if strings.Contains(out, "/tmp/strom-build.log") {
		t.Errorf("the build log is at a fixed name in /tmp:\n%s", out)
	}
	if !strings.Contains(readOr(filepath.Join(bt.root, log)), "detail line 7f3a") || !strings.Contains(out, log) {
		t.Errorf("the full log is not in %s (log %q):\n%s", log, readOr(filepath.Join(bt.root, log)), out)
	}
}

// TestSmokeBuildRequireWindow: with --require-window (a release) a window
// part that cannot run fails the smoke test instead of being SKIPPED. Off a
// Mac the window part never runs, so this runs the real smoke test there,
// with this test binary as the engine.
func TestSmokeBuildRequireWindow(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("on a Mac the window part would open a test window")
	}
	if testing.Short() {
		t.Skip("starts the engine")
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	engine := filepath.Join(t.TempDir(), "strom-server")
	writeExec(t, engine, "#!/bin/sh\nSTROM_RUN_MAIN=1 exec "+shQuote(self)+" -- \"$@\"\n")
	base := []string{"-I", filepath.Join("scripts", "smoke_build.py"), "--binary", engine}
	if fsapi.Experimental() { // the tests run with the experimental ldflags
		base = append(base, "--experimental")
	}
	run := func(args ...string) (string, int) {
		cmd := exec.Command(py, append(base, args...)...)
		cmd.Env = append(os.Environ(), "STROM_OLLAMA_LAUNCH=off")
		out, err := cmd.CombinedOutput()
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return string(out), 0
	}
	if out, rc := run(); rc != 0 || !strings.Contains(out, "SKIP  the window in WebKit") {
		t.Fatalf("developer smoke test: exit %d\n%s", rc, out)
	}
	if out, rc := run("--require-window"); rc != 1 || !strings.Contains(out, "FAIL  the window in WebKit") {
		t.Fatalf("--require-window accepted a smoke test without the window part: exit %d\n%s", rc, out)
	}
}

// releaseGate runs a function of scripts/lib-build.sh in bash with the
// stand-ins in stubs first on PATH and none of the caller's STROM_*
// variables, only env.
func releaseGate(t *testing.T, stubs, call string, env ...string) (string, bool) {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("scripts", "lib-build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(needBash(t), "-c", ". "+shQuote(lib)+"; "+call)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "STROM_") && !strings.HasPrefix(kv, "PATH=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "PATH="+stubs+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out)), err == nil
}

// TestReleaseRefusesWhatNotEveryUserMayGet: release-mac.sh checks, before
// it builds, that the environment makes the normal app with full Xcode, and,
// before it publishes, that the built app runs on Apple silicon and Intel,
// has the Shortcuts actions and is the normal build. An experimental build
// (models, agents, the camera) or a window app for Apple silicon only would
// otherwise reach every installed copy through the updater and the cask.
func TestReleaseRefusesWhatNotEveryUserMayGet(t *testing.T) {
	needBash(t)
	release, err := os.ReadFile(filepath.Join("scripts", "release-mac.sh"))
	if err != nil {
		t.Fatal(err)
	}
	r := string(release)
	envAt, buildAt := strings.Index(r, "strom_release_env_check"), strings.Index(r, `"$ROOT/build-strom.sh"`)
	bundleAt, feedAt := strings.Index(r, `strom_release_bundle_check "$APP"`), strings.Index(r, "python3 -I scripts/generate-appcast.py")
	if envAt < 0 || bundleAt < 0 || !(envAt < buildAt && buildAt < bundleAt && bundleAt < feedAt) {
		t.Errorf("release-mac.sh must check the environment before the build and the app before the feed (positions %d %d %d %d)", envAt, buildAt, bundleAt, feedAt)
	}

	xcode, clt := t.TempDir(), t.TempDir()
	writeExec(t, filepath.Join(xcode, "xcodebuild"), "#!/bin/sh\necho 'Xcode 26.0'\n")
	writeExec(t, filepath.Join(clt, "xcodebuild"), "#!/bin/sh\necho 'xcode-select: error: tool requires Xcode' >&2\nexit 1\n")
	for _, c := range []struct {
		name, stubs string
		env         []string
		ok          bool
		says        string
	}{
		{"normal build, full Xcode", xcode, nil, true, ""},
		{"STROM_EXPERIMENTAL=0", xcode, []string{"STROM_EXPERIMENTAL=0"}, true, ""},
		{"experimental", xcode, []string{"STROM_EXPERIMENTAL=1"}, false, "STROM_EXPERIMENTAL"},
		{"browser-window variant", xcode, []string{"STROM_NATIVE=0"}, false, "STROM_NATIVE"},
		{"swiftc instead of xcodebuild", xcode, []string{"STROM_XCODEBUILD=0"}, false, "STROM_XCODEBUILD"},
		{"Command Line Tools only", clt, nil, false, "full Xcode"},
	} {
		out, ok := releaseGate(t, c.stubs, "strom_release_env_check", c.env...)
		if ok != c.ok || !strings.Contains(out, c.says) {
			t.Errorf("environment %s: ok=%v %q", c.name, ok, out)
		}
	}

	// the built app: lipo reads the architectures from <file>.archs
	stubs := t.TempDir()
	writeExec(t, filepath.Join(stubs, "lipo"), "#!/bin/sh\n[ \"$1\" = -archs ] && cat \"$2.archs\"\n")
	const refuses = "#!/bin/sh\necho 'strom: agents (MCP) are not part of this build of Strom' >&2\nexit 2\n"
	app := func(shell, engine string, intents, camera bool, server string) string {
		a := filepath.Join(t.TempDir(), "Strom.app")
		writeExec(t, filepath.Join(a, "Contents", "MacOS", "Strom"), "#!/bin/sh\n")
		writeExec(t, filepath.Join(a, "Contents", "MacOS", "Strom.archs"), shell+"\n")
		writeExec(t, filepath.Join(a, "Contents", "MacOS", "strom-server"), server)
		writeExec(t, filepath.Join(a, "Contents", "MacOS", "strom-server.archs"), engine+"\n")
		plist := "<plist><dict><key>CFBundleExecutable</key><string>Strom</string>"
		if camera {
			plist += "<key>NSCameraUsageDescription</key><string>Pilot</string>"
		}
		writeExec(t, filepath.Join(a, "Contents", "Info.plist"), plist+"</dict></plist>\n")
		if intents {
			os.MkdirAll(filepath.Join(a, "Contents", "Resources", "Metadata.appintents"), 0o755)
		}
		return a
	}
	const both = "x86_64 arm64"
	// this build's own engine (the test binary running main()): refused when
	// the tests run with the experimental ldflags
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	thisEngine := "#!/bin/sh\nSTROM_RUN_MAIN=1 exec " + shQuote(self) + " -- \"$@\"\n"
	thisSays := ""
	if fsapi.Experimental() {
		thisSays = "agents"
	}
	for _, c := range []struct {
		name string
		app  string
		ok   bool
		says string
	}{
		{"universal, Shortcuts, normal", app(both, both, true, false, refuses), true, ""},
		{"window app for Apple silicon only", app("arm64", both, true, false, refuses), false, "Strom is not universal"},
		{"engine for Intel only", app(both, "x86_64", true, false, refuses), false, "strom-server is not universal"},
		{"no Shortcuts actions", app(both, both, false, false, refuses), false, "Shortcuts"},
		{"asks for the camera", app(both, both, true, true, refuses), false, "experimental"},
		{"engine serves agents", app(both, both, true, false, "#!/bin/sh\ncat >/dev/null\nexit 0\n"), false, "agents"},
		{"this build's engine", app(both, both, true, false, thisEngine), !fsapi.Experimental(), thisSays},
	} {
		out, ok := releaseGate(t, stubs, "strom_release_bundle_check "+shQuote(c.app))
		if ok != c.ok || !strings.Contains(out, c.says) {
			t.Errorf("app %s: ok=%v %q", c.name, ok, out)
		}
	}
}
