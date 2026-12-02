package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/janearc/celestial-data/votable"
	"github.com/janearc/puzzlemouth/pzm"
)

// These are the observed values used in a six-dimensional traceback, followed
// by Gaia's ten correlations in archive order. Missing samples stay null.
const astrometryColumns = "ref_epoch ra dec parallax pmra pmdec radial_velocity ra_error dec_error parallax_error pmra_error pmdec_error radial_velocity_error ra_dec_corr ra_parallax_corr ra_pmra_corr ra_pmdec_corr dec_parallax_corr dec_pmra_corr dec_pmdec_corr parallax_pmra_corr parallax_pmdec_corr pmra_pmdec_corr ruwe"
const rvsColumns = "combined_transits has_spikes invalid_radial_velocity is_contaminated normalisation_method"

func finiteDR4(x float64) any {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return x
}

// gaiaDR4Rows exports the survey observations needed by the two Firang workers.
// The input VOTable remains the authoritative archive product.
func (tool command) gaiaDR4Rows(call pzm.Call) error {
	kind := call.Value("table")
	if len(call.Args()) != 1 || (kind != "gaia_source" && kind != "rvs_mean_spectrum") {
		return errors.New("give a DR4 BINARY VOTable and --table gaia_source or rvs_mean_spectrum")
	}
	if call.DryRun() {
		fmt.Fprintln(call.Out(), kind, call.Args()[0])
		return nil
	}
	path := call.Args()[0]
	if err := (tapResult{}).Check(path); err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := identifyDR4(raw, kind); err != nil {
		return err
	}
	table, err := votable.Read(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	columns := astrometryColumns
	if kind == "rvs_mean_spectrum" {
		columns = rvsColumns
	}
	enc := json.NewEncoder(call.Out())
	for i := 0; i < table.Len(); i++ {
		id, err := table.Text(i, "source_id")
		if err != nil {
			return err
		}
		row := map[string]any{"source_id": id}
		for _, name := range strings.Fields(columns) {
			x, err := table.Number(i, name)
			if err != nil {
				return err
			}
			row[name] = finiteDR4(x)
		}
		if kind == "rvs_mean_spectrum" {
			for _, name := range []string{"flux", "flux_error"} {
				xs, err := table.Vector(i, name)
				if err != nil {
					return err
				}
				if len(xs) != 961 {
					return fmt.Errorf("source %s has %d %s samples on the DR4 RVS grid", id, len(xs), name)
				}
				values := make([]any, len(xs))
				for j, x := range xs {
					values[j] = finiteDR4(x)
				}
				row[name] = values
			}
		}
		if err := enc.Encode(row); err != nil {
			return err
		}
	}
	return nil
}

// identifyDR4 reads the archive query as XML so ADQL whitespace, including
// character references for line breaks, cannot change its interpretation.
func identifyDR4(raw []byte, kind string) error {
	d := xml.NewDecoder(bytes.NewReader(raw))
	matched := false
	for {
		t, err := d.Token()
		if err != nil {
			return err
		}
		tag, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		switch tag.Name.Local {
		case "INFO":
			var name, query string
			for _, a := range tag.Attr {
				switch a.Name.Local {
				case "name":
					name = a.Value
				case "value":
					query = a.Value
				}
			}
			if strings.EqualFold(name, "QUERY") {
				for _, token := range strings.Fields(strings.ToLower(query)) {
					if strings.Trim(token, ",;") == "gaiadr4."+kind {
						matched = true
					}
				}
			}
		case "BINARY", "BINARY2", "TABLEDATA":
			if matched && tag.Name.Local == "BINARY" {
				return nil
			}
			return fmt.Errorf("expected a BINARY VOTable identifying gaiadr4.%s in its query", kind)
		}
	}
}
