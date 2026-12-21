package changes

import "errors"

// OperationError points to an input command, not an entry in the change
// journal. A command can produce many journal entries, or none.
type OperationError struct {
	Index int
	cause error
}

func (e *OperationError) Error() string { return e.cause.Error() }
func (e *OperationError) Unwrap() error { return e.cause }

// AtOperation preserves the original error and the zero-based position in ops.
func AtOperation(index int, err error) error {
	return &OperationError{Index: index, cause: err}
}

// KeepOperation transfers the position when an adapter replaces an error,
// for example when storage fulfills an engine request for an upload.
func KeepOperation(original, replacement error) error {
	if op, ok := errors.AsType[*OperationError](original); ok {
		return AtOperation(op.Index, replacement)
	}
	return replacement
}
