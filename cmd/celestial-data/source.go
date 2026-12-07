package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/web"
	"github.com/janearc/puzzlemouth/pzm"
)

// sourcePage describes the primary source and its recorded output.
const sourcePage = "Fetches einstein-1905-moving-bodies by name. " +
	"With --into it keeps the paper and FETCHED.md in a new subfolder."

// Identity of the primary text and the edition used by Celestial.
const (
	einsteinKey = "einstein-1905-moving-bodies"
	einsteinPDF = "einstein-1905-english.pdf"
	einsteinURL = "https://sites.pitt.edu/~jdnorton/teaching/" +
		"Einstein_graduate/pdfs/Einstein_STR_1905_English.pdf"
	einsteinDOI = "10.1002/andp.19053221004"
)

// sourceVerb fetches the selected source or shows the planned bundle.
func (tool command) sourceVerb(call pzm.Call) error {
	words := call.Args()
	if len(words) != oneWord || words[first] != einsteinKey {
		return celestialdata.Refuse("source takes %s", einsteinKey)
	}
	into := call.Value("into")
	if into == "" {
		return celestialdata.Refuse("source needs --into")
	}
	home := filepath.Join(into, einsteinKey)
	if call.DryRun() {
		_, err := fmt.Fprintln(call.Out(), "would fetch", home)
		return err
	}
	revision, err := sourceRevision()
	if err != nil {
		return err
	}
	get := tool.get
	if get == nil {
		get, err = tool.client()
		if err != nil {
			return err
		}
	}
	if err := fetchEinstein(get, into, revision); err != nil {
		return err
	}
	_, err = fmt.Fprintln(call.Out(), "fetched", home)
	return err
}

// sourceRevision requires an identifiable build for the fetch receipt.
func sourceRevision() (string, error) {
	if info, ok := debug.ReadBuildInfo(); ok {
		var revision string
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				revision = setting.Value
			case "vcs.modified":
				if setting.Value == "true" {
					return "", celestialdata.Refuse("build from a clean tree")
				}
			}
		}
		if revision != "" {
			return revision, nil
		}
	}
	if build != "" && build != "dev" {
		return build, nil
	}
	return "", celestialdata.Refuse("build with game to record the revision")
}

// fetchEinstein publishes the complete bundle only after both files exist.
func fetchEinstein(get web.Web, into, revision string) error {
	home := filepath.Join(into, einsteinKey)
	_, err := os.Lstat(home)
	if err == nil {
		return celestialdata.Refuse("%s is already there", home)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(into, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(into, "."+einsteinKey+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := saveEinstein(get, stage, into, revision); err != nil {
		return err
	}
	return os.Rename(stage, home)
}

// saveEinstein downloads through the archive adapter and records the bytes.
func saveEinstein(get web.Web, stage, into, revision string) error {
	archive, err := celestialdata.NewAdapter("pitt-einstein", get)
	if err != nil {
		return err
	}
	product, err := archive.Product(einsteinDOI, einsteinPDF, einsteinURL,
		celestialdata.Unsized, "On the Electrodynamics of Moving Bodies")
	if err != nil {
		return err
	}
	file, err := celestialdata.Fetch(archive.Web(), product, stage)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(raw, []byte(pdfMark)) {
		return celestialdata.Refuse("the archive did not return a PDF")
	}
	return writeEinsteinReceipt(stage, into, revision, raw)
}

// writeEinsteinReceipt records where these particular bytes came from.
func writeEinsteinReceipt(stage, into, revision string, raw []byte) error {
	receipt := fmt.Sprintf(`# Einstein 1905

- Fetched (UTC): %s
- Command: celestial-data source %s --into %q
- Adapter: celestial-data/pitt-einstein at %s
- Archive request: GET %s
- Publication DOI: %s
- Purpose: check the spherical light wave in section 3.
- Used by: Celestial lightcone/lightcone.go and research/sources.yaml.
- Retained at: cited-sources/%s/%s
- SHA-256: %x
- Bytes: %d
`, time.Now().UTC().Format(time.RFC3339), einsteinKey, into, revision,
		einsteinURL, einsteinDOI, einsteinKey, einsteinPDF, sha256.Sum256(raw),
		len(raw))
	return os.WriteFile(filepath.Join(stage, "FETCHED.md"),
		[]byte(receipt), 0o644)
}
