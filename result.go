package populate

import (
	"context"

	"go.laravel.com/factory"
)

type resultKey struct{}

// result holds the row count that one attempt of a step recorded.
type result struct {
	count   int
	counted bool
}

// Count adds n to the row count that a step prints as "(n) DONE". It does
// nothing outside a step.
func Count(ctx context.Context, n int) {
	if rec, ok := ctx.Value(resultKey{}).(*result); ok {
		rec.count += n
		rec.counted = true
	}
}

// Create creates count models with the factory and counts them for the step.
func Create[M any](ctx context.Context, f *factory.Factory[M], count int, states ...func(m *M)) error {
	rows, err := f.CreateMany(ctx, count, states...)
	if err != nil {
		return err
	}
	Count(ctx, len(rows))

	return nil
}

// Insert inserts count models with the factory in bulk and counts them for the
// step.
func Insert[M any](ctx context.Context, f *factory.Factory[M], count int, states ...func(m *M)) error {
	if err := f.InsertMany(ctx, count, states...); err != nil {
		return err
	}
	Count(ctx, count)

	return nil
}
