package routes

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestParseFixture(t *testing.T) {
	f, err := os.Open("../../testdata/routes.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	list, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, r := range list {
		if r.URI == "/api/posts/{post:slug}" {
			found = r.Name == "posts.show" && r.Handler == "app/handlers/api/posts.Show"
		}
	}
	if !found {
		t.Error("posts.show route missing or wrong")
	}
}

// TestLoadMatchesSnapshot runs the fixture app's route:list and checks the
// saved snapshot is still accurate. Regenerate it with:
//
//	(cd testdata/fixtureapp && go run . route:list --json) | python3 -m json.tool > testdata/routes.fixture.json
func TestLoadMatchesSnapshot(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the fixture app")
	}
	// The fixture's .env is gitignored; without it APP_ENV defaults to
	// production, where the /docs routes are (rightly) not registered.
	t.Setenv("APP_ENV", "local")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	live, err := Load(ctx, "../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("../../testdata/routes.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	saved, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(live, saved) {
		t.Error("testdata/routes.fixture.json is stale; regenerate it (see this test's doc comment)")
	}
}
