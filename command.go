package populate

import (
	"context"
	"flag"
	"fmt"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// seedCommand is populate:seed. Laravel runs each invocation on a fresh copy,
// so the flags never leak between runs.
type seedCommand struct {
	seeders []Seeder

	resume   bool
	force    bool
	database string
}

// Name returns the name of the command.
func (*seedCommand) Name() string { return "populate:seed" }

// Description returns the one-line summary of the command.
func (*seedCommand) Description() string { return "Seed the database with Populate seeders" }

// Arguments declares the optional seeder name.
func (*seedCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "SEEDER", Description: "The seeder to run; omit it to run every seeder"}}
}

// Flags declares --continue, --force and --database.
func (cmd *seedCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.resume, "continue", false, "Resume from a previous failed or incomplete seeding")
	flags.BoolVar(&cmd.force, "force", false, "Run without asking in production")
	flags.StringVar(&cmd.database, "database", "", "Seed the connection with this `name`, instead of the default database")
}

// Run seeds the named seeder, or every seeder in order. With --continue it
// skips the steps that a failed run finished. A failed step saves the progress
// and a finished run deletes it.
func (cmd *seedCommand) Run(ctx context.Context, c *console.Console) error {
	seeders, key, err := cmd.target(c.Args)
	if err != nil {
		return err
	}
	if len(seeders) == 0 {
		c.Info("No seeders found.")

		return nil
	}
	if ctx, err = cmd.connect(ctx); err != nil {
		return err
	}
	if err := cmd.confirm(ctx, c); err != nil {
		return err
	}

	current := &run{
		out:          output{c},
		store:        newStore(config.From(ctx).App.StoragePath("framework", "seeding"), key),
		transactions: cmd.resume,
	}
	if cmd.resume {
		if current.loaded, err = current.store.load(); err != nil {
			return err
		}
		if len(current.loaded) > 0 {
			c.Info("Continuing from previous incomplete seeding.")
		}
	}
	current.done = current.loaded.clone()
	ctx = context.WithValue(ctx, runKey{}, current)
	for _, seeder := range seeders {
		if err := current.seeder(ctx, seeder); err != nil {
			return err
		}
	}
	if err := current.store.remove(); err != nil {
		return err
	}
	c.Success("Database seeded.")

	return nil
}

// target returns the seeders to run and the key of their continue file: the
// named seeder, or every seeder.
func (cmd *seedCommand) target(args []string) ([]Seeder, string, error) {
	if len(args) == 0 {
		return cmd.seeders, "all", nil
	}
	at := slices.IndexFunc(cmd.seeders, func(seeder Seeder) bool { return seeder.Name == args[0] })
	if at < 0 {
		names := make([]string, len(cmd.seeders))
		for i, seeder := range cmd.seeders {
			names[i] = seeder.Name
		}

		return nil, "", &UnknownSeederError{Name: args[0], Known: names}
	}

	return cmd.seeders[at : at+1], "seeder-" + args[0], nil
}

// connect binds ctx to the --database connection, when one is given. A name
// that is not a connection is an error, since it comes from the command line.
func (cmd *seedCommand) connect(ctx context.Context) (context.Context, error) {
	if cmd.database == "" {
		return ctx, nil
	}
	if _, ok := config.From(ctx).Database.Connections[cmd.database]; !ok {
		return nil, fmt.Errorf("populate: database connection %q isn't defined", cmd.database)
	}

	return db.Connection(ctx, cmd.database), nil
}

// confirm asks before seeding a production database, unless --force was given.
func (cmd *seedCommand) confirm(ctx context.Context, c *console.Console) error {
	if cmd.force || config.From(ctx).App.Env != config.Production {
		return nil
	}
	c.Warn("The application is in production.")
	confirmed, err := c.Confirm(ctx, "Are you sure you want to run this command?", false)
	if err != nil {
		return err
	}
	if !confirmed {
		c.Info("Command cancelled.")

		return console.Exit(1)
	}

	return nil
}
