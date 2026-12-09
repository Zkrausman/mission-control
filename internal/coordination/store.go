package coordination

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
	"unicode/utf8"
)

type Store struct{ root string }

func NewStore(root string) Store { return Store{root: root} }

func decode(data []byte, now time.Time) (Ledger, error) {
	if len(data) > MaxBytes || !utf8.Valid(data) {
		return Ledger{}, fmt.Errorf("invalid ledger bytes")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var l Ledger
	if err := d.Decode(&l); err != nil {
		return Ledger{}, fmt.Errorf("invalid ledger document")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return Ledger{}, fmt.Errorf("invalid trailing ledger data")
	}
	if err := l.Validate(now); err != nil {
		return Ledger{}, err
	}
	return l, nil
}
