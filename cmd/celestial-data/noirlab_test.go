package main

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func Example_noirlabTap() {
	s := said("noirlab-tap", "--into", "archive", "testdata/noirlab-desi.adql", "--dry-run")
	u, _ := url.Parse(strings.TrimSpace(s))
	fmt.Println(u.Host, u.Query().Get("QUERY"))
	// Output:
	// datalab.noirlab.edu SELECT source_id, targetid, vrad, vrad_err, rvs_warn, snr_med FROM desi_dr1.mws WHERE source_id = 4385671099714045824
}

func Example_noirlabSparcl() {
	s := said("noirlab-sparcl", "--into", "archive", "8b8f23eb-86b3-11ef-bf9b-525400f334e1", "--dry-run")
	fmt.Print(s)
	// Output:
	// POST https://astrosparcl.datalab.noirlab.edu/api/spectras/
	// UUID 8b8f23eb-86b3-11ef-bf9b-525400f334e1
	// fields sparcl_id,specid,targetid,data_release,dateobs,wavemin,wavemax,wavelength,flux,ivar,mask
}

func TestNOIRLabLongQueries(t *testing.T) {
	s := said("noirlab-tap", "--async", "--into", "archive", "testdata/noirlab-desi.adql", "--dry-run")
	if !strings.HasPrefix(s, "https://datalab.noirlab.edu/tap/async?") {
		t.Fatal(s)
	}
}
