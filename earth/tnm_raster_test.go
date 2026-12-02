package earth

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/janearc/celestial-data/mocks"
	"go.uber.org/mock/gomock"
)

func rasterPageAddress(page int) string {
	query := url.Values{"bbox": {"-123,37,-122,38"},
		"datasets": {"National Elevation Dataset (NED)"},
		"max":      {"100"}, "offset": {strconv.Itoa(page * 100)},
		"outputFormat": {"JSON"}}
	return tnmProducts + "?" + query.Encode()
}

func TestUSGSRasterPagesAndFilters(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	first := map[string]any{"total": 101, "items": []any{
		map[string]any{"sourceId": "other", "title": "other",
			"downloadURL": "https://prd-tnm.s3.amazonaws.com/other.tif"},
	}}
	body, _ := json.Marshal(first)
	answer(get, rasterPageAddress(0), string(body))
	answer(get, rasterPageAddress(1), `{"total":101,"items":[
		{"sourceId":"tile","title":"USGS 1/3 arc-second n58w171",
		 "sizeInBytes":15754871,
		 "vendorMetaUrl":"https://thor-f5.er.usgs.gov/source.xml",
		 "downloadURL":"https://prd-tnm.s3.amazonaws.com/USGS_13_n58w171_20200415.tif"},
		{"sourceId":"duplicate","title":"USGS 1/3 arc-second n58w171",
		 "downloadURL":"https://prd-tnm.s3.amazonaws.com/USGS_13_n58w171_20200415.tif"}
	]}`)
	found, err := Find("usgs-3dep-raster", get, Query{Bounds: &box, Text: "n58w171", Most: 2})
	if err != nil || len(found) != 1 {
		t.Fatalf("found %v, %v", found, err)
	}
	if found[0].Name() != "USGS_13_n58w171_20200415.tif" ||
		!strings.Contains(found[0].About(), "15754871") ||
		!strings.Contains(found[0].About(), "source.xml") {
		t.Fatalf("lost raster or provenance: %+v", found[0])
	}
}

func TestUSGSRasterRejectsUntrustedOrNonRasterLinks(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	answer(get, rasterPageAddress(0), `{"total":3,"items":[
		{"sourceId":"x","downloadURL":"https://elsewhere.test/x.tif"},
		{"sourceId":"y","downloadURL":"http://prd-tnm.s3.amazonaws.com/y.tif"},
		{"sourceId":"z","downloadURL":"https://prd-tnm.s3.amazonaws.com/z.zip"}]}`)
	found, err := Find("usgs-3dep-raster", get, Query{Bounds: &box})
	if err != nil || len(found) != 0 {
		t.Fatalf("accepted unsafe links: %v, %v", found, err)
	}
}
