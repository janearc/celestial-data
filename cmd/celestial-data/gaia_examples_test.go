package main

import (
	"fmt"
	"net/url"
	"strings"
)

func Example_gaiaTapAri() {
	address, _ := url.Parse(strings.TrimSpace(said("gaia-tap", "--service", "ari", "--into", "gaia", "testdata/dr4-source.adql", "--dry-run")))
	fmt.Println(address.Host, address.Query().Get("QUERY"))
	// Output:
	// gaia.ari.uni-heidelberg.de SELECT source_id FROM gaiadr4.gaia_source WHERE source_id = 4081136684118965760
}

func Example_gaiaDR4ProductsByID() {
	address, _ := url.Parse(strings.TrimSpace(said("gaia-dr4-products", "--into", "gaia", "testdata/dr4-source.ids", "--dry-run")))
	fmt.Println(address.Query().Get("RELEASE"), address.Query().Get("ID"))
	// Output:
	// Gaia DR4 4081136684118965760
}

func Example_gaiaBulkRange() {
	fmt.Print(said("gaia-bulk-range", "--first", "0", "--last", "3", "GaiaSource/data/example.parquet", "--dry-run"))
	// Output:
	// https://cdn.gea.esac.esa.int/Gaia/gdr4/GaiaSource/data/example.parquet 0-3
}

func Example_gaiaDR4Rows() {
	fmt.Print(said("gaia-dr4-rows", "--table", "rvs_mean_spectrum", "spectra.vot", "--dry-run"))
	// Output:
	// rvs_mean_spectrum spectra.vot
}
