package admin_test

import (
	"net/url"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/jeffersongoncalves/laravel-go-admin"
)

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{admin.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Post("/admin/login", func(r *web.Request) *web.Response {
				a, err := admin.Attempt(r, r.FormValue("email"), r.FormValue("password"))
				if err != nil {
					return web.Fail(err)
				}
				if a == nil {
					return web.Text("denied")
				}
				return web.Text("welcome")
			})
			route.Post("/admin/logout", func(r *web.Request) *web.Response {
				admin.Logout(r)
				return web.Text("bye")
			})
			route.Middleware(auth.Via(admin.User)).Get("/admin", func(r *web.Request) *web.Response {
				return web.Text("hello " + r.User[admin.Admin]().Name)
			})
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestAdminLoginBesideTheUserSession(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	ada := must(admin.Register(ctx, "Ada", "ada@acme.com", "secret-pass"))

	if client.Get("/admin").Status == 200 {
		t.Fatal("guest reached /admin")
	}
	client.Post("/admin/login", url.Values{"email": {"ada@acme.com"}, "password": {"wrong"}}).AssertSee("denied")
	client.Post("/admin/login", url.Values{"email": {"ada@acme.com"}, "password": {"secret-pass"}}).AssertSee("welcome")
	client.Get("/admin").AssertOK().AssertSee("hello Ada")

	// A password change ends older admin sessions.
	if err := ada.ChangePassword(ctx, "new-pass-123"); err != nil {
		t.Fatal(err)
	}
	if client.Get("/admin").Status == 200 {
		t.Error("old session survived a password change")
	}

	client.Post("/admin/login", url.Values{"email": {"ada@acme.com"}, "password": {"new-pass-123"}}).AssertSee("welcome")
	client.Get("/admin").AssertOK()
	if err := ada.Deactivate(ctx); err != nil {
		t.Fatal(err)
	}
	if client.Get("/admin").Status == 200 {
		t.Error("deactivated admin still in")
	}
	if err := ada.Activate(ctx); err != nil {
		t.Fatal(err)
	}
	client.Get("/admin").AssertOK()
	client.Post("/admin/logout", nil).AssertSee("bye")
	if client.Get("/admin").Status == 200 {
		t.Error("logged-out admin still in")
	}
}

func TestActiveAdminsAndTheCachedCount(t *testing.T) {
	ctx := newApp(t).Context()
	ada := must(admin.Register(ctx, "Ada", "ada@acme.com", "secret-pass"))
	admins := admin.ActiveAdmins{}
	if must(admins.FindForLogin(ctx, "ada@acme.com")) == nil {
		t.Fatal("active admin not found")
	}
	if err := ada.Deactivate(ctx); err != nil {
		t.Fatal(err)
	}
	if must(admins.FindForLogin(ctx, "ada@acme.com")) != nil {
		t.Error("inactive admin found")
	}
	if err := ada.MarkEmailAsVerified(ctx); err != nil || !must(admin.FindByEmail(ctx, "ada@acme.com")).HasVerifiedEmail() {
		t.Errorf("verify: %v", err)
	}

	if n := must(admin.CachedCount(ctx)); n != 1 {
		t.Errorf("count = %d", n)
	}
	if !must(cache.Has(ctx, admin.CountCacheKey)) {
		t.Error("count not cached")
	}
	bob := must(admin.Register(ctx, "Bob", "bob@acme.com", "secret-pass"))
	if n := must(admin.CachedCount(ctx)); n != 2 {
		t.Errorf("count after create = %d", n)
	}
	if err := model.Delete(ctx, bob); err != nil {
		t.Fatal(err)
	}
	if n := must(admin.CachedCount(ctx)); n != 1 {
		t.Errorf("count after delete = %d", n)
	}
}
