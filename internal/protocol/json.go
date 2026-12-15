package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

var ErrTrailingJSON = errors.New("unexpected trailing data")

// DecodeJSON reads one value into a typed destination. The caller sets the
// decoder's size limit and unknown-field policy for the request or response.
func DecodeJSON[T any](decoder *json.Decoder, target *T) error {
	if err := decoder.Decode(target); nil != err {
		return err
	}
	var extra json.RawMessage
	switch err := decoder.Decode(&extra); err {
	case io.EOF:
		return nil
	case nil:
		return ErrTrailingJSON
	default:
		return fmt.Errorf("%w: %w", ErrTrailingJSON, err)
	}
}
