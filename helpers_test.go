package populate_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/laragopher/populate"
)

var migrations = []db.Migration{{
	Name: "2026_01_01_000000_create_things_table",
	Run: func(ctx context.Context) error {
		return schema.Create(ctx, "things", func(t *schema.Blueprint) {
			t.ID()
			t.String("name").Unique()
		})
	},
}}

// app is a test application with the populate package and a storage folder
// of its own.
type app struct {
	*laraveltest.Client
	base string
}

// file returns the path of a file in the continue folder.
func (a *app) file(name string) string {
	return filepath.Join(a.base, "storage", "framework", "seeding", name)
}

// newApp boots an application on in-memory sqlite, with the seeders listed in
// the package.
func newApp(t testing.TB, seeders ...populate.Seeder) *app {
	t.Helper()

	return newAppEnv(t, nil, seeders...)
}

func newAppEnv(t testing.TB, env map[string]string, seeders ...populate.Seeder) *app {
	t.Helper()
	base := t.TempDir()
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_BASE_PATH": base}
	for name, value := range env {
		vars[name] = value
	}

	return &app{base: base, Client: laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{populate.New(seeders...)},
		Migrations: migrations,
	}, laraveltest.Env(vars), laraveltest.RefreshDatabase)}
}

// insert adds a row to the things table.
func insert(ctx context.Context, name string) error {
	return db.Table("things").Insert(ctx, db.Values{"name": name})
}

// step returns a step that inserts a row named after the step.
func step(name string) populate.Step {
	return populate.Step{Name: name, Run: func(ctx context.Context) error { return insert(ctx, name) }}
}

// readFile returns the contents of a file, failing the test when it is missing.
func readFile(t testing.TB, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(contents)
}
