# Populate

[![Tests](https://github.com/Laragopher/populate/actions/workflows/tests.yml/badge.svg?branch=0.x)](https://github.com/Laragopher/populate/actions/workflows/tests.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/laragopher/populate.svg)](https://pkg.go.dev/github.com/laragopher/populate)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Laragopher/populate)](go.mod)
[![License](https://img.shields.io/github/license/Laragopher/populate)](LICENSE.md)

Supercharged, continuable seeders for Laravel Go: steps, transactions, skips and resume.

```go
import "github.com/laragopher/populate"

var Users = populate.Seeder{
	Name: "users",
	Steps: []populate.Step{
		{Name: "Seed normal users", Run: func(ctx context.Context) error {
			return populate.Create(ctx, factories.User, 10)
		}},
		{Name: "Seed the admin", Run: seedAdmin},
	},
}
```

```shell
go run . populate:seed
```

## Keep this package free

[![](https://raw.githubusercontent.com/Laragear/Populate/HEAD/.github/assets/support.png)](https://github.com/sponsors/DarkGhostHunter)

Your support allows me to keep this package free, up-to-date and maintainable. Alternatively, you can **spread the word on social media**.

## Requirements

* Go 1.27 or later
* Laravel Go (`go.laravel.com`) v0.3.0

## Installation

Fire up Go and require it into your project:

```shell
go get github.com/laragopher/populate
```

Then list the package, with your seeders, in your application options:

```go
import (
	laravel "go.laravel.com"

	"github.com/laragopher/populate"
)

app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{populate.New(seeders.Users, seeders.Posts)},
})
```

The application refuses to start when a seeder has no name, no steps, a step without a name or `Run`, two steps with the same ID, or when two seeders share a name.

## Configuration

Populate has no environment variables: everything is code.

| Setting | Source | Default |
|---|---|---|
| Seeders | `populate.New(seeders...)` | none |
| Transactions | `Seeder.NoTransactions` | a transaction per step |
| Events | `Seeder.WithoutEvents`, `Step.Events` | events fire |
| Unique retries | `Step.RetryUnique` | 1 retry |
| Continue folder | code | `storage/framework/seeding` |

## Steps

A `Seeder` is a name and an ordered list of `Step` values. Each step has a name, which is what the command prints, and a `Run` function that receives the context of its transaction:

```go
var Posts = populate.Seeder{
	Name: "posts",
	Steps: []populate.Step{
		{Name: "Seed posts", Run: func(ctx context.Context) error {
			return populate.Create(ctx, factories.Post, 50)
		}},
	},
}
```

Steps run in order. A step that returns an error stops the run and rolls back only its own writes: the steps before it stay.

### Hooks

`Before` runs once before the steps, `After` runs once after them, and `OnError` receives the error of any failing phase. A non-nil return from `OnError` replaces the error:

```go
populate.Seeder{
	Name:    "users",
	Before:  func(ctx context.Context) error { return nil },
	Steps:   steps,
	After:   func(ctx context.Context) error { return nil },
	OnError: func(ctx context.Context, err error) error { return fmt.Errorf("seeding users: %w", err) },
}
```

### Skipping

Return `populate.Skip(reason)` to skip a step. The step is rolled back, so nothing it wrote stays, and the run goes on. Return it from `Before` to skip the whole seeder:

```go
{Name: "Seed demo data", Run: func(ctx context.Context) error {
	if config.From(ctx).App.Env == config.Production {
		return populate.Skip("demo data is not for production")
	}

	return seedDemo(ctx)
}}
```

A skipped step is not recorded as finished, so `--continue` runs it again.

### Counting rows

`populate.Create(ctx, factory, n)` and `populate.Insert(ctx, factory, n)` run the factory and print `(n) DONE`. Call `populate.Count(ctx, n)` to report a count of your own:

```
Seed normal users  (10) DONE
```

### Events

Set `Seeder.WithoutEvents` to mute events in every step, as `event.Muted` does. A step may choose its own mode with `Step.Events`: `populate.EventsInherit` (the default), `populate.EventsMute` or `populate.EventsFire`. `EventsFire` cannot undo a mute that the caller of the seeder applied.

### Retrying unique violations

When a step fails with a unique violation, it runs again in a fresh transaction. `Step.RetryUnique` is the number of retries: `0` means one retry, a negative number disables them. Retries need transactions.

```go
{Name: "Seed slugs", RetryUnique: 3, Run: seedSlugs}
```

## Running

`populate:seed` runs every seeder in the order given to `populate.New`, or only the one you name:

```shell
go run . populate:seed
go run . populate:seed users
```

| Option | Does |
|---|---|
| `--continue` | Resume from a previous failed or incomplete seeding. |
| `--force` | Run in production without asking. |
| `--database=name` | Seed the connection with this name instead of the default. |

Output goes to the console messages, one line per step: `DONE`, `(n) DONE`, `CONTINUE`, `SKIPPED`, `RETRY UNIQUE` and `ERROR`.

### Continuing a failed run

Every step has its own transaction. When a step fails, the progress of the steps before it is saved in `storage/framework/seeding/`, and a finished run deletes it. Fix the problem and run again with `--continue` to skip the steps that already finished:

```shell
go run . populate:seed --continue
```

`--continue` always uses transactions, even for a seeder with `NoTransactions`. The saved progress belongs to the run you resume: a run without `--continue` ignores it, and a saved file never survives a run that finishes.

> [!WARNING]
>
> A stale file from a failed run survives `migrate:fresh` and would skip steps on the next `--continue`. Delete the file, or do not pass `--continue`, after resetting the database.

A step is saved by its ID, which defaults to its name. Set `Step.ID` before renaming a step, so a saved run still matches it.

### Calling a seeder from another

`populate.Call(ctx, seeder)` runs a seeder inside a step. It shares the run of its parent, so the progress of both is saved when a later step fails. Build the seeder with the data it needs, and call it as many times as you want:

```go
func comments(users []models.User) populate.Seeder {
	return populate.Seeder{Name: "comments", Steps: []populate.Step{{Name: "Seed comments", Run: func(ctx context.Context) error {
		return seedComments(ctx, users)
	}}}}
}

{Name: "Seed posts and comments", Run: func(ctx context.Context) error {
	return populate.Call(ctx, comments(users))
}}
```

### With db:seed

Populate registers each seeder in the framework's list too, so `db:seed`, `migrate --seed` and `client.Seed()` run them. There the framework's transaction is the outer one, so each step becomes a savepoint, progress goes to the application log, and there is no `--continue`. `Seeder.Laravel()` returns the same seeder as a `laravel.Seeder`.

An application seeder with the same name replaces the one that Populate registers for the framework, but not the one `populate:seed` runs.

## Testing

Run the command in your tests with the framework client:

```go
client := laraveltest.New(t, options, laraveltest.RefreshDatabase)

client.Command("populate:seed").AssertSuccessful().AssertErrorOutputContains("Seed the admin  DONE")
```

Set `APP_BASE_PATH` to a temporary folder so the continue file does not land in your project.

## Differences from the PHP package

### Dropped features

| PHP feature | Why | Go replacement |
|---|---|---|
| Steps found by reflection (`seed*` methods, `#[SeedStep]`) | Go has no attributes, and `reflect` does not keep declaration order. | The explicit `Steps` list. |
| `#[SeedStep(as:, withoutModelEvents:, retryUnique:)]` | No attributes. | `Step.Name`, `Step.Events`, `Step.RetryUnique`. |
| Step names derived from method names | No method names to derive from. | `Step.Name`, used verbatim. |
| Method injection and constructor injection | No container. | Closures capture what they need. |
| `$this->skip()` from anywhere in the call stack | Go has no exceptions. | Return `populate.Skip()` from the step or from a helper that returns an error. |
| Per-step argument maps in `call()` | No named arguments. | Build the seeder with its data and `populate.Call()` it. |
| `make:super-seeder` and stub publishing | The framework has no seeder generator. | Write the `Seeder` value by hand. |
| Classic `run()` seeders and `WithoutModelEvents` trait | No inheritance or traits. | `laravel.Seeder`, and `Seeder.WithoutEvents`. |
| Dot-leader two-column output and exact colors | `console.Console` has no such component. | Status lines in the console's own style. |
| The root `DatabaseSeeder` class | No class names. | No argument runs every seeder in order. |
| `Populator` and `ContinueData` singletons | Global state is what caused the bugs below. | State per invocation. |

### Fixed bugs

Upstream PRs on Laragear/Populate (base `2.x`): [#6](https://github.com/Laragear/Populate/pull/6) S1, S5, S7; [#7](https://github.com/Laragear/Populate/pull/7) S2, S3; [#8](https://github.com/Laragear/Populate/pull/8) S4; [#9](https://github.com/Laragear/Populate/pull/9) S8; [#10](https://github.com/Laragear/Populate/pull/10) S10; [#11](https://github.com/Laragear/Populate/pull/11) S6, S11, S13 (README note). S9 and S12 have no PR.

| Bug | PHP behavior | Go behavior |
|---|---|---|
| S1 | `--continue` never loads the saved file, so resume only works inside one process. | `--continue` loads the file of the run. |
| S2 | A `skip()` inside a step commits the writes made before it. | A skipped step is rolled back. |
| S3 | A unique retry reruns inside the same transaction, with the partial writes of the failed attempt, and fails on PostgreSQL. | Every attempt is a fresh transaction or savepoint. |
| S4 | A factory step without a count prints the row count of the whole table. | `Create` and `Insert` count the rows they made. |
| S5 | The first seeder of the process decides the transaction flag for all of them. | The flag is per seeder, and `--continue` forces it. |
| S6 | The README names `$usesTransactions`, the code `$useTransactions`. | Not applicable: `NoTransactions` is documented as it is. |
| S7 | A nested seeder deletes the saved progress of its parent. | A nested seeder shares the run of its parent. |
| S8 | A seeder run without a command fails on a null command. | `populate.Call()` and `Seeder.Laravel()` work without a console. |
| S9 | `before()` and `after()` failures skip `onError` and the saved progress. | `OnError` and the saved progress cover every phase. |
| S10, S11, S12 | The `make:super-seeder` tests never run, README typos, weak tests. | Not applicable. |

### Other changes

* `populate:seed` replaces `db:seed --continue`, because Laravel Go does not let a package change `db:seed`.
* `Step.RetryUnique` is a number: `0` means one retry and a negative number disables it, since Go has no `false|int`.
* A continue file that exists but cannot be read, or a directory in its place, is an error instead of an empty run.
* A step records its row count with `populate.Count()` instead of its return value.
* Statuses are printed with the console's markers instead of `~` and `!`, without dot leaders.

## License

This package is open-sourced software licensed under the [MIT License](LICENSE.md).
