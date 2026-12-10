// Package populate replaces one-function seeders with seeders made of named
// steps, built for go.laravel.com applications. Each step runs in its own
// transaction, can be skipped, retried on a unique violation, and resumed
// after a failure with populate:seed --continue. List [New] in
// laravel.Options.Packages with the application's seeders.
package populate

import (
	"fmt"

	laravel "go.laravel.com"
)

// Package registers the populate:seed command and the seeders. List it in
// laravel.Options.Packages.
type Package struct {
	seeders []Seeder
}

// New returns the package for the seeders. With no argument, populate:seed
// runs every seeder in the order given here.
func New(seeders ...Seeder) *Package {
	return &Package{seeders: seeders}
}

// Register checks the seeders, then adds populate:seed and, through
// [Seeder.Laravel], each seeder to the framework's list, so db:seed,
// migrate --seed and the test client run them too. It returns an error that
// stops the application from starting when a seeder is invalid or two seeders
// share a name.
func (p *Package) Register(app *laravel.Registrar) error {
	names := map[string]bool{}
	adapted := make([]laravel.Seeder, len(p.seeders))
	for i, seeder := range p.seeders {
		if err := seeder.validate(); err != nil {
			return err
		}
		if names[seeder.Name] {
			return fmt.Errorf("populate: two seeders are named %q", seeder.Name)
		}
		names[seeder.Name] = true
		adapted[i] = seeder.Laravel()
	}
	app.Seeders(adapted...)
	app.Commands(&seedCommand{seeders: p.seeders})

	return nil
}
