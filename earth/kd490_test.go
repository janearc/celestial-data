package earth

import (
	"net/url"
	"strings"
	"testing"

	"github.com/janearc/celestial-data/mocks"
	"go.uber.org/mock/gomock"
)

func TestNOAAKd490AxisOrderAndTime(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	bounds := [4]float64{-122.5, 37.7, -122.3, 37.9}
	found, err := Find("noaa-kd490", get, Query{Bounds: &bounds, Text: "2026-11-06"})
	if err != nil || len(found) != 1 {
		t.Fatalf("products %v: %v", found, err)
	}
	address, _ := url.Parse(found[0].URL())
	query, err := url.QueryUnescape(address.RawQuery)
	if err != nil || query != "kd_490[(2026-11-06T12:00:00Z)][(0)][(37.9):1:(37.7)][(237.5):1:(237.7)]" {
		t.Fatalf("wrong ERDDAP query: %q, %v", query, err)
	}
	if !strings.Contains(found[0].About(), "not beam extinction") {
		t.Fatal("lost optical interpretation")
	}
}

func TestNOAAKd490SplitsGreenwichAndRejectsInvalidInputs(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	bounds := [4]float64{-.1, 50, .1, 50.2}
	found, err := Find("noaa-kd490", get, Query{Bounds: &bounds})
	if err != nil || len(found) != 2 {
		t.Fatalf("Greenwich split: %v, %v", found, err)
	}
	if _, err := Find("noaa-kd490", get, Query{Bounds: &bounds, Text: "today"}); err == nil {
		t.Fatal("accepted a non-date")
	}
	bounds[2] = 2
	if _, err := Find("noaa-kd490", get, Query{Bounds: &bounds}); err == nil {
		t.Fatal("accepted an oversized window")
	}
}
