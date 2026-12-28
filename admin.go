// Package admin is a ready-made Admin model for Laravel for Go: the admins table the
// jeffersongoncalves starter kits share, an admin login that lives beside the app's user
// session (User, Attempt, Login, Logout), a users provider for admin-only apps (ActiveAdmins)
// and a cached admin count kept fresh on create and delete.
package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"
)

// CountCacheKey is the cache key of CachedCount; forgotten whenever an admin is created or
// deleted.
const CountCacheKey = "admins_count"

// SessionKey holds the logged-in admin, kept apart from the user session's keys.
const SessionKey = "admin_auth"

// Admin is the admins table row.
type Admin struct {
	ID int64 `json:"id"`
	// Inactive admins (false) can't log in and are logged out.
	Status          bool                     `json:"status"`
	Name            string                   `json:"name"`
	Email           string                   `json:"email"`
	EmailVerifiedAt *time.Time               `json:"email_verified_at"`
	Password        string                   `json:"-"`
	RememberToken   *string                  `json:"-"`
	AvatarURL       *string                  `json:"avatar_url"`
	CustomFields    *db.JSON[map[string]any] `json:"custom_fields"`
	Locale          *string                  `json:"locale"`
	ThemeColor      *string                  `json:"theme_color"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`
}

func (Admin) TableName() string { return "admins" }

// Register creates an active admin, hashing password.
func Register(ctx context.Context, name, email, password string) (*Admin, error) {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return nil, err
	}
	admin := Admin{Status: true, Name: name, Email: email, Password: hashed}
	if err := model.Create(ctx, &admin); err != nil {
		return nil, err
	}
	return &admin, nil
}

// FindByEmail returns the admin with email, or nil.
func FindByEmail(ctx context.Context, email string) (*Admin, error) {
	admin, err := model.Query[Admin]().WhereEq("email", email).First(ctx)
	return auth.Found(&admin, err)
}

// Active is the query of active admins: add conditions before Get.
func Active() *model.Builder[Admin] { return model.Query[Admin]().WhereEq("status", true) }

// IsActive reports whether the admin may log in.
func (a *Admin) IsActive() bool { return a.Status }

// HasVerifiedEmail reports whether the email is verified.
func (a Admin) HasVerifiedEmail() bool { return a.EmailVerifiedAt != nil }

// EmailForVerification, AuthIdentifier, AuthPassword and AuthRememberToken make Admin an
// auth.Authenticatable and auth.MustVerifyEmail (value receivers: pointers don't satisfy them).
func (a Admin) EmailForVerification() string { return a.Email }

// AuthIdentifier keeps fmt.Sprint(ID), so existing sessions and remember cookies still match.
func (a Admin) AuthIdentifier() string { return strconv.FormatInt(a.ID, 10) }

func (a Admin) AuthPassword() string { return a.Password }

func (a Admin) AuthRememberToken() string {
	if a.RememberToken == nil {
		return ""
	}
	return *a.RememberToken
}

// MarkEmailAsVerified stores the verification time.
func (a *Admin) MarkEmailAsVerified(ctx context.Context) error {
	return model.Update(ctx, a, db.Values{"email_verified_at": time.Now()})
}

// Activate lets the admin log in again.
func (a *Admin) Activate(ctx context.Context) error {
	return model.Update(ctx, a, db.Values{"status": true})
}

// Deactivate keeps the admin out; their sessions end on the next request.
func (a *Admin) Deactivate(ctx context.Context) error {
	return model.Update(ctx, a, db.Values{"status": false})
}

// ChangePassword hashes and stores a new password; older admin sessions stop working.
func (a *Admin) ChangePassword(ctx context.Context, password string) error {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	return model.Update(ctx, a, db.Values{"password": hashed})
}

// CachedCount is the number of admins, cached for a day under CountCacheKey.
func CachedCount(ctx context.Context) (int, error) {
	return cache.Remember(ctx, CountCacheKey, 24*time.Hour, func(ctx context.Context) (int, error) {
		return model.Query[Admin]().Count(ctx)
	})
}

// fingerprint changes whenever the password hash changes, so a password change ends older admin
// sessions.
func fingerprint(admin *Admin) string {
	sum := sha256.Sum256([]byte(admin.Password))
	return hex.EncodeToString(sum[:8])
}

type stored struct {
	ID          int64  `json:"id"`
	Fingerprint string `json:"fingerprint"`
}

// User is the request guard for admin routes, beside the app's user session (an app has one
// auth.Session). Protect routes in the web group (they need the session) with
// route.Middleware(auth.Via(admin.User)) and read the admin with r.User[admin.Admin](). nil when
// nobody is logged in, the admin was deactivated or their password changed since.
func User(r *web.Request) (*Admin, error) {
	saved, ok := r.Session().Value[stored](SessionKey)
	if !ok || saved.ID == 0 {
		return nil, nil
	}
	admin, err := Active().WhereEq("id", saved.ID).First(r)
	found, err := auth.Found(&admin, err)
	if err != nil || found == nil || fingerprint(found) != saved.Fingerprint {
		return nil, err
	}
	return found, nil
}

// Attempt logs in the active admin with email and password, regenerating the session id. nil
// (and no error) for wrong credentials.
func Attempt(r *web.Request, email, password string) (*Admin, error) {
	admin, err := Active().WhereEq("email", email).First(r)
	found, err := auth.Found(&admin, err)
	if err != nil {
		return nil, err
	}
	if found == nil {
		// Hash anyway, so a missing account takes as long as a wrong password.
		_, _ = hash.Make(r, password)
		return nil, nil
	}
	if !hash.Check(password, found.Password) {
		return nil, nil
	}
	Login(r, found)
	return found, nil
}

// Login logs admin in without a password check (after a 2FA step, an invite...).
func Login(r *web.Request, admin *Admin) {
	r.Session().Regenerate()
	r.Session().Put(SessionKey, stored{ID: admin.ID, Fingerprint: fingerprint(admin)})
}

// Logout logs the admin out.
func Logout(r *web.Request) {
	r.Session().Forget(SessionKey)
	r.Session().Regenerate()
}

// ActiveAdmins is the users provider for admin-only apps, where the admin is the app's user:
//
//	Users: []laravel.UserProvider{laravel.Users[admin.Admin](admin.ActiveAdmins{})},
//
// It finds only active admins, so deactivating one logs them out.
type ActiveAdmins struct {
	auth.ModelUsers[Admin]
}

// Find returns the active admin with id, or nil.
func (ActiveAdmins) Find(ctx context.Context, id string) (*Admin, error) {
	admin, err := Active().Find(ctx, id)
	return auth.Found(&admin, err)
}

// FindForLogin returns the active admin with the email, or nil.
func (ActiveAdmins) FindForLogin(ctx context.Context, email string) (*Admin, error) {
	admin, err := Active().WhereEq("email", email).First(ctx)
	return auth.Found(&admin, err)
}

// Package registers the admins migration and the count-cache listeners.
type Package struct{}

// New returns the package.
func New() *Package { return &Package{} }

// Register adds the migration and the listeners that forget CountCacheKey.
func (*Package) Register(app *laravel.Registrar) error {
	app.Migrations(Migrations...)
	app.Listeners(
		laravel.Listen(func(ctx context.Context, _ model.Created[Admin]) error { return cache.Forget(ctx, CountCacheKey) }),
		laravel.Listen(func(ctx context.Context, _ model.Deleted[Admin]) error { return cache.Forget(ctx, CountCacheKey) }),
	)
	return nil
}

// Migrations creates admins; Register adds it.
var Migrations = []db.Migration{{Name: "2026_12_04_500000_create_admins_table", Run: createTable}}

func createTable(ctx context.Context) error {
	return schema.Create(ctx, "admins", func(t *schema.Blueprint) {
		t.ID()
		t.Boolean("status").Default(true)
		t.String("name")
		t.String("email").Unique()
		t.Timestamp("email_verified_at").Nullable()
		t.String("password")
		t.RememberToken()
		t.String("avatar_url").Nullable()
		t.JSON("custom_fields").Nullable()
		t.String("locale").Nullable()
		t.String("theme_color").Nullable()
		t.Timestamps()
	})
}
