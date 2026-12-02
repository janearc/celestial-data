package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	data "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/noirlab"
	"github.com/janearc/celestial-data/web"
	"github.com/janearc/puzzlemouth/pzm"
)

func (tool command) noirlabSparcl(call pzm.Call) error {
	if len(call.Args()) != 1 || call.Value("into") == "" {
		return errors.New("give one SPARCL UUID and --into")
	}
	uuid := strings.TrimSpace(call.Args()[0])
	if !noirlab.ValidSPARCLUUID(uuid) {
		return fmt.Errorf("SPARCL UUID %q is not a UUID", uuid)
	}
	if call.DryRun() {
		fmt.Fprintf(call.Out(), "POST %s\nUUID %s\nfields sparcl_id,specid,targetid,data_release,dateobs,wavemin,wavemax,wavelength,flux,ivar,mask\n", noirlab.Spectras, uuid)
		return nil
	}
	client := &http.Client{Timeout: 90 * time.Minute}
	spectrum, err := noirlab.RetrieveSPARCL(tool.gentleDoer(client), uuid)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(spectrum, "", "  ")
	if err != nil {
		return err
	}
	archive, err := data.Named("noirlab")
	if err != nil {
		return err
	}
	name := "sparcl-" + strings.ToLower(uuid) + ".json"
	product, err := archive.Product(uuid, name, noirlab.Spectras, int64(len(raw)),
		"SPARCL calibrated spectrum with wavelength, flux, inverse variance and mask")
	if err != nil {
		return err
	}
	product.Checked(sparclSpectrumFile{uuid: uuid})
	saved, err := data.Fetch(sparclBytes{raw: raw}, product, call.Value("into"))
	if err != nil {
		return err
	}
	fmt.Fprintf(call.Out(), "fetched %s: %d samples, %s; wavelength %s (%g to %g %s); flux %s; inverse variance %s\n",
		saved, spectrum.Samples, spectrum.DataRelease,
		spectrum.Units["wavelength"], spectrum.WavelengthMin,
		spectrum.WavelengthMax, spectrum.Units["wavelength"],
		spectrum.Units["flux"], spectrum.Units["ivar"])
	return nil
}

// sparclBytes hands data.Fetch the checked, normalized JSON made above.
type sparclBytes struct{ raw []byte }

func (s sparclBytes) Get(string) (io.ReadCloser, int64, error) {
	return io.NopCloser(bytes.NewReader(s.raw)), int64(len(s.raw)), nil
}
func (s sparclBytes) Head(string) (int64, error) { return int64(len(s.raw)), nil }
func (sparclBytes) Post(string, url.Values) (string, error) {
	return "", errors.New("SPARCL spectrum is already retrieved")
}

type sparclSpectrumFile struct{ uuid string }

func (check sparclSpectrumFile) Check(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var saved noirlab.SPARCLSpectrum
	if err := json.Unmarshal(raw, &saved); err != nil {
		return err
	}
	if !strings.EqualFold(saved.SPARCLID, check.uuid) || saved.Samples == 0 ||
		saved.Samples != len(saved.Wavelength) || saved.Samples != len(saved.Flux) ||
		saved.Samples != len(saved.InverseVariance) || saved.Samples != len(saved.Mask) {
		return errors.New("SPARCL spectrum file failed its identifier or array-length check")
	}
	return nil
}

var _ web.Web = sparclBytes{}
