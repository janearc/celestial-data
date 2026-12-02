package earth

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/janearc/celestial-data"
)

const noaaKd490 = "https://oceanwatch.pifsc.noaa.gov/erddap/griddap/noaa_snpp_kd490_daily.csv"

// findNOAAKd490 names bounded VIIRS 4 km daily diffuse-attenuation CSV
// windows. Kd(490) is downwelling irradiance attenuation at a single
// wavelength; it is not beam attenuation or an RGB material coefficient.
func findNOAAKd490(base *celestialdata.Adapter, query Query) ([]*celestialdata.Product, error) {
	west, south, east, north := query.Bounds[0], query.Bounds[1], query.Bounds[2], query.Bounds[3]
	if east-west > .5 || north-south > .5 {
		return nil, base.Refuse("NOAA Kd490 bounds must span at most 0.5 degrees per side")
	}
	when, suffix := "last", "latest"
	if query.Text != "" {
		date, err := time.Parse("2006-01-02", strings.TrimSpace(query.Text))
		if err != nil {
			return nil, base.Refuse("NOAA Kd490 text must be a date YYYY-MM-DD")
		}
		when = date.Format("2006-01-02") + "T12:00:00Z"
		suffix = date.Format("2006-01-02")
	}
	// This ERDDAP dataset uses 0–360 degree longitudes. A window crossing
	// Greenwich is split, so neither request wraps over the 0/360 seam.
	windows := [][2]float64{{west, east}}
	if west < 0 && east > 0 {
		windows = [][2]float64{{west + 360, 359.98125}, {0.01875, east}}
	} else if east <= 0 {
		windows = [][2]float64{{west + 360, east + 360}}
	}
	var products []*celestialdata.Product
	for index, limits := range windows {
		if limits[0] > limits[1] {
			continue
		}
		expression := fmt.Sprintf("kd_490[(%s)][(0)][(%g):1:(%g)][(%g):1:(%g)]",
			when, north, south, limits[0], limits[1])
		address := noaaKd490 + "?" + url.QueryEscape(expression)
		name := fmt.Sprintf("noaa-kd490-%s-%d-%s.csv", suffix, index+1,
			numbers("_", west, south, east, north))
		about := "NOAA VIIRS daily 4 km satellite retrieval; Kd(490) is " +
			"diffuse downwelling irradiance attenuation in m-1, not beam extinction"
		product, err := base.Product(name, name, address, celestialdata.Unsized, about)
		if err != nil {
			return nil, base.Wrap(err)
		}
		products = append(products, product)
	}
	if len(products) == 0 {
		return nil, base.Refuse("NOAA Kd490 bounds contain no grid cells")
	}
	return products, nil
}
