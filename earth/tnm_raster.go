package earth

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/janearc/celestial-data"
)

// findUSGSRaster searches the National Map's elevation products by bounds.
// Its optional text filter matches the catalog title or file name. Catalog
// sizes can differ from the served representation, so transfers are unsized
// and the reported size is retained in the product description.
func findUSGSRaster(base *celestialdata.Adapter, query Query) ([]*celestialdata.Product, error) {
	const pageSize = 100
	const maxPages = 10
	filter := strings.ToLower(strings.TrimSpace(query.Text))
	seen := make(map[string]bool)
	var found []*celestialdata.Product
	for page := 0; page < maxPages; page++ {
		where := url.Values{
			"bbox":         {numbers(",", query.Bounds[:]...)},
			"datasets":     {"National Elevation Dataset (NED)"},
			"max":          {strconv.Itoa(pageSize)},
			"offset":       {strconv.Itoa(page * pageSize)},
			"outputFormat": {"JSON"},
		}
		var catalog struct {
			Total  int      `json:"total"`
			Errors []string `json:"errors"`
			Items  *[]struct {
				ID       string `json:"sourceId"`
				Title    string `json:"title"`
				URL      string `json:"downloadURL"`
				Metadata string `json:"vendorMetaUrl"`
				Bytes    int64  `json:"sizeInBytes"`
			} `json:"items"`
		}
		if err := readJSON(base, tnmProducts+"?"+where.Encode(), &catalog); err != nil {
			return nil, err
		}
		if len(catalog.Errors) > 0 {
			return nil, base.Fail("National Map: %s", catalog.Errors[0])
		}
		if catalog.Items == nil {
			return nil, base.Fail("National Map response has no items")
		}
		for _, item := range *catalog.Items {
			address, err := httpsAddress(item.URL)
			if err != nil || item.ID == "" || address.Host != "prd-tnm.s3.amazonaws.com" ||
				!strings.HasSuffix(strings.ToLower(address.Path), ".tif") {
				continue
			}
			name := path.Base(address.Path)
			if filter != "" && !strings.Contains(strings.ToLower(item.Title+" "+name), filter) {
				continue
			}
			if seen[item.URL] {
				continue
			}
			seen[item.URL] = true
			about := fmt.Sprintf("%s; catalog bytes %d; metadata %s", item.Title, item.Bytes, item.Metadata)
			product, err := base.Product(item.ID, name, item.URL, celestialdata.Unsized, about)
			if err != nil {
				return nil, base.Wrap(err)
			}
			found = append(found, product)
			if len(found) >= query.Most {
				return found, nil
			}
		}
		if len(*catalog.Items) == 0 || (page+1)*pageSize >= catalog.Total {
			return found, nil
		}
	}
	return nil, base.Fail("National Map raster search exceeds %d catalog pages; narrow the bounds", maxPages)
}
