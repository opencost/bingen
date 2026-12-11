package main

import (
	"flag"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const validFixture = `package widgets

// @bingen:generate:Widget

type Widget struct {
	Name  string
	Count int
}
`

const invalidFixture = `package widgets

// @bingen:set[name=One]
// @bingen:set[name=Two]

type Widget struct {
	Name string
}
`

// writeFixture creates a directory holding a single source file and returns the directory.
func writeFixture(t *testing.T, src string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(src), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return dir
}

// captureStderr redirects os.Stderr into a file for the duration of fn and returns what was written.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	f, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatalf("create stderr capture: %v", err)
	}
	defer f.Close()

	orig := os.Stderr
	os.Stderr = f
	defer func() { os.Stderr = orig }()

	fn()

	out, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("read stderr capture: %v", err)
	}
	return string(out)
}

// runMain executes main() in-process with the given command line, restoring all global
// state it touches (os.Args, flags, flag.Usage and the log configuration) afterwards.
func runMain(t *testing.T, args ...string) string {
	t.Helper()

	origArgs, origUsage := os.Args, flag.Usage
	origFlags, origPrefix := log.Flags(), log.Prefix()
	t.Cleanup(func() {
		os.Args, flag.Usage = origArgs, origUsage
		log.SetFlags(origFlags)
		log.SetPrefix(origPrefix)
		*packageName, *buffer, *version = "", DefaultBufferPackage, 1
	})

	*packageName, *buffer, *version = "", DefaultBufferPackage, 1
	os.Args = append([]string{"bingen"}, args...)

	return captureStderr(t, main)
}

func codecPath(dir string) string {
	return filepath.Join(dir, "widgets_codecs.go")
}

func TestMainGeneratesCodecsForDirectory(t *testing.T) {
	dir := writeFixture(t, validFixture)

	stderr := runMain(t, "-package", "widgets", dir)

	src, err := os.ReadFile(codecPath(dir))
	if err != nil {
		t.Fatalf("expected generated codecs: %v", err)
	}
	if !strings.Contains(string(src), "func (target *Widget) MarshalBinary()") {
		t.Fatal("generated codecs do not contain the Widget marshaller")
	}
	if strings.Contains(stderr, "DEPRECATED") {
		t.Fatalf("the default buffer package must not warn, got: %s", stderr)
	}
}

func TestMainReplacesExistingCodecs(t *testing.T) {
	dir := writeFixture(t, validFixture)
	if err := os.WriteFile(codecPath(dir), []byte("// stale"), 0o600); err != nil {
		t.Fatalf("write stale codecs: %v", err)
	}

	runMain(t, "-package", "widgets", dir)

	src, err := os.ReadFile(codecPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "// stale") {
		t.Fatal("the stale codec file was not replaced")
	}
}

func TestMainDefaultsToCurrentDirectory(t *testing.T) {
	dir := writeFixture(t, validFixture)
	t.Chdir(dir)

	runMain(t, "-package", "widgets")

	if _, err := os.Stat(codecPath(dir)); err != nil {
		t.Fatalf("expected codecs in the working directory: %v", err)
	}
}

func TestMainAcceptsFileArguments(t *testing.T) {
	dir := writeFixture(t, validFixture)

	runMain(t, "-package", "widgets", filepath.Join(dir, "widgets.go"))

	if _, err := os.Stat(codecPath(dir)); err != nil {
		t.Fatalf("expected codecs next to the named file: %v", err)
	}
}

func TestMainWarnsAboutDeprecatedBufferFlag(t *testing.T) {
	dir := writeFixture(t, validFixture)

	stderr := runMain(t, "-package", "widgets", "-buffer", "example.com/other/util", "-version", "3", dir)

	if !strings.Contains(stderr, "DEPRECATED") || !strings.Contains(stderr, "example.com/other/util") {
		t.Fatalf("expected a deprecation warning naming the buffer package, got: %s", stderr)
	}
	// the flag is ignored, so generation still succeeds
	if _, err := os.Stat(codecPath(dir)); err != nil {
		t.Fatalf("expected codecs despite the deprecated flag: %v", err)
	}
}

func TestMainReportsAnnotationErrors(t *testing.T) {
	dir := writeFixture(t, invalidFixture)

	stderr := runMain(t, "-package", "widgets", dir)

	if !strings.Contains(stderr, "Failed to parse @bingen annotations") {
		t.Fatalf("expected an annotation error on stderr, got: %s", stderr)
	}
	if _, err := os.Stat(codecPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("no codecs should be written on failure, stat err = %v", err)
	}
}

func TestUsagePrintsFlags(t *testing.T) {
	stderr := captureStderr(t, Usage)

	for _, want := range []string{"Usage of bingen", "-package", "-version", "-buffer"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("usage output is missing %q, got: %s", want, stderr)
		}
	}
}

func TestIsDirectory(t *testing.T) {
	dir := writeFixture(t, validFixture)

	if !isDirectory(dir) {
		t.Fatal("isDirectory(dir) = false")
	}
	if isDirectory(filepath.Join(dir, "widgets.go")) {
		t.Fatal("isDirectory(file) = true")
	}
}

func TestFileExists(t *testing.T) {
	dir := writeFixture(t, validFixture)

	if !fileExists(filepath.Join(dir, "widgets.go")) {
		t.Fatal("fileExists(file) = false")
	}
	if fileExists(dir) {
		t.Fatal("fileExists(directory) = true, want false")
	}
	if fileExists(filepath.Join(dir, "missing.go")) {
		t.Fatal("fileExists(missing) = true")
	}
}

// TestMainExitPaths re-runs the test binary as bingen to cover the paths that call os.Exit.
func TestMainExitPaths(t *testing.T) {
	if os.Getenv("BINGEN_TEST_SUBPROCESS") == "1" {
		args := os.Args
		for i, a := range args {
			if a == "--" {
				os.Args = append([]string{"bingen"}, args[i+1:]...)
				break
			}
		}
		main()
		os.Exit(0)
	}

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStderr string
	}{
		{"missing package flag", nil, 2, "Usage of bingen"},
		{"nonexistent target", []string{"-package", "widgets", filepath.Join(t.TempDir(), "nope")}, 1, "bingen:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestMainExitPaths$", "--"}, tt.args...)...)
			cmd.Env = append(os.Environ(), "BINGEN_TEST_SUBPROCESS=1")
			out, err := cmd.CombinedOutput()

			exitErr, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("expected a non-zero exit, got err = %v, output: %s", err, out)
			}
			if exitErr.ExitCode() != tt.wantCode {
				t.Fatalf("exit code = %d, want %d, output: %s", exitErr.ExitCode(), tt.wantCode, out)
			}
			if !strings.Contains(string(out), tt.wantStderr) {
				t.Fatalf("output = %s, want it to contain %q", out, tt.wantStderr)
			}
		})
	}
}
