package copernicus_test

import (
	"bytes"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	celestialdata "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/copernicus"
	"github.com/janearc/celestial-data/mocks"
	"github.com/janearc/celestial-data/web"
	"go.uber.org/mock/gomock"
)

// The three tiles the first fetches asked for, by their corners.
var (
	liguria  = copernicus.Tile{South: 44, West: 9}
	shenzhen = copernicus.Tile{South: 22, West: 114}
	shekou   = copernicus.Tile{South: 22, West: 113}
)

// shortWait is how long a test's own server is given, in seconds.
const shortWait = time.Second

// The sizes the tests give a tile and its body.
const (
	someBytes = 64 // defined: a body small enough to read in a test
	extraBy   = 10 // defined: bytes a body runs over what was probed
)

// The tiles are named as the bucket names them, in both hemispheres and
// at the edges of the grid.
func TestTilesAreNamedAsTheBucketNamesThem(t *testing.T) {
	for _, row := range []struct {
		tile      copernicus.Tile
		corner    string
		bucketKey string
	}{
		{liguria, "N44 E009", "Copernicus_DSM_COG_10_N44_00_E009_00_DEM"},
		{shenzhen, "N22 E114", "Copernicus_DSM_COG_10_N22_00_E114_00_DEM"},
		{shekou, "N22 E113", "Copernicus_DSM_COG_10_N22_00_E113_00_DEM"},
		{
			copernicus.Tile{South: -1, West: -1},
			"S01 W001",
			"Copernicus_DSM_COG_10_S01_00_W001_00_DEM",
		},
		{
			copernicus.Tile{},
			"N00 E000",
			"Copernicus_DSM_COG_10_N00_00_E000_00_DEM",
		},
		{
			copernicus.Tile{South: -90, West: -180},
			"S90 W180",
			"Copernicus_DSM_COG_10_S90_00_W180_00_DEM",
		},
	} {
		if row.tile.String() != row.corner ||
			row.tile.Name() != row.bucketKey ||
			row.tile.File() != row.bucketKey+".tif" {
			t.Errorf("%v: %s %s", row.tile, row.tile, row.tile.Name())
		}
	}
	want := "https://copernicus-dem-30m.s3.amazonaws.com/" +
		"Copernicus_DSM_COG_10_N44_00_E009_00_DEM/" +
		"Copernicus_DSM_COG_10_N44_00_E009_00_DEM.tif"
	if liguria.URL() != want {
		t.Errorf("url %s", liguria.URL())
	}
}

// A point is in one tile, and one on an edge is in the tile that edge is
// the south or west side of. The pole and the last meridian have tiles.
func TestAPointIsInTheTileItStandsIn(t *testing.T) {
	for _, row := range []struct {
		point [2]float64
		tile  copernicus.Tile
	}{
		{[2]float64{44.3, 9.2}, liguria},
		{[2]float64{44, 9}, liguria},
		{[2]float64{-0.5, -0.5}, copernicus.Tile{South: -1, West: -1}},
		{[2]float64{90, 180}, copernicus.Tile{South: 89, West: 179}},
		{[2]float64{-90, -180}, copernicus.Tile{South: -90, West: -180}},
	} {
		tiles, err := copernicus.Find(copernicus.Query{Point: &row.point})
		if err != nil || len(tiles) != 1 || tiles[0] != row.tile {
			t.Errorf("%v: %v, %v", row.point, tiles, err)
		}
	}
}

// A box has every tile it reaches, south to north and west to east, and
// one that ends on a whole degree does not reach the tile beyond.
func TestABoxHasEveryTileItReachesAndNoMore(t *testing.T) {
	across := [4]float64{113.5, 22.2, 114.5, 22.8}
	tiles, err := copernicus.Find(copernicus.Query{Bounds: &across})
	if err != nil || len(tiles) != 2 || tiles[0] != shekou ||
		tiles[1] != shenzhen {
		t.Errorf("across: %v, %v", tiles, err)
	}
	exact := [4]float64{9, 44, 10, 45}
	tiles, err = copernicus.Find(copernicus.Query{Bounds: &exact})
	if err != nil || len(tiles) != 1 || tiles[0] != liguria {
		t.Errorf("exact: %v, %v", tiles, err)
	}
	four := [4]float64{113.5, 22.5, 114.5, 23.5}
	tiles, err = copernicus.Find(copernicus.Query{Bounds: &four})
	if err != nil || len(tiles) != 4 {
		t.Errorf("four: %v, %v", tiles, err)
	}
}

// Anti-test: what is not one place on Earth is refused, as a refusal that
// says what a place is.
func TestFindRefusesWhatIsNotOnePlace(t *testing.T) {
	point, box := [2]float64{44, 9}, [4]float64{9, 44, 10, 45}
	for name, query := range map[string]copernicus.Query{
		"no place":           {},
		"both places":        {Point: &point, Bounds: &box},
		"latitude too far":   {Point: &[2]float64{91, 0}},
		"longitude too far":  {Point: &[2]float64{0, 181}},
		"not a number":       {Point: &[2]float64{math.NaN(), 0}},
		"west of east":       {Bounds: &[4]float64{10, 44, 9, 45}},
		"empty box":          {Bounds: &[4]float64{9, 44, 9, 45}},
		"flat box":           {Bounds: &[4]float64{9, 44, 10, 44}},
		"past the pole":      {Bounds: &[4]float64{9, 44, 10, 91}},
		"past the date line": {Bounds: &[4]float64{179, 0, 181, 1}},
	} {
		tiles, err := copernicus.Find(query)
		if err == nil || tiles != nil ||
			!errors.Is(err, celestialdata.Refused()) ||
			!strings.HasPrefix(err.Error(), "refused: copernicus-dem needs one place") {
			t.Errorf("%s: %v, %v", name, tiles, err)
		}
	}
}

// Anti-test: a box that needs more tiles than most allows is refused,
// naming how many it needs, and so is a most out of range.
func TestFindRefusesMoreTilesThanMost(t *testing.T) {
	wide := [4]float64{0, 0, 4, 4}
	_, err := copernicus.Find(copernicus.Query{Bounds: &wide})
	if err == nil || !strings.Contains(err.Error(), "16 tiles") {
		t.Errorf("default: %v", err)
	}
	tiles, err := copernicus.Find(copernicus.Query{
		Bounds: &wide,
		Most:   16,
	})
	if err != nil || len(tiles) != 16 {
		t.Errorf("sixteen: %d, %v", len(tiles), err)
	}
	for _, most := range []int{-1, 51} {
		_, err = copernicus.Find(copernicus.Query{
			Bounds: &wide,
			Most:   most,
		})
		if err == nil {
			t.Errorf("most %d accepted", most)
		}
	}
}

// statusFrom is the error a web gives for an answer with a status, as the
// client makes it.
func statusFrom(t *testing.T, code int) error {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(
		func(answer http.ResponseWriter, _ *http.Request) {
			answer.WriteHeader(code)
		}))
	t.Cleanup(server.Close)
	_, err := web.New(shortWait, shortWait, "test").Head(server.URL)
	return err
}

// A tile the bucket withholds is said to be not public, by name, and
// nothing is given in its place.
func TestProbeSaysAWithheldTileIsNotPublic(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusNotFound} {
		get := mocks.NewMockWeb(gomock.NewController(t))
		get.EXPECT().Head(liguria.URL()).Return(int64(0),
			statusFrom(t, code))
		size, err := copernicus.Probe(get, liguria)
		if err == nil || size != 0 ||
			!errors.Is(err, celestialdata.Refused()) ||
			!strings.Contains(err.Error(), "tile N44 E009") ||
			!strings.Contains(err.Error(), liguria.Name()) ||
			!strings.Contains(err.Error(), "is not public") ||
			!strings.Contains(err.Error(), "nothing was fetched in "+
				"its place") {
			t.Errorf("%d: %d, %v", code, size, err)
		}
	}
}

// Anti-test: other trouble is not said to be a tile that is not public,
// and a size the bucket does not give, or gives too large, is refused.
func TestProbeRefusesWhatIsNotAUsableTile(t *testing.T) {
	broken := errors.New("connection reset")
	for name, row := range map[string]struct {
		size int64
		err  error
		want string
	}{
		"trouble":   {0, broken, "connection reset"},
		"no length": {0, nil, "no byte count"},
		"too large": {copernicus.Ceiling + 1, nil, "over the"},
		"server err": {
			0, statusFrom(t, http.StatusInternalServerError),
			"500",
		},
	} {
		get := mocks.NewMockWeb(gomock.NewController(t))
		get.EXPECT().Head(shenzhen.URL()).Return(row.size, row.err)
		_, err := copernicus.Probe(get, shenzhen)
		if err == nil || !strings.Contains(err.Error(), row.want) ||
			strings.Contains(err.Error(), "is not public") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A probed tile comes home as one file of its name, whole.
func TestFetchBringsTheTileHome(t *testing.T) {
	body := bytes.Repeat([]byte{7}, someBytes)
	get := mocks.NewMockWeb(gomock.NewController(t))
	get.EXPECT().Get(liguria.URL()).Return(
		io.NopCloser(bytes.NewReader(body)), int64(someBytes), nil)
	into := t.TempDir()
	path, err := copernicus.Fetch(get, liguria, someBytes, into)
	if err != nil || path != filepath.Join(into, liguria.File()) {
		t.Fatalf("%s: %v", path, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got,
		body) {
		t.Errorf("file: %v", err)
	}
}

// Anti-test: a body longer than the bucket said is refused, and a body
// declared over the ceiling is refused unread. Neither leaves a file or a
// part of one.
func TestFetchRefusesABodyThatRunsOverAndLeavesNothing(t *testing.T) {
	for name, row := range map[string]struct {
		body     int
		declared int64
	}{
		"longer":   {someBytes + extraBy, someBytes},
		"declared": {someBytes, copernicus.Ceiling + 1},
	} {
		get := mocks.NewMockWeb(gomock.NewController(t))
		get.EXPECT().Get(shekou.URL()).Return(io.NopCloser(
			bytes.NewReader(make([]byte, row.body))), row.declared, nil)
		into := t.TempDir()
		_, err := copernicus.Fetch(get, shekou, someBytes, into)
		left, _ := os.ReadDir(into)
		if err == nil || len(left) != 0 {
			t.Errorf("%s: %v, %d files left", name, err, len(left))
		}
	}
}

// The licence is the scenes' wording on one line, and says it was recalled.
func TestTheLicenceIsTheScenesWordingOnOneLine(t *testing.T) {
	words := copernicus.Licence()
	for _, want := range []string{
		"open access under the Copernicus DEM " +
			"licence", "(c) Airbus Defence and Space GmbH 2014-2018",
		"all rights reserved", "recalled, not read from the licence " +
			"page",
	} {
		if !strings.Contains(words, want) {
			t.Errorf("missing %q in %q", want, words)
		}
	}
	if strings.ContainsAny(words, "\n\t") || strings.Contains(words,
		"  ") {
		t.Errorf("not one line: %q", words)
	}
}
