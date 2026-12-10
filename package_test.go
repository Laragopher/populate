package populate_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/laragopher/metatesting"

	"github.com/laragopher/populate"
)

func TestRegisterRejectsInvalidSeeders(t *testing.T) {
	run := func(context.Context) error { return nil }
	ok := populate.Step{Name: "one", Run: run}

	tests := map[string]struct {
		seeders []populate.Seeder
		want    string
	}{
		"no name":          {[]populate.Seeder{{Steps: []populate.Step{ok}}}, "populate: a seeder needs a name"},
		"no steps":         {[]populate.Seeder{{Name: "users"}}, `populate: seeder "users" has no steps`},
		"unnamed step":     {[]populate.Seeder{{Name: "users", Steps: []populate.Step{{Run: run}}}}, `populate: seeder "users" step 0 needs a name`},
		"step without Run": {[]populate.Seeder{{Name: "users", Steps: []populate.Step{{Name: "one"}}}}, `populate: seeder "users" step "one" has no Run function`},
		"same step ID":     {[]populate.Seeder{{Name: "users", Steps: []populate.Step{ok, {Name: "two", ID: "one", Run: run}}}}, `populate: seeder "users" has two steps with the ID "one"`},
		"same seeder":      {[]populate.Seeder{{Name: "users", Steps: []populate.Step{ok}}, {Name: "users", Steps: []populate.Step{ok}}}, `populate: two seeders are named "users"`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := metatesting.Start(t, nil, populate.New(test.seeders...))

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Start() = %v, want an error with %q", err, test.want)
			}
		})
	}
}

func TestRegisterNoSteps(t *testing.T) {
	err := metatesting.Start(t, nil, populate.New(populate.Seeder{Name: "users"}))

	if !errors.Is(err, populate.ErrNoSteps) {
		t.Errorf("Start() = %v, want ErrNoSteps", err)
	}
}

func TestRegisterAcceptsNoSeeders(t *testing.T) {
	if err := metatesting.Start(t, nil, populate.New()); err != nil {
		t.Errorf("Start() = %v, want nil", err)
	}
}
