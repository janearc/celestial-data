package main

import (
	"encoding/json"
	"fmt"

	"github.com/janearc/celestial-data/crossref"
	"github.com/janearc/puzzlemouth/pzm"
)

// crossrefVerb reads one registered citation; it does not fetch the paper.
func (tool command) crossrefVerb(call pzm.Call) error {
	if len(call.Args()) != 1 {
		return fmt.Errorf("crossref needs one bare DOI")
	}
	client, err := tool.within(documentsWhole)
	if err != nil {
		return err
	}
	record, err := crossref.Lookup(client, call.Args()[0])
	if err != nil {
		return err
	}
	return json.NewEncoder(call.Out()).Encode(record)
}
