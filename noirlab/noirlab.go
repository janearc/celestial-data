// Package noirlab reads public catalogues from NOIRLab's Astro Data Lab.
package noirlab

import (
	"fmt"
	"strconv"

	data "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/tap"
)

// Sync is the public IVOA service advertised by Astro Data Lab.
const Sync = "https://datalab.noirlab.edu/tap/sync"

// Archive returns the DESI DR1 Milky Way Survey catalogue in a sky cone.
// Other public Data Lab tables are available with the noirlab-tap verb.
type Archive struct {
	base *data.Adapter
	most int
}

func New(most int) (*Archive, error) {
	b, err := data.Named("noirlab")
	if err != nil {
		return nil, err
	}
	if most < 1 {
		return nil, b.Refuse("the maximum number of catalogue rows must be positive")
	}
	return &Archive{base: b, most: most}, nil
}
func (a *Archive) Name() string { return a.base.Name() }
func (a *Archive) Find(near *data.Near) ([]*data.Product, error) {
	if near == nil {
		return nil, a.base.Refuse("a sky cone is required")
	}
	centre := near.Centre()
	// Data Lab's TAP endpoint accepts the Q3C cone predicate, but its
	// ADQL translator does not implement the standard POINT/CIRCLE form.
	centreRA := strconv.FormatFloat(centre.RA(), 'f', -1, 64)
	centreDec := strconv.FormatFloat(centre.Dec(), 'f', -1, 64)
	radius := strconv.FormatFloat(near.Radius(), 'f', -1, 64)
	within := fmt.Sprintf("'t' = Q3C_RADIAL_QUERY(target_ra, target_dec, %s, %s, %s)", centreRA, centreDec, radius)
	query := fmt.Sprintf("SELECT TOP %d * FROM desi_dr1.mws WHERE %s ORDER BY snr_med DESC, targetid", a.most, within)
	name := fmt.Sprintf("desi-dr1-mws_%g_%g_r%g_n%d.vot", centre.RA(), centre.Dec(), near.Radius(), a.most)
	prod, err := a.base.Product(query, name, tap.URL(Sync, query, "votable"), data.Unsized, "DESI DR1 stellar catalogue rows, highest median S/N first")
	if err != nil {
		return nil, err
	}
	return []*data.Product{prod.Checked(tap.Result{})}, nil
}

// ByNameOnly keeps this survey-specific search opt-in, like LAMOST.
func (*Archive) ByNameOnly() bool { return true }
