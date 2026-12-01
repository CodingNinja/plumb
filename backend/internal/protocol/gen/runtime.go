package gen

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
)

// ErrInvalidParams wraps every params decode or validation failure from a bound handler; the dispatcher answers
// it with JSON-RPC -32602 and plumb_code invalid_params.
var ErrInvalidParams = errors.New("invalid params")

// ErrUnknownVariant is returned when a union's tag names a variant this catalogue version does not define.
var ErrUnknownVariant = errors.New("unknown variant")

// ValidationError reports the first value that breaks the catalogue's schema.
type ValidationError struct {
	// Path is the dotted member path, for example "auth.kind" or "scopes[2]"; empty for the value itself.
	Path   string
	Reason string
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Reason
	}
	return e.Path + ": " + e.Reason
}

func invalid(path, reason string) error { return &ValidationError{Path: path, Reason: reason} }

func joinPath(path, member string) string {
	if path == "" {
		return member
	}
	return path + "." + member
}

func indexPath(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// validator is implemented by every generated object type.
type validator interface{ Validate() error }

func bindParams(decode func(any) error, params validator) error {
	if err := decode(params); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidParams, err)
	}
	if err := params.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidParams, err)
	}
	return nil
}

// Error makes the JSON-RPC error object usable as a Go error.
func (e *RPCError) Error() string {
	if e.Data != nil {
		return fmt.Sprintf("plumb.v1 error %d (%s): %s", e.Code, e.Data.PlumbCode, e.Message)
	}
	return fmt.Sprintf("plumb.v1 error %d: %s", e.Code, e.Message)
}

// NewApplicationError builds the -32000 error with Plumb's data member (AM1 5.4).
func NewApplicationError(code PlumbCode, messageKey, message string, retryable bool, details map[string]string) *RPCError {
	return &RPCError{
		Code:    int64(ErrorCodeApplicationError),
		Message: message,
		Data:    &ErrorData{PlumbCode: code, MessageKey: messageKey, Retryable: retryable, Details: details},
	}
}

// requireMembers reports the first of names that raw, a JSON object, does not carry. Go decoding alone cannot tell
// an absent member from a zero value, and the generated Swift and TypeScript types reject the absence.
func requireMembers(raw jsontext.Value, opts json.Options, names ...string) error {
	if raw.Kind() != '{' {
		return nil // the typed decode reports the wrong kind
	}
	var present map[string]jsontext.Value
	if err := json.Unmarshal(raw, &present, opts); err != nil {
		return err
	}
	for _, n := range names {
		if _, ok := present[n]; !ok {
			return invalid(n, "is required")
		}
	}
	return nil
}
