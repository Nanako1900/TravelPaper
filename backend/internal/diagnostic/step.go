// Package diagnostic separates safe operation names from private driver errors.
package diagnostic

// StepError describes a failed operation. Module and Step must be constants
// and Migration an embedded file name. Never use request data for these fields.
type StepError struct {
	Module    string
	Step      string
	Migration string
	Version   int64
	Err       error
}

// At annotates a failure with fixed module and step names. It preserves nil
// and lets callers inspect domain errors through errors.Is and errors.As.
func At(module, step string, err error) error {
	if err == nil {
		return nil
	}
	return &StepError{Module: module, Step: step, Err: err}
}

func (e *StepError) Error() string {
	if e.Migration == "" {
		return e.Step
	}
	return e.Step + ": " + e.Migration
}

func (e *StepError) Unwrap() error { return e.Err }

// Steps are visited from outermost to innermost. The most specific available
// file and version identify the migration that failed.
type stepContext struct {
	module    string
	modules   []string
	steps     []string
	migration string
	version   int64
}

func (e *StepError) recordStep(c *stepContext) {
	if c.module == "" {
		c.module = e.Module
	}
	// Keep the two arrays aligned even for a legacy step without a module.
	c.modules = append(c.modules, e.Module)
	c.steps = append(c.steps, e.Step)
	if e.Migration != "" {
		c.migration = e.Migration
	}
	if e.Version != 0 {
		c.version = e.Version
	}
}
