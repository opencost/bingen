package generator

import (
	"testing"

	"github.com/opencost/bingen/internal/types"
)

func TestContextFactoryNilOptions(t *testing.T) {
	ctx := NewGeneratorContextFactory(ErrorHandler).NewContext(nil)

	if ctx.IsStreamable() || ctx.IsStringTable() || ctx.IsPreProcess() || ctx.IsPostProcess() || ctx.IsMigration() {
		t.Fatal("a context built without options must not enable any feature")
	}
	if got := ctx.VersionSetConst(); got != "CodecVersion" {
		t.Fatalf("VersionSetConst = %q, want CodecVersion", got)
	}
}

func TestContextFlagsFollowOptions(t *testing.T) {
	ctx := NewGeneratorContextFactory(ErrorHandler).NewContext(&types.GenerateTypeOpts{
		SetName:               "widgets",
		IsStreamable:          true,
		IsGenerateStringTable: true,
		IsPreProcess:          true,
		IsPostProcess:         true,
		IsMigration:           true,
	})

	if !ctx.IsStreamable() || !ctx.IsStringTable() || !ctx.IsPreProcess() || !ctx.IsPostProcess() || !ctx.IsMigration() {
		t.Fatal("expected every feature flag to be enabled")
	}
	if got := ctx.VersionSetConst(); got != "WidgetsCodecVersion" {
		t.Fatalf("VersionSetConst = %q, want WidgetsCodecVersion", got)
	}
}

func TestContextVariableNames(t *testing.T) {
	ctx := NewGeneratorContextFactory(ErrorHandler).NewContext(nil)

	// general variables skip the letters reserved for loops and maps
	if a, b := ctx.NextVar(), ctx.NextVar(); a != "a" || b != "b" {
		t.Fatalf("NextVar = %q then %q, want a then b", a, b)
	}
	if a, b := ctx.NextLoopVar(), ctx.NextLoopVar(); a != "i" || b != "j" {
		t.Fatalf("NextLoopVar = %q then %q, want i then j", a, b)
	}
	if a, b := ctx.NextMapVar(), ctx.NextMapVar(); a != "v" || b != "z" {
		t.Fatalf("NextMapVar = %q then %q, want v then z", a, b)
	}
	if got := ctx.NextOKVar(); got != "okA" {
		t.Fatalf("NextOKVar = %q, want okA", got)
	}
	if got := ctx.NextErrVar(); got != "errA" {
		t.Fatalf("NextErrVar = %q, want errA", got)
	}
	if got := ctx.NextErrVar(); got != "errB" {
		t.Fatalf("second NextErrVar = %q, want errB", got)
	}
}

func TestContextErrorHandlers(t *testing.T) {
	ctx := NewGeneratorContextFactory(ErrorHandler).NewContext(&types.GenerateTypeOpts{SetName: "x", IsStreamable: true})

	if got := ctx.HandleError("err"); got != "return err" {
		t.Fatalf("HandleError = %q, want %q", got, "return err")
	}

	streaming := ctx.WithErrorHandler(StreamErrorHandler)
	if got, want := streaming.HandleError("err"), "stream.err = err\nreturn\n"; got != want {
		t.Fatalf("streaming HandleError = %q, want %q", got, want)
	}

	// the copy keeps the original's configuration, and the original is untouched
	if !streaming.IsStreamable() || streaming.VersionSetConst() != ctx.VersionSetConst() {
		t.Fatal("WithErrorHandler must preserve the context configuration")
	}
	if got := ctx.HandleError("e"); got != "return e" {
		t.Fatalf("original HandleError changed to %q", got)
	}
}
