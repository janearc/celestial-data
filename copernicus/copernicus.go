// Package copernicus finds and retains the one-degree tiles of the
// Copernicus 30 metre digital surface model that cover a place. The open
// bucket keeps each tile as one GeoTIFF, named for its south-west corner.
// Some tiles are not published. The adapter says so, naming the tile, and
// takes nothing in its place.
package copernicus

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	celestialdata "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/web"
)

// Name is the adapter's name as the command line takes it.
const Name = "copernicus-dem"

// Bucket is the open bucket the tiles are kept in.
const Bucket = "https://copernicus-dem-30m.s3.amazonaws.com"

// By is who made the model, in the words the scenes' sources use.
const By = "European Space Agency and Airbus Defence and Space, under " +
	"the Copernicus programme"

// About is a few words on what one tile is, for the product and the record.
const About = "Copernicus 30 metre digital surface model, one degree " +
	"tile; a surface model, not bare ground and not bathymetry"

// Ceiling is an authored limit on one tile's transfer, in bytes, and not a
// measurement of the model. The three tiles first fetched were 25 to 37
// million bytes. A tile the bucket declares larger is refused before it is
// asked for, and a body that runs over is cut.
const Ceiling int64 = 100 * 1024 * 1024

// The most tiles one place may ask for. A query that names none takes the
// default; the limit is the earth sources' own.
const (
	defaultMost = 10 // defined: the earth sources' default, ten results
	mostLimit   = 50 // defined: the earth sources' limit, fifty results
)

// The digits of a tile's corner in its name, as the bucket writes them.
const (
	latitudeDigits  = 2 // defined: N44, S01
	longitudeDigits = 3 // defined: E009, W114
)

// The tile that holds the pole or the antimeridian edge a point may sit on.
// A south-west corner reaches no further than these.
const (
	lastSouth = 89  // defined: the tile from 89 degrees north to the pole
	lastWest  = 179 // defined: the tile from 179 degrees east to 180
)

// pastCeiling is how many bytes beyond the ceiling a body is read, so that
// a body that runs over shows as longer than it was said to be.
const pastCeiling = 1

//go:embed licence.txt
var licence string

// Licence is the licence and attribution that go with every tile, in the
// words the scenes' sources already use.
func Licence() string {
	return strings.Join(strings.Fields(licence), " ")
}

// Query is where the ground is wanted. Give a Point or Bounds, not both.
// Point is latitude, longitude. Bounds is west, south, east, north, in
// degrees, and may not cross the antimeridian. Most caps the tiles a
// place may need, and defaults to 10.
type Query struct {
	Bounds *[4]float64
	Point  *[2]float64
	Most   int
}

// Tile is one degree of ground, named by its south-west corner in whole
// degrees: South is latitude, West is longitude.
type Tile struct {
	South, West int
}

// axis writes one corner coordinate as the bucket writes it: a hemisphere
// letter and the degrees, to a width.
func axis(degrees int, positive, negative string, width int) string {
	letter := positive
	if degrees < 0 {
		letter, degrees = negative, -degrees
	}
	return fmt.Sprintf("%s%0*d", letter, width, degrees)
}

// String is the tile's corner as a person says it, such as N44 E009.
func (tile Tile) String() string {
	return axis(tile.South, "N", "S", latitudeDigits) + " " +
		axis(tile.West, "E", "W", longitudeDigits)
}

// Name is the tile's name in the bucket, which is also its folder's.
func (tile Tile) Name() string {
	return fmt.Sprintf("Copernicus_DSM_COG_10_%s_00_%s_00_DEM",
		axis(tile.South, "N", "S", latitudeDigits),
		axis(tile.West, "E", "W", longitudeDigits))
}

// File is the plain file name the tile is kept under.
func (tile Tile) File() string { return tile.Name() + ".tif" }

// URL is where the bucket keeps the tile.
func (tile Tile) URL() string {
	return Bucket + "/" + tile.Name() + "/" + tile.File()
}

// Find names the tiles that cover a place, south to north and west to
// east. It refuses no place, both kinds of place, coordinates that are
// not on Earth, a box that is empty or crosses the antimeridian, and a
// place that needs more tiles than most allows.
func Find(query Query) ([]Tile, error) {
	adapter, _ := celestialdata.Named(Name)
	most := query.Most
	if most == 0 {
		most = defaultMost
	}
	if most < 1 || most > mostLimit {
		return nil, adapter.Refuse("most must be between 1 and %d",
			mostLimit)
	}
	tiles, err := query.tiles()
	if err != nil {
		return nil, adapter.Refuse("%v", err)
	}
	if len(tiles) > most {
		return nil, adapter.Refuse("%d tiles cover that box, more "+
			"than the %d allowed; ask for a smaller box or a larger "+
			"most", len(tiles), most)
	}
	return tiles, nil
}

// tiles are the tiles a query's one place covers, or why it names none.
func (query Query) tiles() ([]Tile, error) {
	switch {
	case query.Point != nil && query.Bounds == nil &&
		validPoint(*query.Point):
		return []Tile{pointTile(*query.Point)}, nil
	case query.Bounds != nil && query.Point == nil &&
		validBounds(*query.Bounds):
		return boxTiles(*query.Bounds), nil
	}
	return nil, errors.New("needs one place: a valid point, " +
		"latitude,longitude, or valid bounds, west,south,east,north, " +
		"that do not cross the antimeridian")
}

// pointTile is the tile a point is in. A point on an edge is in the tile
// that edge is the south or west side of.
func pointTile(point [2]float64) Tile {
	return Tile{South: min(int(math.Floor(point[0])), lastSouth),
		West: min(int(math.Floor(point[1])), lastWest)}
}

// boxTiles are the tiles a box covers. A box that ends on a whole degree
// does not reach the tile beyond it.
func boxTiles(box [4]float64) []Tile {
	west, east := span(box[0], box[2], lastWest)
	south, north := span(box[1], box[3], lastSouth)
	tiles := make([]Tile, 0, (east-west+1)*(north-south+1))
	for row := south; row <= north; row++ {
		for column := west; column <= east; column++ {
			tiles = append(tiles, Tile{South: row, West: column})
		}
	}
	return tiles
}

// span is the first and last corner of the tiles along one axis between a
// low and a high edge, no further than last.
func span(low, high float64, last int) (first, end int) {
	first = min(int(math.Floor(low)), last)
	end = min(int(math.Ceil(high))-1, last)
	return first, max(first, end)
}

// validPoint checks latitude and longitude in degrees.
func validPoint(point [2]float64) bool {
	return within(point[0], 90) && within(point[1], 180)
}

// validBounds checks both corners, and that the box has an area and does
// not cross the antimeridian.
func validBounds(box [4]float64) bool {
	return validPoint([2]float64{box[1], box[0]}) &&
		validPoint([2]float64{box[3], box[2]}) &&
		box[0] < box[2] && box[1] < box[3]
}

// within checks a signed angle against its allowed extent.
func within(value, edge float64) bool {
	return !math.IsNaN(value) && -edge <= value && value <= edge
}

// Product is the tile as a product of the size the bucket gave it, or
// celestialdata.Unsized.
func (tile Tile) Product(size int64) (*celestialdata.Product, error) {
	adapter, _ := celestialdata.Named(Name)
	return adapter.Product(tile.Name(), tile.File(), tile.URL(), size,
		About)
}

// Probe asks the bucket how large a tile is, and takes none of it. A tile
// the bucket withholds answers 403 or 404: Probe says the tile is not
// public, by name, and gives no size. It refuses a tile the bucket gives
// no byte count for, or declares over the ceiling.
func Probe(get web.Web, tile Tile) (int64, error) {
	adapter, _ := celestialdata.Named(Name)
	size, err := get.Head(tile.URL())
	var answer *web.Status
	switch {
	case errors.As(err, &answer) && withheld(answer.Code()):
		return 0, adapter.Refuse("tile %s, %s, is not public: the "+
			"bucket answered %d %s; nothing was fetched in its place",
			tile, tile.Name(), answer.Code(),
			http.StatusText(answer.Code()))
	case err != nil:
		return 0, adapter.Fail("tile %s: %w", tile, err)
	case size <= 0:
		return 0, adapter.Refuse("tile %s: the bucket gave no byte "+
			"count", tile)
	case size > Ceiling:
		return 0, adapter.Refuse("tile %s is %d bytes, over the "+
			"%d-byte ceiling", tile, size, Ceiling)
	}
	return size, nil
}

// withheld is whether a status is how the bucket says a tile is not
// public: forbidden, or not found.
func withheld(code int) bool {
	return code == http.StatusForbidden || code == http.StatusNotFound
}

// Fetch brings a tile of a probed size into the folder into, and returns
// its path. It never replaces a file, and cuts a body that runs over the
// ceiling.
func Fetch(get web.Web, tile Tile, size int64, into string) (string, error) {
	product, err := tile.Product(size)
	if err != nil {
		return "", err
	}
	return celestialdata.Fetch(limitedWeb{get, Ceiling}, product, into)
}

// limitedWeb is a web whose bodies are read no further than a limit.
type limitedWeb struct {
	web.Web
	limit int64
}

// limitedBody is a body read through a limit and closed as it was.
type limitedBody struct {
	io.Reader
	io.Closer
}

// Get refuses a response declared over the limit, and cuts a body at one
// byte past it, so Fetch finds it longer than it was said to be.
func (limited limitedWeb) Get(address string) (io.ReadCloser, int64, error) {
	body, size, err := limited.Web.Get(address)
	if err != nil {
		return nil, size, err
	}
	if size > limited.limit {
		body.Close()
		return nil, size, fmt.Errorf("server declared %d bytes, over "+
			"the %d-byte ceiling", size, limited.limit)
	}
	return limitedBody{io.LimitReader(body, limited.limit+pastCeiling),
		body}, size, nil
}
