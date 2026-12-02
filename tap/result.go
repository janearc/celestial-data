package tap

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// A TAP server can return an error or a truncated result inside HTTP 200.
// Check both QUERY_STATUS elements when a trailing one follows the data.
type Result struct{}

func (Result) Check(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	var root, table, okStatus bool
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		el, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if !root {
			if el.Name.Local != "VOTABLE" {
				return fmt.Errorf("expected a VOTable, received <%s>", el.Name.Local)
			}
			root = true
		}
		switch el.Name.Local {
		case "TABLE":
			table = true
		case "INFO":
			var name, value string
			for _, attr := range el.Attr {
				switch attr.Name.Local {
				case "name":
					name = attr.Value
				case "value":
					value = attr.Value
				}
			}
			if !strings.EqualFold(name, "QUERY_STATUS") {
				continue
			}
			if strings.EqualFold(value, "OK") {
				okStatus = true
				continue
			}
			var reason string
			if err := d.DecodeElement(&reason, &el); err != nil {
				return err
			}
			return fmt.Errorf("TAP query %s: %s", value, strings.TrimSpace(reason))
		}
	}
	if !table || !okStatus {
		return errors.New("missing TAP result table or successful query status")
	}
	return nil
}
