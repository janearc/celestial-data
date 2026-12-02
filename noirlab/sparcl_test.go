package noirlab

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type sparclDoerFunc func(*http.Request) (*http.Response, error)

func (f sparclDoerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

const sparclSample = `[{"status":{"success":true,"info":[],"warnings":[]},"UNITS":{"DESI-DR1":{"wavelength":"AA","flux":"1e-17 erg cm-2 s-1 AA-1","ivar":"1e+34 cm4 s2 AA2 erg-2"}}},{"sparcl_id":"8b8f23eb-86b3-11ef-bf9b-525400f334e1","specid":2305843041887365568,"targetid":2305843041887365568,"data_release":"DESI-DR1","dateobs":"2022-03-16","wavemin":3600,"wavemax":9800,"wavelength":[3600,3600.8],"flux":[1.25,2.5],"ivar":[0.5,0.25],"mask":[0,1]}]`

func TestRetrieveSPARCL(t *testing.T) {
	doer := sparclDoerFunc(func(request *http.Request) (*http.Response, error) {
		wantQuery := url.Values{
			"format":  {"json"},
			"include": {"sparcl_id,specid,targetid,data_release,dateobs,wavemin,wavemax,wavelength,flux,ivar,mask"},
		}.Encode()
		if request.Method != http.MethodPost || request.URL.String() != Spectras+"?"+wantQuery || request.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected request: %s %s %v", request.Method, request.URL, request.Header)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil || string(body) != `["8b8f23eb-86b3-11ef-bf9b-525400f334e1"]` {
			t.Fatalf("request body %q, %v", body, err)
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(sparclSample))}, nil
	})
	spectrum, err := RetrieveSPARCL(doer, SPARCLUUID)
	if err != nil {
		t.Fatal(err)
	}
	if spectrum.Samples != 2 || len(spectrum.Wavelength) != 2 || spectrum.Wavelength[1] != 3600.8 || spectrum.Flux[0] != 1.25 || spectrum.InverseVariance[1] != .25 || spectrum.Mask[1] != 1 || spectrum.Units["wavelength"] != "AA" {
		t.Fatalf("spectrum: %+v", spectrum)
	}
}

func TestSPARCLRejectsEmptyOrMisalignedRows(t *testing.T) {
	for _, response := range []string{
		`[{"status":{"success":true,"warnings":[]},"UNITS":{}}]`,
		strings.Replace(sparclSample, `"mask":[0,1]`, `"mask":[0]`, 1),
	} {
		if _, err := DecodeSPARCL([]byte(response), SPARCLUUID); err == nil {
			t.Errorf("accepted invalid response %s", response)
		}
	}
	if ValidSPARCLUUID("not-a-uuid") {
		t.Fatal("accepted a malformed UUID")
	}
}
