package diagnostic

import (
	"errors"
	"testing"
)

func TestStepErrorKeepsCausePrivateAndInspectable(t *testing.T) {
	cause := errors.New("database credentials must stay private")
	for _, tt := range []struct{ file, want string }{
		{"", "connect"},
		{"0001_infrastructure.up.sql", "connect: 0001_infrastructure.up.sql"},
	} {
		e := &StepError{Step: "connect", Migration: tt.file, Err: cause}
		if e.Error() != tt.want || !errors.Is(e, cause) {
			t.Fatalf("step = %q, want %q with original cause", e, tt.want)
		}
	}
}
