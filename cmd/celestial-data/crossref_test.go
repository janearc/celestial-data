package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCrossrefCommandReportsMetadata(t *testing.T) {
	tool := askingHosts(t)
	body := `{"status":"ok","message":{"DOI":"10.1029/2006GL029145","title":["A paper"],"author":[{"family":"Inan"}]}}`
	tool.get.EXPECT().Get("https://api.crossref.org/works/10.1029%2F2006GL029145").Return(io.NopCloser(strings.NewReader(body)), int64(len(body)), nil)
	out, errs, code := ran(tool.command, "crossref", "10.1029/2006GL029145")
	if code != exitOK || !strings.Contains(out, `"title":"A paper"`) {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
}

func TestCrossrefCommandHonorsAHostStop(t *testing.T) {
	tool := askingHosts(t)
	tool.get.EXPECT().Get("https://api.crossref.org/works/10.1029%2F2006GL029145").
		Return(nil, int64(0), refusal(t, http.StatusTooManyRequests))
	out, errs, code := ran(tool.command, "crossref", "10.1029/2006GL029145")
	if code == exitOK || !strings.Contains(out+errs, "asked us to stop") {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
}

func Example_crossref() {
	var out, errs bytes.Buffer
	code := run([]string{"crossref"}, strings.NewReader(""), &out, &errs)
	fmt.Printf("missing DOI refused: %t\n", code != 0)
	// Output: missing DOI refused: true
}
