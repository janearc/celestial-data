package crossref

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/janearc/celestial-data/mocks"
	"go.uber.org/mock/gomock"
)

func TestLookupReturnsRegisteredCitation(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	body := `{"status":"ok","message":{"DOI":"10.1029/2006GL029145","title":["A paper"],"author":[{"given":"U. S.","family":"Inan"}],"container-title":["A journal"],"published":{"date-parts":[[2007,4,21]]}}}`
	get.EXPECT().Get("https://api.crossref.org/works/10.1029%2F2006GL029145").Return(io.NopCloser(strings.NewReader(body)), int64(len(body)), nil)
	got, err := Lookup(get, "10.1029/2006GL029145")
	if err != nil || got.DOI != "10.1029/2006GL029145" || got.Title != "A paper" || len(got.Authors) != 1 || got.Authors[0] != "U. S. Inan" || got.Journal != "A journal" || got.Date != "2007-04-21" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestLookupRefusesBadDOIWithoutRequest(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	for _, doi := range []string{"", "not-a-doi", "10.1029/", "https://doi.org/10.1/x", "10.1029/a b"} {
		if _, err := Lookup(get, doi); err == nil {
			t.Errorf("accepted %q", doi)
		}
	}
}

func TestLookupRefusesWrongOrMalformedRecord(t *testing.T) {
	for _, body := range []string{`{`, `{"status":"ok","message":{"DOI":"10.1/wrong","title":["Wrong"]}}`, `{"status":"error","message":{"DOI":"10.1029/example","title":["A paper"]}}`} {
		get := mocks.NewMockWeb(gomock.NewController(t))
		get.EXPECT().Get("https://api.crossref.org/works/10.1029%2Fexample").Return(io.NopCloser(strings.NewReader(body)), int64(len(body)), nil)
		if _, err := Lookup(get, "10.1029/example"); err == nil {
			t.Errorf("accepted %q", body)
		}
	}
}

func TestLookupReturnsHostRefusal(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	refused := errors.New("host asked us to stop")
	get.EXPECT().Get("https://api.crossref.org/works/10.1029%2Fexample").Return(nil, int64(0), refused)
	if _, err := Lookup(get, "10.1029/example"); !errors.Is(err, refused) {
		t.Fatalf("got %v", err)
	}
}

func TestLookupRefusesAnOversizedResponse(t *testing.T) {
	get := mocks.NewMockWeb(gomock.NewController(t))
	body := strings.Repeat("x", mostMetadata+1)
	get.EXPECT().Get("https://api.crossref.org/works/10.1029%2Fexample").
		Return(io.NopCloser(strings.NewReader(body)), int64(len(body)), nil)
	if _, err := Lookup(get, "10.1029/example"); err == nil {
		t.Fatal("accepted oversized metadata")
	}
}

func TestDatePreservesAvailablePrecision(t *testing.T) {
	for _, each := range []struct {
		parts []int
		want  string
	}{
		{nil, ""}, {[]int{2007}, "2007"},
		{[]int{2007, 4}, "2007-04"}, {[]int{2007, 4, 21}, "2007-04-21"},
	} {
		if got := date(each.parts); got != each.want {
			t.Errorf("date %v: got %q, want %q", each.parts, got, each.want)
		}
	}
}
