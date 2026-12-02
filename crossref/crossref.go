// Package crossref reads publication metadata for one DOI.
package crossref

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/janearc/celestial-data/web"
)

// Record is metadata registered for a DOI.
type Record struct {
	DOI     string   `json:"doi"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	Journal string   `json:"journal"`
	Date    string   `json:"date"`
}

// doiForm accepts a bare DOI, not a URL or whitespace.
var doiForm = regexp.MustCompile(`(?i)^10\.[0-9]{4,9}/[^\s]+$`)

// mostMetadata is the largest API response this lookup reads: two MiB.
const mostMetadata = 2 * 1024 * 1024

// response is the subset of Crossref's message this adapter returns.
type response struct {
	Status  string `json:"status"`
	Message struct {
		DOI    string   `json:"DOI"`
		Title  []string `json:"title"`
		Author []struct {
			Given  string `json:"given"`
			Family string `json:"family"`
			Name   string `json:"name"`
		} `json:"author"`
		Journal   []string `json:"container-title"`
		Published struct {
			Parts [][]int `json:"date-parts"`
		} `json:"published"`
	} `json:"message"`
}

// Lookup asks Crossref for one DOI. It checks identity, not the work's text.
func Lookup(get web.Web, doi string) (Record, error) {
	if get == nil || !doiForm.MatchString(doi) {
		return Record{}, fmt.Errorf("crossref: expected one bare DOI")
	}
	body, _, err := get.Get("https://api.crossref.org/works/" + url.PathEscape(doi))
	if err != nil {
		return Record{}, err
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, mostMetadata+1))
	if err != nil {
		return Record{}, err
	}
	if len(raw) > mostMetadata {
		return Record{}, fmt.Errorf("crossref: metadata exceeds two MiB")
	}
	var answer response
	if err := json.Unmarshal(raw, &answer); err != nil {
		return Record{}, fmt.Errorf("crossref: invalid metadata: %w", err)
	}
	if answer.Status != "ok" || !strings.EqualFold(answer.Message.DOI, doi) || len(answer.Message.Title) == 0 || strings.TrimSpace(answer.Message.Title[0]) == "" {
		return Record{}, fmt.Errorf("crossref: metadata does not identify %s", doi)
	}
	result := Record{DOI: answer.Message.DOI, Title: answer.Message.Title[0]}
	for _, author := range answer.Message.Author {
		name := strings.TrimSpace(author.Given + " " + author.Family)
		if name == "" {
			name = author.Name
		}
		if name != "" {
			result.Authors = append(result.Authors, name)
		}
	}
	if len(answer.Message.Journal) > 0 {
		result.Journal = answer.Message.Journal[0]
	}
	if len(answer.Message.Published.Parts) > 0 {
		result.Date = date(answer.Message.Published.Parts[0])
	}
	return result, nil
}

// date keeps the precision Crossref supplied rather than inventing a day.
func date(parts []int) string {
	if len(parts) == 0 {
		return ""
	}
	value := fmt.Sprintf("%04d", parts[0])
	if len(parts) > 1 {
		value += fmt.Sprintf("-%02d", parts[1])
	}
	if len(parts) > 2 {
		value += fmt.Sprintf("-%02d", parts[2])
	}
	return value
}
