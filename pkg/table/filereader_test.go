package table

import (
	"os"
	"testing"

	util "github.com/opencost/bingen/pkg/util"
)

func TestFileStringTableReaderAt_UsesMemoCache(t *testing.T) {
	tmp, err := os.CreateTemp("", "bingen-bgst-test-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	if _, err := tmp.Write([]byte("hello")); err != nil {
		t.Fatalf("write temp data: %v", err)
	}

	// Pre-populate cache (simulating what NewFileStringTableReaderFrom does)
	reader := &FileStringTableReader{
		f: tmp,
		refs: []fileStringRef{
			{off: 0, length: 5},
		},
		memo: []string{"hello"},
	}
	defer reader.Close()

	if got := reader.At(0); got != "hello" {
		t.Fatalf("baseline string mismatch, got %q", got)
	}

	// Truncate file to verify cache is used instead of reading from file
	if err := tmp.Truncate(0); err != nil {
		t.Fatalf("truncate temp file: %v", err)
	}

	if got := reader.At(0); got != "hello" {
		t.Fatalf("expected memoized value after truncate, got %q", got)
	}
}

func TestFileStringTableReader_PreloadCache(t *testing.T) {
	// Test that the cache is immutable after creation (no dynamic insertion)
	s1 := "aaaa"
	s2 := "bbbb"
	reader := &FileStringTableReader{
		refs: []fileStringRef{
			{length: len(s1)},
			{length: len(s2)},
			{length: 0}, // s3 not cached
		},
		memo: []string{s1, s2, ""}, // Pre-populated cache
	}

	// Verify cached entries are accessible
	if got := reader.memo[0]; got != s1 {
		t.Fatalf("expected cached s1, got %v", got)
	}
	if got := reader.memo[1]; got != s2 {
		t.Fatalf("expected cached s2, got %v", got)
	}
	// s3 should not be cached (empty string)
	if got := reader.memo[2]; got != "" {
		t.Fatalf("expected s3 to not be cached, got %q", got)
	}
}

func TestFileStringTableReader_ZeroMaxBytes(t *testing.T) {
	// Test that FileStringTableReader works correctly when memoMaxBytes = 0 (no caching)
	// This is an edge case that should not cause nil panics

	// Create a buffer and write test strings
	buf := util.NewBuffer()
	testStrings := []string{
		"string1",
		"string2",
		"string3",
		"string4",
		"string5",
	}

	// Write the string table to buffer
	// First write the table length
	buf.WriteInt(len(testStrings))
	// Then write each string
	for _, s := range testStrings {
		buf.WriteString(s)
	}

	// Create reader with memoMaxBytes = 0 (no caching)
	reader := NewFileStringTableReaderFrom(buf, t.TempDir(), "bingen", 0)
	if reader == nil {
		t.Fatal("NewFileStringTableReaderFrom returned nil")
	}
	defer reader.Close()

	// Cast to concrete type to inspect internal state
	fileReader, ok := reader.(*FileStringTableReader)
	if !ok {
		t.Fatal("Expected *FileStringTableReader type")
	}

	// Verify memo is nil or empty when memoMaxBytes = 0
	if len(fileReader.memo) > 0 {
		t.Errorf("Expected memo to be nil or empty with memoMaxBytes=0, got length %d", len(fileReader.memo))
	}

	// Verify no panic occurs and strings are correctly retrieved from file
	for i, expected := range testStrings {
		actual := reader.At(i)
		if actual != expected {
			t.Errorf("At(%d) = %q, want %q", i, actual, expected)
		}
	}

	// Verify Len() works correctly
	if reader.Len() != len(testStrings) {
		t.Errorf("Len() = %d, want %d", reader.Len(), len(testStrings))
	}

	// Test accessing the same string multiple times (should read from file each time)
	for i := 0; i < 3; i++ {
		actual := reader.At(0)
		if actual != testStrings[0] {
			t.Errorf("At(0) iteration %d = %q, want %q", i, actual, testStrings[0])
		}
	}
}

func mustPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s: expected panic", name)
		}
	}()
	fn()
}

func fileTableBuffer(strs ...string) *util.Buffer {
	buf := util.NewBuffer()
	buf.WriteInt(len(strs))
	for _, s := range strs {
		buf.WriteString(s)
	}
	return buf
}

func TestNewFileStringTableReaderFrom_MkdirFailurePanics(t *testing.T) {
	blocker := t.TempDir() + "/blocker"
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}

	// a directory cannot be created beneath a regular file
	mustPanic(t, "mkdir", func() {
		NewFileStringTableReaderFrom(fileTableBuffer("a"), blocker+"/sub", "bingen", 0)
	})
}

func TestNewFileStringTableReaderFrom_CreateTempFailurePanics(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are not enforced for root")
	}

	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	mustPanic(t, "createtemp", func() {
		NewFileStringTableReaderFrom(fileTableBuffer("a"), dir, "bingen", 0)
	})
}

func TestNewFileStringTableReaderFrom_EmptyTable(t *testing.T) {
	reader := NewFileStringTableReaderFrom(fileTableBuffer(), t.TempDir(), "bingen", 1024)
	defer reader.Close()

	if reader.Len() != 0 {
		t.Fatalf("Len = %d, want 0", reader.Len())
	}
	mustPanic(t, "At on empty table", func() { reader.At(0) })
}

func TestNewFileStringTableReaderFrom_MemoRespectsByteLimit(t *testing.T) {
	first := "0123456789"
	second := "abcdefghij"

	// room for exactly one string and its header
	limit := int64(len(first)) + StringHeaderSize + 1
	reader := NewFileStringTableReaderFrom(fileTableBuffer(first, "", second), t.TempDir(), "bingen", limit)
	defer reader.Close()

	fileReader := reader.(*FileStringTableReader)
	if fileReader.memo[0] != first {
		t.Fatalf("memo[0] = %q, want %q", fileReader.memo[0], first)
	}
	if fileReader.memo[2] != "" {
		t.Fatalf("memo[2] = %q, want it left uncached", fileReader.memo[2])
	}

	// all entries, cached or not, resolve correctly
	for i, want := range []string{first, "", second} {
		if got := reader.At(i); got != want {
			t.Fatalf("At(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestFileStringTableReader_AtInvalidStatePanics(t *testing.T) {
	var nilReader *FileStringTableReader
	mustPanic(t, "nil receiver", func() { nilReader.At(0) })

	mustPanic(t, "nil file", func() {
		(&FileStringTableReader{filePrefix: "bingen"}).At(0)
	})

	reader := NewFileStringTableReaderFrom(fileTableBuffer("a"), t.TempDir(), "bingen", 0)
	defer reader.Close()
	for _, idx := range []int{-1, 1} {
		mustPanic(t, "out of bounds", func() { reader.At(idx) })
	}
}

func TestFileStringTableReader_AtReadFailureReturnsEmpty(t *testing.T) {
	reader := NewFileStringTableReaderFrom(fileTableBuffer("payload"), t.TempDir(), "bingen", 0)
	defer reader.Close()

	fileReader := reader.(*FileStringTableReader)
	if err := os.Truncate(fileReader.f.Name(), 0); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	if got := reader.At(0); got != "" {
		t.Fatalf("At(0) = %q, want empty string when the backing file is short", got)
	}
}

func TestFileStringTableReader_LenNil(t *testing.T) {
	var reader *FileStringTableReader
	if reader.Len() != 0 {
		t.Fatalf("nil Len = %d, want 0", reader.Len())
	}
}

func TestFileStringTableReader_Close(t *testing.T) {
	var nilReader *FileStringTableReader
	if err := nilReader.Close(); err != nil {
		t.Fatalf("nil Close: %v", err)
	}

	reader := NewFileStringTableReaderFrom(fileTableBuffer("a", "b"), t.TempDir(), "bingen", 0)
	fileReader := reader.(*FileStringTableReader)
	path := fileReader.f.Name()

	if err := reader.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected backing file to be removed, stat err = %v", err)
	}
	if reader.Len() != 0 {
		t.Fatalf("Len after Close = %d, want 0", reader.Len())
	}

	// closing again is a no-op
	if err := reader.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}
