package populate

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrNoSteps matches the error for a seeder with an empty Steps list. Use
	// [errors.Is]; the error itself is a [*NoStepsError].
	ErrNoSteps = errors.New("populate: the seeder has no steps")

	// ErrUnknownSeeder matches the error for a seeder name that no registered
	// seeder has. The error itself is an [*UnknownSeederError].
	ErrUnknownSeeder = errors.New("populate: the seeder isn't defined")

	// ErrSkip matches the error that [Skip] returns. The error itself is a
	// [*SkipError].
	ErrSkip = errors.New("populate: skipped")

	// ErrContinue matches the error for a continue file that exists but cannot
	// be read or parsed.
	ErrContinue = errors.New("populate: reading continue file")
)

// NoStepsError names the seeder that has no steps.
type NoStepsError struct {
	// Seeder is the name of the seeder.
	Seeder string
}

// Error returns the message with the seeder name.
func (e *NoStepsError) Error() string {
	return fmt.Sprintf("populate: seeder %q has no steps", e.Seeder)
}

// Is reports whether target is [ErrNoSteps].
func (e *NoStepsError) Is(target error) bool { return target == ErrNoSteps }

// UnknownSeederError names a seeder that is not registered, and the names that
// are.
type UnknownSeederError struct {
	// Name is the name that was asked for.
	Name string
	// Known holds the registered seeder names, in order.
	Known []string
}

// Error returns the message with the name and the registered names.
func (e *UnknownSeederError) Error() string {
	if len(e.Known) == 0 {
		return fmt.Sprintf("populate: seeder %q isn't defined; pass seeders to populate.New", e.Name)
	}

	quoted := make([]string, len(e.Known))
	for i, name := range e.Known {
		quoted[i] = strconv.Quote(name)
	}

	return fmt.Sprintf("populate: seeder %q isn't defined; the seeders are %s", e.Name, strings.Join(quoted, ", "))
}

// Is reports whether target is [ErrUnknownSeeder].
func (e *UnknownSeederError) Is(target error) bool { return target == ErrUnknownSeeder }

// SkipError is the error that [Skip] returns. The engine recognises it with
// [errors.As], rolls the step back, and prints SKIPPED instead of failing.
type SkipError struct {
	// Reason tells why the step or the seeder was skipped. It may be empty.
	Reason string
}

// Error returns the message with the reason, when there is one.
func (e *SkipError) Error() string {
	if e.Reason == "" {
		return "populate: skipped"
	}

	return "populate: skipped: " + e.Reason
}

// Is reports whether target is [ErrSkip].
func (e *SkipError) Is(target error) bool { return target == ErrSkip }
