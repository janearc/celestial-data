package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	data "github.com/janearc/celestial-data"
	"github.com/janearc/puzzlemouth/pzm"
)

// Release, retrieval type, identifier and serialization follow ESA's DataLink service.
const gaiaData = "https://gea.esac.esa.int/data-server/data"

func (tool command) gaiaDR4Products(call pzm.Call) error {
	into := call.Value("into")
	if len(call.Args()) != 1 || into == "" {
		return errors.New("give a DR4 source ID file and --into")
	}
	path := call.Args()[0]
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	ids := strings.Fields(string(raw))
	if len(ids) == 0 {
		return errors.New("empty DR4 source ID file")
	}
	for _, id := range ids {
		number, err := strconv.ParseUint(id, 10, 63)
		if err != nil || number == 0 || strconv.FormatUint(number, 10) != id {
			return fmt.Errorf("invalid DR4 source ID %q", id)
		}
	}
	query := url.Values{
		"RETRIEVAL_TYPE": {"ALL"}, "RELEASE": {"Gaia DR4"},
		"LINKING_PARAMETER": {"SOURCE_ID"},
		"DATA_STRUCTURE":    {"DATAMODEL_STANDARD"}, "FORMAT": {"fits"},
		"USE_ZIP_ALWAYS": {"true"}, "VALID_DATA": {"false"}, "ID": {strings.Join(ids, ",")},
	}
	address := gaiaData + "?" + query.Encode()
	if call.DryRun() {
		fmt.Fprintln(call.Out(), address)
		return nil
	}
	archive, err := data.Named("gaia-dr4-products")
	if err != nil {
		return err
	}
	filename := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".zip"
	product, err := archive.Product(strings.Join(ids, ","), filename, address, data.Unsized, "Gaia DR4 source DataLink products")
	if err != nil {
		return err
	}
	get, err := tool.web()
	if err != nil {
		return err
	}
	saved, err := data.Fetch(get, product.Checked(gaiaBundle{}), into)
	if err == nil {
		fmt.Fprintln(call.Out(), saved)
	}
	return err
}

type gaiaBundle struct{}

// Reading every member verifies its CRC before the atomic download publishes the file.
func (gaiaBundle) Check(path string) error {
	bundle, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer bundle.Close()
	if len(bundle.File) == 0 {
		return errors.New("ESA returned an empty product bundle")
	}
	hasFITS := false
	for _, entry := range bundle.File {
		r, err := entry.Open()
		if err != nil {
			return err
		}
		if strings.HasSuffix(strings.ToLower(entry.Name), ".fits") {
			var magic [9]byte
			if _, err := io.ReadFull(r, magic[:]); err != nil || string(magic[:]) != "SIMPLE  =" {
				r.Close()
				return fmt.Errorf("%s has no FITS primary header", entry.Name)
			}
			hasFITS = true
		}
		_, err = io.Copy(io.Discard, r)
		if err := errors.Join(err, r.Close()); err != nil {
			return fmt.Errorf("%s: %w", entry.Name, err)
		}
	}
	if !hasFITS {
		return errors.New("ESA bundle contains no FITS observation product")
	}
	return nil
}
