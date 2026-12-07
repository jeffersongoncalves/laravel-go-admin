![Laravel Go Admin](banners/laravel-go-admin.png)

# Laravel Go Admin

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-admin?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-admin/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-admin/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-admin/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-admin?style=flat-square)](LICENSE.md)

A ready-made `Admin` model for [Laravel for Go](https://go.laravel.com): the `admins` table the jeffersongoncalves starter kits share, an admin login that lives beside the app's user session, a users provider for admin-only apps and a cached admin count kept fresh on create and delete.

Go port of [jeffersongoncalves/laravel-admin](https://github.com/jeffersongoncalves/laravel-admin).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-admin
```

```go
import "github.com/jeffersongoncalves/laravel-go-admin"

laravel.Options{
	Packages: []laravel.Package{admin.New()}, // admins migration + count-cache listeners
}
```

The `admins` table has `status` (default true), `name`, `email` (unique), `email_verified_at`, `password`, `remember_token`, `avatar_url`, `custom_fields` (JSON), `locale`, `theme_color` and timestamps.

## Admin login beside the users

An app has one `auth.Session`, for its users. Admins log in through the session too, under their own key (`admin_auth`), and `admin.User` is the request guard for admin routes. Keep those routes in the `web` group: they need the session.

```go
Web: func(route *routing.Router, cfg *config.Config) {
	route.Post("/admin/login", func(r *web.Request) *web.Response {
		a, err := admin.Attempt(r, r.FormValue("email"), r.FormValue("password"))
		if err != nil {
			return web.Fail(err)
		}
		if a == nil {
			return web.Text("These credentials do not match our records.").WithStatus(422)
		}
		return web.Redirect("/admin")
	})
	route.Middleware(auth.Via(admin.User)).Get("/admin", func(r *web.Request) *web.Response {
		return web.Text("hello " + r.User[admin.Admin]().Name)
	})
}
```

`Attempt` checks the password of an active admin and regenerates the session id; `Login` logs one in without a password (after a 2FA step); `Logout` forgets the key. The stored session carries a fingerprint of the password hash: deactivating the admin or changing their password ends their sessions on the next request.

## Admin-only apps

When the admin is the app's only user, use the provider and the regular `auth.Session` instead:

```go
Users: []laravel.UserProvider{laravel.Users[admin.Admin](admin.ActiveAdmins{})},
Middleware: func(m *laravel.Middleware, cfg *config.Config) {
	m.Web.Append(auth.Session[admin.Admin]{})
},
```

## Usage

```go
ada, err := admin.Register(ctx, "Ada", "ada@acme.com", "secret-pass")
admin.FindByEmail(ctx, "ada@acme.com")
admin.Active()                    // query of active admins
ada.Deactivate(ctx)               // logged out on the next request
ada.ChangePassword(ctx, "new-pass-123")
ada.MarkEmailAsVerified(ctx)
admin.CachedCount(ctx)            // cached for a day under "admins_count"
```

`CachedCount` is forgotten on `model.Created[admin.Admin]` and `model.Deleted[admin.Admin]` (a bulk query delete fires no event).

## Errors

Every database call returns an `error`; lookups and `Attempt` return `nil` (not an error) when nothing matches. Differences from the PHP package: the admin guard is a request guard over the session instead of a second session guard in `config/auth.php`.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
