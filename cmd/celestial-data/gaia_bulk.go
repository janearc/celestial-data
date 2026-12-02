package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/janearc/celestial-data/web"
	"github.com/janearc/puzzlemouth/pzm"
)

// The ESA file browser publishes this base for the objects in its DR4 manifest.
const gaiaBulkBase = "https://cdn.gea.esac.esa.int/Gaia/gdr4/"

func (tool command) gaiaBulkRange(call pzm.Call) error {
	first, errFirst := strconv.ParseInt(call.Value("first"), 10, 64)
	last, errLast := strconv.ParseInt(call.Value("last"), 10, 64)
	if len(call.Args()) != 1 || errFirst != nil || errLast != nil || first < 0 || last < first {
		return fmt.Errorf("give a DR4 Parquet path and an inclusive byte range")
	}
	file := call.Args()[0]
	if !strings.HasSuffix(file, ".parquet") || path.Clean(file) != file ||
		strings.HasPrefix(file, "/") || strings.HasPrefix(file, "../") {
		return fmt.Errorf("invalid DR4 Parquet path %q", file)
	}
	base, err := url.Parse(gaiaBulkBase)
	if err != nil {
		return err
	}
	address := base.JoinPath(file).String()
	byteRange := fmt.Sprintf("%d-%d", first, last)
	if call.DryRun() {
		fmt.Fprintln(call.Out(), address, byteRange)
		return nil
	}
	wait, err := tool.picked.Get("wait")
	if err != nil {
		return err
	}
	client := tool.gentleDoer(&http.Client{Timeout: web.Seconds(wait)})
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes="+byteRange)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", agent)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	contentRange, _, ok := strings.Cut(res.Header.Get("Content-Range"), "/")
	if res.StatusCode != http.StatusPartialContent || !ok || contentRange != "bytes "+byteRange {
		return fmt.Errorf("%s: got %s, Content-Range %q for %s", address, res.Status, res.Header.Get("Content-Range"), byteRange)
	}
	n, err := io.Copy(call.Out(), res.Body)
	if err == nil && n != last-first+1 {
		return fmt.Errorf("%s: got %d bytes for %s", address, n, byteRange)
	}
	return err
}
