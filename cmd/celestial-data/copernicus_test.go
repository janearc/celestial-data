package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/celestial-data/copernicus"
	"github.com/janearc/celestial-data/mocks"
	"go.uber.org/mock/gomock"
)

// The tiles these tests ask for, and the body each is given.
var (
	ligurian = copernicus.Tile{South: 44, West: 9}
	westward = copernicus.Tile{South: 22, West: 113}
	eastward = copernicus.Tile{South: 22, West: 114}
)

// tileBody is what a test's bucket gives for a tile: a few bytes.
const tileBody = "not a real tile, only bytes"

// A dry run names each tile it would fetch and where it would put it. It
// asks nothing of the bucket and writes nothing.
func Example_copernicusDem() {
	fmt.Print(said("copernicus-dem", "--point", "44.3,9.2", "--into",
		"ground", "--dry-run"))
	// Output:
	// would fetch https://copernicus-dem-30m.s3.amazonaws.com/Copernicus_DSM_COG_10_N44_00_E009_00_DEM/Copernicus_DSM_COG_10_N44_00_E009_00_DEM.tif
	//     into ground/Copernicus_DSM_COG_10_N44_00_E009_00_DEM.tif
}

// givingSize has the mock bucket give a tile's size.
func givingSize(get *mocks.MockWeb, tile copernicus.Tile) {
	get.EXPECT().Head(tile.URL()).Return(int64(len(tileBody)), nil)
}

// givingBytes has the mock bucket give a tile's bytes, whole.
func givingBytes(get *mocks.MockWeb, tile copernicus.Tile) {
	get.EXPECT().Get(tile.URL()).Return(
		io.NopCloser(strings.NewReader(tileBody)),
		int64(len(tileBody)), nil)
}

// recordOf is the FETCHED.md a folder holds.
func recordOf(t *testing.T, folder string) string {
	t.Helper()
	record, err := os.ReadFile(filepath.Join(folder, "FETCHED.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(record)
}

// A tile comes home, and beside it FETCHED.md says what was asked, the
// tile's bytes and sha256, the licence and the attribution.
func TestCopernicusDemBringsTheTileAndRecordsIt(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	givingSize(get, ligurian)
	givingBytes(get, ligurian)
	folder := t.TempDir()
	out, errs, code := ran(through(t, get), "copernicus-dem", "--point",
		"44.3,9.2", "--into", folder)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(tileBody)))
	record := recordOf(t, folder)
	if code != exitOK || !strings.Contains(out, "sha256 "+sum) {
		t.Fatalf("exit %d, said %q, errors %q", code, out, errs)
	}
	for _, want := range []string{"point latitude,longitude 44.3,9.2",
		"Tiles: N44 E009", ligurian.URL(), "Status: completed",
		fmt.Sprintf("%d bytes; SHA256 %s.", len(tileBody), sum),
		copernicus.By, copernicus.Licence()} {
		if !strings.Contains(record, want) {
			t.Errorf("record lacks %q:\n%s", want, record)
		}
	}
	if _, err := os.Stat(filepath.Join(folder, ligurian.File())); err != nil {
		t.Errorf("no tile: %v", err)
	}
}

// Anti-test: a tile the bucket withholds is said not to be public, by
// name, in the words of the refusal, and the record says it was not
// fetched. Nothing is asked for it and no file is made. A 403 is not the
// host asking us to stop: the run's hosts keep no wait for it.
func TestCopernicusDemSaysAWithheldTileIsNotPublic(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusNotFound} {
		tool := askingHosts(t)
		tool.get.EXPECT().Head(ligurian.URL()).Return(int64(0),
			refusal(t, code))
		folder := t.TempDir()
		_, errs, exit := ran(tool.command, "copernicus-dem", "--point",
			"44.3,9.2", "--into", folder)
		if exit != failed || !strings.Contains(errs, "tile N44 E009") ||
			!strings.Contains(errs, "is not public") ||
			strings.Contains(errs, "asked us to stop") ||
			strings.Contains(errs, "--i-mean-it") {
			t.Errorf("%d: exit %d, errors %q", code, exit, errs)
		}
		if !strings.Contains(recordOf(t, folder), "Status: not fetched") {
			t.Errorf("%d: the record does not say it", code)
		}
		if _, err := os.Stat(filepath.Join(folder,
			ligurian.File())); err == nil {
			t.Errorf("%d: a file was made", code)
		}
	}
}

// Anti-test: of two tiles, the one that is not public is said so and the
// other still comes home; the call fails, and no tile stands in for the
// one that is missing.
func TestCopernicusDemBringsWhatIsPublicAndSaysWhatIsNot(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	get.EXPECT().Head(westward.URL()).Return(int64(0),
		refusal(t, http.StatusNotFound))
	givingSize(get, eastward)
	givingBytes(get, eastward)
	folder := t.TempDir()
	_, errs, code := ran(through(t, get), "copernicus-dem", "--bounds",
		"113.5,22.5,114.5,22.8", "--into", folder)
	if code != failed || !strings.Contains(errs, "tile N22 E113") {
		t.Fatalf("exit %d, errors %q", code, errs)
	}
	files, _ := filepath.Glob(filepath.Join(folder, "*.tif"))
	if len(files) != 1 || filepath.Base(files[0]) != eastward.File() {
		t.Errorf("files %v", files)
	}
}

// A tile already there is kept when the record has its sum, and the
// second run fetches no bytes.
func TestCopernicusDemKeepsATileItsRecordVouchesFor(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	get.EXPECT().Head(ligurian.URL()).Return(int64(len(tileBody)),
		nil).Times(2)
	givingBytes(get, ligurian)
	folder := t.TempDir()
	args := []string{"copernicus-dem", "--point", "44.3,9.2", "--into",
		folder}
	ran(through(t, get), args...)
	out, errs, code := ran(through(t, get), args...)
	if code != exitOK || !strings.Contains(out, "already there") {
		t.Errorf("exit %d, said %q, errors %q", code, out, errs)
	}
}

// Anti-test: a tile already there that no record vouches for is refused,
// and left as it was.
func TestCopernicusDemRefusesATileNoRecordVouchesFor(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	givingSize(get, ligurian)
	folder := t.TempDir()
	stray := filepath.Join(folder, ligurian.File())
	if err := os.WriteFile(stray, []byte(tileBody), 0600); err != nil {
		t.Fatal(err)
	}
	_, errs, code := ran(through(t, get), "copernicus-dem", "--point",
		"44.3,9.2", "--into", folder)
	if code != failed ||
		!strings.Contains(errs, "no matching transfer record") {
		t.Errorf("exit %d, errors %q", code, errs)
	}
}

// Anti-test: a call that names no folder, no place, two places, a place
// that is not on Earth, a most out of range or a stray word is refused
// before anything is asked.
func TestCopernicusDemRefusesWhatIsNotAskedForWell(t *testing.T) {
	for _, row := range []struct {
		args []string
		why  string
	}{
		{[]string{"--point", "44,9"}, "needs --into"},
		{[]string{"--into", "x"}, "needs one place"},
		{[]string{"--into", "x", "--point", "44,9", "--bounds",
			"9,44,10,45"}, "needs one place"},
		{[]string{"--into", "x", "--point", "95,9"}, "needs one place"},
		{[]string{"--into", "x", "--point", "north,9"},
			"invalid coordinate"},
		{[]string{"--into", "x", "--bounds", "9,44"}, "expected 4"},
		{[]string{"--into", "x", "--bounds", "0,0,4,4"}, "16 tiles"},
		{[]string{"--into", "x", "--point", "44,9", "--most", "0"},
			"needs a positive integer"},
		{[]string{"--into", "x", "--point", "44,9", "stray"},
			"needs --into and no arguments"},
	} {
		get := mocks.NewMockWeb(gomock.NewController(t))
		_, errs, code := ran(through(t, get), append([]string{
			"copernicus-dem"}, row.args...)...)
		if code != failed || !strings.Contains(errs, row.why) {
			t.Errorf("%v: exit %d, errors %q", row.args, code, errs)
		}
	}
}

// Anti-test: a dry run makes no folder, so it leaves no record.
func TestCopernicusDemDryRunWritesNothing(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "absent")
	_, errs, code := ran(through(t, quiet(t)), "copernicus-dem",
		"--point", "44.3,9.2", "--into", folder, "--dry-run")
	if _, err := os.Stat(folder); code != exitOK || !os.IsNotExist(err) {
		t.Errorf("exit %d, errors %q, folder %v", code, errs, err)
	}
}

// The verb takes the override every verb that asks a host takes.
func TestCopernicusDemTakesTheSwitch(t *testing.T) {
	if help := helpOf(t, "copernicus-dem"); !strings.Contains(help,
		"--i-mean-it") || !strings.Contains(help, "--point") {
		t.Errorf("%q", help)
	}
}
