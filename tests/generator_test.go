package test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/opencost/bingen/internal/generator/golang"
	javagen "github.com/opencost/bingen/internal/generator/java"
	"github.com/opencost/bingen/internal/types"
)

var (
	findTestDir sync.Once
	testDir     string
)

func getTestDir() string {
	findTestDir.Do(func() {
		// Start with current working directory
		wd, err := os.Getwd()
		if err != nil {
			return
		}

		tDir := filepath.Join(wd, "tests")
		if dirExists(tDir) {
			testDir = tDir
			return
		}

		dirs := strings.Split(wd, "/")
		if dirs[len(dirs)-1] == "tests" {
			testDir = wd
			return
		}

		for i := len(dirs); i >= 0; i-- {

			tDir := filepath.Join(filepath.Join(dirs[:i]...), "tests")
			if dirExists(tDir) {
				testDir = tDir
				return
			}
		}

		testDir = ""
	})
	return testDir
}

const (
	V          uint8  = uint8(16)
	BinGenUtil string = "github.com/opencost/bingen/pkg/util"
)

func fileExists(file string) bool {
	stat, err := os.Stat(file)
	if err != nil {
		return false
	}

	return !stat.IsDir()
}

func dirExists(dir string) bool {
	stat, err := os.Stat(dir)
	if err != nil {
		return false
	}

	return stat.IsDir()
}

// basic generator run providing a directory and package
func runGenerator(dir string, pkg string) error {
	codecPath := path.Join(dir, fmt.Sprintf("%s_codecs.go", pkg))
	if fileExists(codecPath) {
		os.Remove(codecPath)
	}

	tc, err := types.LoadTypes(dir, pkg, V)
	if err != nil {
		return err
	}

	golang.Generate(dir, pkg, BinGenUtil, tc)
	return nil
}

func runJavaGenerator(dir string, pkg string) error {
	codecPath := filepath.Join(dir, "java")
	_ = os.RemoveAll(codecPath)

	tc, err := types.LoadTypes(dir, pkg, V)
	if err != nil {
		return err
	}

	conf, err := javagen.FromConfig(pkg, map[string]string{
		javagen.OptBasePackage: "com.opencost",
		javagen.OptOutputDir:   codecPath,
	})
	if err != nil {
		return err
	}

	conf.GoPackage = pkg

	return javagen.Generate(dir, tc, conf)
}

func TestGenerateAliasBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "aliases"), "aliases")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateAliasDefaultBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "aliasdefault"), "aliasdefault")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateNestedBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "nested"), "nested")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateAliasStructBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "aliasstruct"), "aliasstruct")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateAliasHookBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "aliashook"), "aliashook")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateContainerBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "container"), "container")
	if err != nil {
		t.Errorf("Failed to generate container pkg: %s", err)
	}

	err = runGenerator(filepath.Join(td, "containerv2"), "containerv2")
	if err != nil {
		t.Errorf("Failed to generated container-v2: %s", err)
	}
}

func TestGenerateOpencostBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "opencost"), "opencost")
	if err != nil {
		t.Errorf("\n%s", err)
	}

	err = runJavaGenerator(filepath.Join(td, "opencost"), "opencost")
	if err != nil {
		t.Errorf("\n%s", err)
	}
}

func TestGenerateFailingBinCodecs(t *testing.T) {
	td := getTestDir()

	err := runGenerator(filepath.Join(td, "failing"), "failing")
	t.Logf("\n%s", err)

	if err == nil {
		t.Errorf("Expected Failures, but completed successfully.")
	}
}

// TestGeneratedCodecs_NoAddressOfDeref guards the generated Go against &*p (and
// &(*p)), which staticcheck reports as SA4001: the address of a dereference
// must be emitted as the pointer itself.
func TestGeneratedCodecs_NoAddressOfDeref(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(getTestDir(), "*", "*_codecs.go"))
	if err != nil {
		t.Fatalf("glob codecs: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no generated codecs found")
	}

	addrOfDeref := regexp.MustCompile(`&\(*\*`)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if addrOfDeref.MatchString(line) {
				t.Errorf("%s:%d: address of a dereference: %s", filepath.Base(file), i+1, strings.TrimSpace(line))
			}
		}
	}
}

func TestImportFromPath(t *testing.T) {
	const FullPath = "github.com/opencost/opencost-special-path/pkg/opencost"
	ip := types.ImportFromPath(FullPath)
	if ip.Name != "opencost" {
		t.Errorf("Expected opencost, got %s", ip.Name)
	}
	if ip.Path != FullPath {
		t.Errorf("Expected %s, got %s", FullPath, ip.Path)
	}

	const ShortPath = "opencost"
	ip = types.ImportFromPath(ShortPath)
	if ip.Name != "opencost" {
		t.Errorf("Expected opencost, got %s", ip.Name)
	}
	if ip.Path != ShortPath {
		t.Errorf("Expected %s, got %s", ShortPath, ip.Path)
	}
}
