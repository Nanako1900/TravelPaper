// Package diagnostic separates safe operation names from private driver errors.
package diagnostic

// StepError describes a failed operation. Step must be a constant and Migration
// a file name from the embedded migrations. Never use request data for either.
type StepError struct {
	Step      string
	Migration string
	Version   int64
	Err       error
}

func (e *StepError) Error() string {
	if e.Migration == "" {
		return e.Step
	}
	return e.Step + ": " + e.Migration
}

func (e *StepError) Unwrap() error { return e.Err }
