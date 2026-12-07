package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Example_source shows the retained bundle's path without fetching.
func Example_source() {
	out, _, _ := ran(command{}, "source", einsteinKey, "--into", "sources",
		"--dry-run")
	fmt.Print(out)
	// Output:
	// would fetch sources/einstein-1905-moving-bodies
}

// TestEinsteinFetchRecordsBytes checks both files and refuses a repeat.
func TestEinsteinFetchRecordsBytes(t *testing.T) {
	const pdf = "%PDF-1.7\nfixture"
	const revision = "test-revision"
	into := t.TempDir()
	get := quiet(t)
	get.EXPECT().Get(einsteinURL).Return(io.NopCloser(strings.NewReader(pdf)),
		int64(len(pdf)), nil)
	if err := fetchEinstein(get, into, revision); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(into, einsteinKey)
	raw, err := os.ReadFile(filepath.Join(home, einsteinPDF))
	if err != nil || string(raw) != pdf {
		t.Fatalf("paper: %q, %v", raw, err)
	}
	receipt, err := os.ReadFile(filepath.Join(home, "FETCHED.md"))
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("SHA-256: %x", sha256.Sum256(raw))
	for _, want := range []string{revision, einsteinDOI, einsteinURL, digest} {
		if !strings.Contains(string(receipt), want) {
			t.Errorf("receipt is missing %q", want)
		}
	}
	if err := fetchEinstein(get, into, revision); err == nil {
		t.Fatal("a second fetch replaced the bundle")
	}
}

// TestEinsteinRejectsAnArchiveErrorPage checks that no file is retained.
func TestEinsteinRejectsAnArchiveErrorPage(t *testing.T) {
	const page = "<html>unavailable</html>"
	into := t.TempDir()
	get := quiet(t)
	get.EXPECT().Get(einsteinURL).Return(io.NopCloser(strings.NewReader(page)),
		int64(len(page)), nil)
	if err := fetchEinstein(get, into, "test-revision"); err == nil {
		t.Fatal("the error page was accepted")
	}
	entries, err := os.ReadDir(into)
	if err != nil || len(entries) != 0 {
		t.Fatalf("incomplete bundle left behind: %v, %v", entries, err)
	}
}
