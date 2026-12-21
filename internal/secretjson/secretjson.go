// Package secretjson parses secret values without echoing their contents in errors.
package secretjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DecodeObject parses s as exactly one JSON object. Numbers stay json.Number, keeping their original
// text: float64 cannot represent integers above 2^53.
//
// Errors never quote s. encoding/json syntax errors include the offending character, which here would
// be part of a secret, so they are replaced by the byte offset.
func DecodeObject(s string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, decodeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after JSON object")
	}
	// JSON null decodes without error into a nil map.
	if obj == nil {
		return nil, errors.New("not a JSON object")
	}
	return obj, nil
}

func decodeError(err error) error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntaxErr):
		return fmt.Errorf("invalid JSON at byte offset %d", syntaxErr.Offset)
	case errors.As(err, &typeErr):
		return errors.New("not a JSON object")
	case errors.Is(err, io.EOF):
		return errors.New("empty value")
	case errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New("truncated JSON")
	default:
		return errors.New("invalid JSON")
	}
}
