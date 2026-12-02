package noirlab

import (
	"net/url"
	"strings"
	"testing"

	data "github.com/janearc/celestial-data"
)

func TestCone(t *testing.T) {
	a, err := New(4)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := data.NewPosition(251.25, 2)
	c, _ := data.NewNear(p, .01)
	files, err := a.Find(c)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	addr, err := url.Parse(files[0].URL())
	if err != nil {
		t.Fatal(err)
	}
	q := addr.Query().Get("QUERY")
	for _, want := range []string{"TOP 4", "desi_dr1.mws", "target_ra, target_dec", "Q3C_RADIAL_QUERY(target_ra, target_dec, 251.25, 2, 0.01)", "snr_med DESC"} {
		if !strings.Contains(q, want) {
			t.Error(q, want)
		}
	}
	if addr.Host != "datalab.noirlab.edu" || addr.Query().Get("FORMAT") != "votable" {
		t.Error(addr)
	}
	if _, err = a.Find(nil); err == nil {
		t.Fatal("accepted missing sky cone")
	}
}
