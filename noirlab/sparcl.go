package noirlab

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/janearc/celestial-data/web"
)

// Spectras is NOIRLab SPARCL's public spectrum retrieval endpoint.
const Spectras = "https://astrosparcl.datalab.noirlab.edu/api/spectras/"

const (
	mostSPARCLBytes = 32 << 20
	SPARCLUUID      = "8b8f23eb-86b3-11ef-bf9b-525400f334e1"
)

var spectrumFields = []string{
	"sparcl_id", "specid", "targetid", "data_release", "dateobs",
	"wavemin", "wavemax", "wavelength", "flux", "ivar", "mask",
}

// SPARCLSpectrum is one decoded spectrum and the calibration metadata
// returned beside it by SPARCL.
type SPARCLSpectrum struct {
	SPARCLID        string            `json:"sparcl_id"`
	SpecID          int64             `json:"specid"`
	TargetID        int64             `json:"targetid"`
	DataRelease     string            `json:"data_release"`
	DateObs         string            `json:"dateobs"`
	WavelengthMin   float64           `json:"wavemin"`
	WavelengthMax   float64           `json:"wavemax"`
	Units           map[string]string `json:"units"`
	Samples         int               `json:"samples"`
	Wavelength      []float64         `json:"wavelength"`
	Flux            []float64         `json:"flux"`
	InverseVariance []float64         `json:"ivar"`
	Mask            []int64           `json:"mask"`
}

type sparclEnvelope struct {
	Status struct {
		Success  bool     `json:"success"`
		Info     []string `json:"info"`
		Warnings []string `json:"warnings"`
	} `json:"status"`
	Units map[string]map[string]string `json:"UNITS"`
}

type sparclRecord struct {
	SPARCLID        string    `json:"sparcl_id"`
	SpecID          int64     `json:"specid"`
	TargetID        int64     `json:"targetid"`
	DataRelease     string    `json:"data_release"`
	DateObs         string    `json:"dateobs"`
	WavelengthMin   float64   `json:"wavemin"`
	WavelengthMax   float64   `json:"wavemax"`
	Wavelength      []float64 `json:"wavelength"`
	Flux            []float64 `json:"flux"`
	InverseVariance []float64 `json:"ivar"`
	Mask            []int64   `json:"mask"`
}

// RetrieveSPARCL retrieves one spectrum by its SPARCL UUID. Its request and
// response shapes follow the public SPARCL client: POST a JSON UUID array to
// /api/spectras/ and ask for JSON with the internal field names.
func RetrieveSPARCL(doer web.Doer, uuid string) (*SPARCLSpectrum, error) {
	if doer == nil {
		return nil, errors.New("SPARCL needs an HTTP doer")
	}
	if !ValidSPARCLUUID(uuid) {
		return nil, fmt.Errorf("SPARCL UUID %q is not a UUID", uuid)
	}
	query := url.Values{}
	query.Set("include", strings.Join(spectrumFields, ","))
	query.Set("format", "json")
	body, err := json.Marshal([]string{uuid})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodPost, Spectras+"?"+query.Encode(),
		bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := doer.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("SPARCL spectra: %s: %s", response.Status,
			strings.TrimSpace(string(detail)))
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, mostSPARCLBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > mostSPARCLBytes {
		return nil, fmt.Errorf("SPARCL result exceeds %d bytes", mostSPARCLBytes)
	}
	return DecodeSPARCL(raw, uuid)
}

// DecodeSPARCL checks and decodes SPARCL's documented [header, records...]
// JSON response for exactly the requested UUID.
func DecodeSPARCL(raw []byte, uuid string) (*SPARCLSpectrum, error) {
	var result []json.RawMessage
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("SPARCL response is not JSON: %w", err)
	}
	if len(result) < 2 {
		return nil, fmt.Errorf("SPARCL returned no spectrum for %s", uuid)
	}
	var header sparclEnvelope
	if err := json.Unmarshal(result[0], &header); err != nil {
		return nil, fmt.Errorf("SPARCL response has no header: %w", err)
	}
	if !header.Status.Success {
		return nil, fmt.Errorf("SPARCL response says unsuccessful: %s",
			strings.Join(append(header.Status.Warnings, header.Status.Info...), "; "))
	}
	if len(result) != 2 {
		return nil, fmt.Errorf("SPARCL returned %d spectra for one UUID", len(result)-1)
	}
	var row sparclRecord
	if err := json.Unmarshal(result[1], &row); err != nil {
		return nil, fmt.Errorf("SPARCL spectrum is incomplete: %w", err)
	}
	if !strings.EqualFold(row.SPARCLID, uuid) {
		return nil, fmt.Errorf("SPARCL returned UUID %q, asked for %q", row.SPARCLID, uuid)
	}
	size := len(row.Wavelength)
	if size == 0 || len(row.Flux) != size || len(row.InverseVariance) != size || len(row.Mask) != size {
		return nil, fmt.Errorf("SPARCL wavelength, flux, inverse variance and mask lengths differ or are empty: %d, %d, %d, %d", size, len(row.Flux), len(row.InverseVariance), len(row.Mask))
	}
	units := header.Units[row.DataRelease]
	for _, field := range []string{"wavelength", "flux", "ivar"} {
		if units[field] == "" {
			return nil, fmt.Errorf("SPARCL response has no %s unit for %s", field, row.DataRelease)
		}
	}
	return &SPARCLSpectrum{
		SPARCLID: row.SPARCLID, SpecID: row.SpecID, TargetID: row.TargetID,
		DataRelease: row.DataRelease, DateObs: row.DateObs,
		WavelengthMin: row.WavelengthMin, WavelengthMax: row.WavelengthMax,
		Units: units, Samples: size, Wavelength: row.Wavelength, Flux: row.Flux,
		InverseVariance: row.InverseVariance, Mask: row.Mask,
	}, nil
}

// ValidSPARCLUUID reports whether uuid is a canonical 36-character UUID.
func ValidSPARCLUUID(uuid string) bool {
	if len(uuid) != 36 {
		return false
	}
	for i, r := range uuid {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}
