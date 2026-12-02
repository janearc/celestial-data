package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	data "github.com/janearc/celestial-data"
	"github.com/janearc/celestial-data/gaia"
	"github.com/janearc/celestial-data/noirlab"
	"github.com/janearc/celestial-data/tap"
	"github.com/janearc/celestial-data/web"
	"github.com/janearc/puzzlemouth/pzm"
)

// These public services expose their own catalogue metadata through TAP_SCHEMA.
var gaiaTAPServices = map[string]string{
	"esa":    gaia.Service + "/tap/sync",
	"aip":    "https://gaia.aip.de/tap/sync",
	"ari":    "https://gaia.ari.uni-heidelberg.de/tap/sync",
	"vizier": "https://tapvizier.cds.unistra.fr/TAPVizieR/tap/sync",
}

func (tool command) gaiaTap(call pzm.Call) error {
	service := call.Value("service")
	if service == "" {
		service = "esa"
	}
	endpoint, ok := gaiaTAPServices[service]
	if !ok {
		return fmt.Errorf("unknown TAP service %q", service)
	}
	return tool.fetchTAP(call, endpoint, "gaia-tap")
}

func (tool command) noirlabTap(call pzm.Call) error {
	return tool.fetchTAP(call, noirlab.Sync, "noirlab")
}

func (tool command) fetchTAP(call pzm.Call, endpoint, provider string) error {
	into := call.Value("into")
	if len(call.Args()) != 1 || into == "" {
		return errors.New("give an ADQL file and --into")
	}
	path := call.Args()[0]
	query, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	raw := strings.TrimSpace(string(query))
	if raw == "" {
		return errors.New("empty ADQL file")
	}
	filename := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".vot"
	if call.On("async") && call.On("post") {
		return errors.New("choose one of --async and --post")
	}
	if call.On("async") {
		endpoint = strings.TrimSuffix(endpoint, "/sync") + "/async"
	}
	address := tap.URL(endpoint, raw, "votable")
	archive, err := data.Named(provider)
	if err != nil {
		return err
	}
	product, err := archive.Product(raw, filename, address, data.Unsized, provider+" TAP query")
	if err != nil {
		return err
	}
	if call.DryRun() {
		fmt.Fprintln(call.Out(), address)
		return nil
	}
	get, err := tool.web()
	if err != nil {
		return err
	}
	if call.On("async") {
		get, err = tool.jobs(get, call.Out())
		if err != nil {
			return err
		}
	}
	if call.On("post") {
		wait, err := tool.picked.Get("wait")
		if err != nil {
			return err
		}
		get = tapForm{Web: get, client: tool.gentleDoer(&http.Client{Timeout: web.Seconds(wait)})}
	}
	saved, err := data.Fetch(get, product.Checked(tapResult{}), into)
	if err == nil {
		fmt.Fprintln(call.Out(), saved)
	}
	return err
}

// TAP sync accepts the same form in a POST when the list of source IDs
// exceeds the service's maximum URL length. The shared host gate applies.
type tapForm struct {
	web.Web
	client web.Doer
}

func (f tapForm) Get(address string) (io.ReadCloser, int64, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, 0, err
	}
	form := u.RawQuery
	u.RawQuery = ""
	req, err := http.NewRequest(http.MethodPost, u.String(), strings.NewReader(form))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", agent)
	res, err := f.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		return nil, 0, fmt.Errorf("%s: %s", u, res.Status)
	}
	return res.Body, res.ContentLength, nil
}

// tapResult checks the service response before the download is published.
type tapResult = tap.Result
