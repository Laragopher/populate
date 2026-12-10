package populate

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	laravel "go.laravel.com"
)

// Events chooses whether a step runs with model and application events
// muted, as [event.Muted] does.
type Events int

const (
	// EventsInherit follows [Seeder.WithoutEvents]. It is the zero value.
	EventsInherit Events = iota
	// EventsMute mutes events for the step, even when the seeder does not.
	EventsMute
	// EventsFire lets events fire for the step, even when the seeder mutes
	// them. It cannot undo a mute that the caller of the seeder applied.
	EventsFire
)

// Step is one named part of a [Seeder].
type Step struct {
	// Name is the text printed for the step. It is required.
	Name string
	// ID keys the step in the continue file. It defaults to Name, so set it
	// when you want to rename a step without losing a saved run.
	ID string
	// Events chooses the event mode of the step.
	Events Events
	// RetryUnique is how many times the step is retried when it fails with a
	// unique violation. Zero means one retry, a negative number disables
	// retries. Retries need transactions.
	RetryUnique int
	// Run does the work of the step with ctx, which carries the step's
	// transaction. Return [Skip] to skip the step and roll its writes back.
	Run func(ctx context.Context) error
}

// id returns the key of the step in the continue file.
func (s Step) id() string { return cmp.Or(s.ID, s.Name) }

// retries returns how many retries the step allows.
func (s Step) retries() int {
	switch {
	case s.RetryUnique < 0:
		return 0
	case s.RetryUnique == 0:
		return 1
	}

	return s.RetryUnique
}

// Seeder is a named list of [Step] values that run in order, each in its own
// transaction. List seeders in [New].
type Seeder struct {
	// Name identifies the seeder on the command line and in the continue file.
	Name string
	// WithoutEvents mutes events for every step that inherits the mode.
	WithoutEvents bool
	// NoTransactions runs the steps without a transaction each. A run with
	// --continue always uses them. Without transactions a failed run saves no
	// progress and steps do not retry.
	NoTransactions bool
	// Before runs once before the steps. Return [Skip] to skip the whole
	// seeder. Any other error fails the run.
	Before func(ctx context.Context) error
	// Steps run in order. A seeder needs at least one.
	Steps []Step
	// After runs once after the last step.
	After func(ctx context.Context) error
	// OnError receives the error of a failed phase. A non-nil return replaces
	// the error that the run returns.
	OnError func(ctx context.Context, err error) error
}

// Skip returns the error that skips a step or, from Before, the whole seeder.
// A skipped step rolls its writes back and is run again by a later --continue.
func Skip(reason string) error { return &SkipError{Reason: reason} }

// validate checks that the seeder can run and returns the first mistake.
func (s Seeder) validate() error {
	if s.Name == "" {
		return errors.New("populate: a seeder needs a name")
	}
	if len(s.Steps) == 0 {
		return &NoStepsError{Seeder: s.Name}
	}
	seen := map[string]bool{}
	for i, step := range s.Steps {
		switch {
		case step.Name == "":
			return fmt.Errorf("populate: seeder %q step %d needs a name", s.Name, i)
		case step.Run == nil:
			return fmt.Errorf("populate: seeder %q step %q has no Run function", s.Name, step.Name)
		case seen[step.id()]:
			return fmt.Errorf("populate: seeder %q has two steps with the ID %q", s.Name, step.id())
		}
		seen[step.id()] = true
	}

	return nil
}

// Laravel returns the seeder as a [laravel.Seeder], so db:seed, migrate --seed
// and the test client run it too. Inside that run the framework's transaction
// is the outer one, so each step becomes a savepoint. There is no console and
// no continue: progress goes to the application log.
func (s Seeder) Laravel() laravel.Seeder {
	return laravel.Seeder{
		Name: s.Name,
		Run:  func(ctx context.Context) error { return Call(ctx, s) },
	}
}
