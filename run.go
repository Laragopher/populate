package populate

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/event"
)

type runKey struct{}

// run is the state of one invocation: the command, or a [Call] outside one.
// Each invocation owns its own run, so a nested seeder shares the state of its
// parent and two runs never share anything.
type run struct {
	out output
	// store saves the progress of a failed run. It is nil outside the command.
	store *store
	// transactions forces a transaction per step, as --continue does.
	transactions bool
	// loaded holds the steps that a previous run finished. Only these are
	// skipped, so a seeder called twice in one run runs twice.
	loaded progress
	// done holds the steps that finished in the previous runs and this one.
	done progress
}

// Call runs the seeder inside another one, or from any code that has a
// database in ctx. Inside the command, the seeder shares the run of its
// parent, so a failure keeps the progress of both. Elsewhere it prints to the
// application log and saves no progress. The same seeder may be called again,
// for example with other data captured in its steps.
func Call(ctx context.Context, seeder Seeder) error {
	current, ok := ctx.Value(runKey{}).(*run)
	if !ok {
		current = &run{}
		ctx = context.WithValue(ctx, runKey{}, current)
	}

	return current.seeder(ctx, seeder)
}

// seeder runs the phases of the seeder in order: Before, each step, After. A
// failing phase stops the seeder and returns its error.
func (r *run) seeder(ctx context.Context, seeder Seeder) error {
	if err := seeder.validate(); err != nil {
		return err
	}
	transactions := !seeder.NoTransactions || r.transactions
	if seeder.Before != nil {
		if err := seeder.Before(ctx); err != nil {
			if skip, ok := errors.AsType[*SkipError](err); ok {
				r.out.skipped(ctx, seeder.Name, skip.Reason)

				return nil
			}

			return r.fail(ctx, seeder, seeder.Name, err, transactions)
		}
	}
	for _, step := range seeder.Steps {
		if err := r.step(ctx, seeder, step, transactions); err != nil {
			return err
		}
	}
	if seeder.After != nil {
		if err := seeder.After(ctx); err != nil {
			return r.fail(ctx, seeder, seeder.Name, err, transactions)
		}
	}

	return nil
}

// step runs one step: it skips it when a previous run finished it, retries it
// on a unique violation, and records it when it finishes.
func (r *run) step(ctx context.Context, seeder Seeder, step Step, transactions bool) error {
	if r.loaded[seeder.Name][step.id()] {
		r.out.line(ctx, levelInfo, step.Name+"  CONTINUE")

		return nil
	}
	retries := 0
	if transactions {
		retries = step.retries()
	}
	for {
		rec, err := r.attempt(ctx, seeder, step, transactions)
		switch skip, isSkip := errors.AsType[*SkipError](err); {
		case err == nil:
			r.record(seeder.Name, step.id())
			if rec.counted {
				r.out.line(ctx, levelSuccess, fmt.Sprintf("%s  (%d) DONE", step.Name, rec.count))
			} else {
				r.out.line(ctx, levelSuccess, step.Name+"  DONE")
			}

			return nil
		case isSkip:
			r.out.skipped(ctx, step.Name, skip.Reason)

			return nil
		case retries > 0 && db.IsUniqueViolation(err):
			retries--
			r.out.line(ctx, levelWarn, step.Name+"  RETRY UNIQUE")
		default:
			return r.fail(ctx, seeder, step.Name, err, transactions)
		}
	}
}

// attempt runs the step once, in a transaction or savepoint of its own when
// transactions are on, so that an error or a skip rolls back only its writes.
func (r *run) attempt(ctx context.Context, seeder Seeder, step Step, transactions bool) (*result, error) {
	rec := &result{}
	ctx = context.WithValue(ctx, resultKey{}, rec)
	if step.Events == EventsMute || step.Events == EventsInherit && seeder.WithoutEvents {
		ctx = event.Muted(ctx)
	}
	if !transactions {
		return rec, step.Run(ctx)
	}

	return rec, db.Transaction(ctx, step.Run)
}

// record marks the step as finished in this run.
func (r *run) record(seeder, id string) {
	if r.done == nil {
		r.done = progress{}
	}
	if r.done[seeder] == nil {
		r.done[seeder] = map[string]bool{}
	}
	r.done[seeder][id] = true
}

// fail prints the ERROR line for label, lets OnError replace the error, saves
// the progress when the run uses transactions and has a store, and returns the
// error.
func (r *run) fail(ctx context.Context, seeder Seeder, label string, err error, transactions bool) error {
	r.out.line(ctx, levelError, label+"  ERROR")
	if seeder.OnError != nil {
		if replaced := seeder.OnError(ctx, err); replaced != nil {
			err = replaced
		}
	}
	if transactions && r.store != nil {
		err = errors.Join(err, r.store.save(r.done))
	}

	return err
}
