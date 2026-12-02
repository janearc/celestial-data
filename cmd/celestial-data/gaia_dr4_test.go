package main

import (
	"archive/zip"
	"encoding/base64"
	wire "encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/celestial-data/votable"
)

func TestDR4TAPRejectsIncompleteProducts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "reply")
	for _, tc := range []struct {
		xml  string
		good bool
	}{
		{"<html><head/></html>", false},
		{"<VOTABLE><RESOURCE><TABLE/></RESOURCE></VOTABLE>", false},
		{`<VOTABLE><RESOURCE><INFO name="QUERY_STATUS" value="OK"/><TABLE/></RESOURCE></VOTABLE>`, true},
		{`<VOTABLE><RESOURCE><INFO name="QUERY_STATUS" value="OK"/><TABLE/><INFO name="QUERY_STATUS" value="OVERFLOW"/></RESOURCE></VOTABLE>`, false},
	} {
		if err := os.WriteFile(p, []byte(tc.xml), 0600); err != nil {
			t.Fatal(err)
		}
		if err := (tapResult{}).Check(p); (err == nil) != tc.good {
			t.Errorf("%s: %v", tc.xml, err)
		}
	}
}

func TestDR4NumericVectorAndLongID(t *testing.T) {
	const id = uint64(4081136684118965760)
	raw := wire.BigEndian.AppendUint64(nil, id)
	raw = wire.BigEndian.AppendUint32(raw, 2)
	raw = wire.BigEndian.AppendUint32(raw, math.Float32bits(1.25))
	raw = wire.BigEndian.AppendUint32(raw, math.Float32bits(float32(math.NaN())))
	doc := fmt.Sprintf(`<VOTABLE><RESOURCE><TABLE><FIELD name="source_id" datatype="long"/><FIELD name="flux" datatype="float" arraysize="*"/><DATA><BINARY><STREAM encoding="base64">%s</STREAM></BINARY></DATA></TABLE></RESOURCE></VOTABLE>`, base64.StdEncoding.EncodeToString(raw))
	table, err := votable.Read(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	got, err := table.Text(0, "source_id")
	if got != "4081136684118965760" || err != nil {
		t.Fatal(got, err)
	}
	v, err := table.Vector(0, "flux")
	if err != nil || len(v) != 2 || v[0] != 1.25 || finiteDR4(v[1]) != nil {
		t.Fatal(v, err)
	}
}

func TestDR4DataLinkChecksBundle(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bundle.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	member, err := z.Create("observations.fits")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = member.Write([]byte("SIMPLE  =                    T")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if err = (gaiaBundle{}).Check(p); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, []byte("<html>maintenance</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = (gaiaBundle{}).Check(p); err == nil {
		t.Fatal("accepted HTML")
	}
}

func TestDR4MultilineArchiveQuery(t *testing.T) {
	xml := []byte(`<VOTABLE><INFO name="QUERY" value="SELECT * FROM gaiadr4.gaia_source&#10;WHERE ra&gt;0"/><TABLE><DATA><BINARY/></DATA></TABLE></VOTABLE>`)
	if err := identifyDR4(xml, "gaia_source"); err != nil {
		t.Fatal(err)
	}
	if err := identifyDR4(xml, "rvs_mean_spectrum"); err == nil {
		t.Fatal("accepted another product")
	}
}
