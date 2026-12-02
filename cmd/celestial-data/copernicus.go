package main

// The copernicus-dem verb brings home the one-degree tiles of the
// Copernicus 30 metre digital surface model that cover a place, and keeps
// a record of each beside it. copernicus checks the place and names the
// tiles; this file asks the bucket, writes the record and sums what came.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	celestialdata "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/copernicus"
	"github.com/janearc/celestial-data/web"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// copernicusPage is what copernicus-dem does, as its help says it.
const copernicusPage = "Brings home the one-degree tiles of the " +
	"Copernicus 30 metre digital surface model that cover a place, " +
	"given as --point latitude,longitude or --bounds " +
	"west,south,east,north. Asks the open bucket how large each tile " +
	"is before taking any, and says in words which tiles it does not " +
	"publish, taking nothing in their place. Enforces a 100 MiB " +
	"ceiling a tile. Records the licence, attribution, bytes and " +
	"sha256 of each tile in FETCHED.md beside it. Existing tiles are " +
	"kept only when the record matches, else refused. Dry run " +
	"performs no writes or requests."

// How long one tile may take, to its last byte, and how long the question
// of its size may take. A tile is tens of millions of bytes, as the whole
// of noaa-crm's piece is; a question is a few hundred.
const (
	copernicusWhole = 20 * time.Minute
	copernicusAsk   = 30 * time.Second
)

// copernicusFlags are the flags copernicus-dem takes. The place is asked
// for as the earth verbs ask for one.
func copernicusFlags() []pzm.Flag {
	return []pzm.Flag{
		pzm.Value("bounds", verb.NoShort,
			"west,south,east,north in degrees"),
		pzm.Value("point", verb.NoShort,
			"latitude,longitude in degrees"),
		pzm.Value("most", verb.NoShort,
			"most tiles a place may need, 1 to 50; 10 when none"),
		pzm.Value("into", verb.NoShort,
			"folder for the tiles and their record"),
	}
}

// copernicusRun is one call of the verb: where it puts the tiles, and the
// two webs it asks through.
type copernicusRun struct {
	out      io.Writer
	into     string
	asking   web.Web
	fetching web.Web
}

// copernicusVerb brings home the tiles that cover a place.
func (tool command) copernicusVerb(call pzm.Call) error {
	into := call.Value("into")
	if len(call.Args()) != 0 || into == "" {
		return celestialdata.Refuse("copernicus-dem needs --into and " +
			"no arguments")
	}
	query, err := copernicusQuery(call)
	if err != nil {
		return err
	}
	tiles, err := copernicus.Find(query)
	if err != nil {
		return err
	}
	if call.DryRun() {
		return copernicusDry(call, tiles, into)
	}
	run, err := tool.copernicusOpen(call, into)
	if err != nil {
		return err
	}
	return run.bring(query, tiles)
}

// copernicusQuery reads the place and the most from the call.
func copernicusQuery(call pzm.Call) (copernicus.Query, error) {
	var query copernicus.Query
	if words := call.Value("bounds"); words != "" {
		query.Bounds = new([4]float64)
		if err := coordinates(words, query.Bounds[:]); err != nil {
			return query, err
		}
	}
	if words := call.Value("point"); words != "" {
		query.Point = new([2]float64)
		if err := coordinates(words, query.Point[:]); err != nil {
			return query, err
		}
	}
	if words := call.Value("most"); words != "" {
		most, err := strconv.Atoi(words)
		if err != nil || most < 1 {
			return query, celestialdata.Refuse(
				"--most needs a positive integer")
		}
		query.Most = most
	}
	return query, nil
}

// copernicusDry says what a call would fetch, as the earth verbs say it.
func copernicusDry(call pzm.Call, tiles []copernicus.Tile,
	into string) error {
	for _, tile := range tiles {
		product, err := tile.Product(celestialdata.Unsized)
		if err != nil {
			return err
		}
		if err = fetchOne(call, nil, product, into); err != nil {
			return err
		}
	}
	return nil
}

// copernicusOpen makes the folder and the webs a call asks through. A
// tile's size is asked with the network's web as it is: the gentles read
// every 403 as the host asking us to stop, and keep that wait, while this
// bucket answers 403 for a tile it does not publish. The tiles themselves
// are fetched through the gentles, as every other fetch is.
func (tool command) copernicusOpen(call pzm.Call,
	into string) (copernicusRun, error) {
	fetching, err := tool.within(copernicusWhole)
	if err != nil {
		return copernicusRun{}, err
	}
	asking := tool.get
	if asking == nil {
		wait, err := tool.picked.Get("wait")
		if err != nil {
			return copernicusRun{}, err
		}
		asking = web.New(web.Seconds(wait), copernicusAsk, agent)
	}
	return copernicusRun{out: call.Out(), into: into, asking: asking,
		fetching: fetching}, os.MkdirAll(into, folderMode)
}

// folderMode is the mode of a folder made for a record.
const folderMode = 0755

// copernicusSized is a tile whose size the bucket gave.
type copernicusSized struct {
	tile copernicus.Tile
	size int64
}

// bring writes the record's opening, asks after every tile, then fetches
// those the bucket publishes. It says what it did not get.
func (run copernicusRun) bring(query copernicus.Query,
	tiles []copernicus.Tile) error {
	opening := copernicusOpening(query, tiles)
	if err := appendLog(run.into, opening); err != nil {
		return err
	}
	var sized []copernicusSized
	var failed []error
	for _, tile := range tiles {
		size, err := run.ask(tile)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		sized = append(sized, copernicusSized{tile, size})
	}
	for _, found := range sized {
		failed = append(failed, run.fetch(found))
	}
	return errors.Join(failed...)
}

// copernicusOpening is what the record says of a call before it asks.
func copernicusOpening(query copernicus.Query,
	tiles []copernicus.Tile) string {
	names := make([]string, len(tiles))
	for at, tile := range tiles {
		names[at] = tile.String()
	}
	return fmt.Sprintf("\n## Copernicus digital surface model, %d "+
		"tile(s)\n\n- Started UTC: %s\n- Adapter: copernicus-dem "+
		"build %s\n- Place: %s\n- Tiles: %s\n- Product: %s\n- By: %s\n"+
		"- Licence: %s\n- Transfer ceiling: %d bytes a tile; an "+
		"authored limit, not a measurement of the model\n",
		len(tiles), time.Now().UTC().Format(time.RFC3339), build,
		copernicusPlace(query), strings.Join(names, ", "),
		copernicus.About, copernicus.By, copernicus.Licence(),
		copernicus.Ceiling)
}

// copernicusPlace is the place a query named, as it was given.
func copernicusPlace(query copernicus.Query) string {
	if query.Point != nil {
		return "point latitude,longitude " + degrees(query.Point[:])
	}
	return "bounds west,south,east,north " + degrees(query.Bounds[:])
}

// degrees writes coordinates as given, without added digits.
func degrees(values []float64) string {
	words := make([]string, len(values))
	for at, value := range values {
		words[at] = strconv.FormatFloat(value, 'g', -1, 64)
	}
	return strings.Join(words, ",")
}

// ask records the request for a tile and asks the bucket its size. A tile
// that is not public is recorded as not fetched, in the words it is told
// in.
func (run copernicusRun) ask(tile copernicus.Tile) (int64, error) {
	if err := appendLog(run.into, fmt.Sprintf("\n### Tile %s\n\n- Tile: "+
		"%s\n- URL: %s\n- Destination: %s\n- Status: pending.\n", tile,
		tile.Name(), tile.URL(),
		filepath.Join(run.into, tile.File()))); err != nil {
		return 0, err
	}
	size, err := copernicus.Probe(run.asking, tile)
	if err != nil {
		note := fmt.Sprintf("- Status: not fetched: %s.\n", err)
		return 0, errors.Join(err, appendLog(run.into, note))
	}
	return size, appendLog(run.into, fmt.Sprintf("- HEAD observed %d "+
		"bytes. GET must match this representation.\n", size))
}

// fetch brings a probed tile home and records its bytes and sum. A tile
// already there is kept when the record has its sum and its size agrees,
// and refused when it has none.
func (run copernicusRun) fetch(found copernicusSized) error {
	heading := fmt.Sprintf("\n### Transfer of tile %s\n\n", found.tile)
	if err := appendLog(run.into, heading); err != nil {
		return err
	}
	existing := filepath.Join(run.into, found.tile.File())
	if _, err := os.Stat(existing); err == nil {
		return run.keep(existing, found)
	}
	path, err := copernicus.Fetch(run.fetching, found.tile, found.size,
		run.into)
	if err != nil {
		note := fmt.Sprintf("- Status: failed: %s.\n", err)
		return errors.Join(err, appendLog(run.into, note))
	}
	return run.complete(path)
}

// complete sums a tile that came home, says so, and records its bytes and
// sum.
func (run copernicusRun) complete(path string) error {
	digest, size, err := terrainDigest(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(run.out, "fetched %s (%d bytes, sha256 %s)\n", path, size,
		digest)
	return appendLog(run.into, fmt.Sprintf("- Status: completed %s; %d "+
		"bytes; SHA256 %s.\n", time.Now().UTC().Format(time.RFC3339),
		size, digest))
}

// keep keeps a tile that is already there, when its size is what the
// bucket gave and the record holds its sum.
func (run copernicusRun) keep(path string, found copernicusSized) error {
	digest, size, err := terrainDigest(path)
	prior, readErr := os.ReadFile(filepath.Join(run.into, "FETCHED.md"))
	if err != nil || readErr != nil || size != found.size ||
		!strings.Contains(string(prior), "SHA256 "+digest+".") {
		return celestialdata.Refuse("copernicus-dem: existing file has "+
			"no matching transfer record: %s", path)
	}
	fmt.Fprintf(run.out, "kept %s, already there\n", path)
	return appendLog(run.into, "- Status: kept prior verified transfer; "+
		"SHA256 "+digest+".\n")
}
