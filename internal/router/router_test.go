package router_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/modules/auth"
	"github.com/Dzdrgl/go-auth-api/internal/router"
)

// These tests use a real PostgreSQL and Redis. Never point them at a database you care about.
func newServer(t *testing.T, change func(*app.Config)) (*gin.Engine, *app.App) {
	t.Helper()
	dsn, redisAddr := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("TEST_DATABASE_URL and TEST_REDIS_ADDR are not set")
	}
	gin.SetMode(gin.TestMode)
	cfg := &app.Config{
		AppEnv: "production", DatabaseURL: dsn,
		JWTSecret: strings.Repeat("s", 32), JWTIssuer: "test", JWTAudience: "test", JWTAccessTTL: time.Minute,
		RefreshTTL: time.Hour, RefreshPepper: strings.Repeat("p", 32), RateWindow: time.Minute,
	}
	if change != nil {
		change(cfg)
	}
	if err := app.RunMigrations(dsn, "../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	db, err := app.InitGorm(dsn)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := app.InitRedis(redisAddr, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(zap.NewNop(), db, cfg, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(t.Context()) })
	a.SetBlacklist(auth.NewRedisBlacklist(rc, "test:bl:"))
	r, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	return r, a
}

type response struct {
	Status int
	Data   map[string]any
	Error  struct{ Code string }
}

func call(t *testing.T, r http.Handler, method, path, token string, body any, headers ...string) response {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	res := response{Status: w.Code}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res
}

func want(t *testing.T, got response, status int) response {
	t.Helper()
	if got.Status != status {
		t.Fatalf("status = %d, want %d (%+v)", got.Status, status, got.Error)
	}
	return got
}

const password = " correct horse " // spaces are part of the password

func register(t *testing.T, r http.Handler) string {
	t.Helper()
	email := uuid.NewString() + "@example.com"
	want(t, call(t, r, "POST", "/users", "", gin.H{"email": strings.ToUpper(email), "full_name": "Test User", "password": password}), 201)
	return email
}

func login(t *testing.T, r http.Handler, email string) (access, refresh string) {
	t.Helper()
	d := want(t, call(t, r, "POST", "/auth/login", "", gin.H{"email": email, "password": password, "device_id": "phone"}), 200).Data
	return d["access_token"].(string), d["refresh_token"].(string)
}

func refreshWith(t *testing.T, r http.Handler, token, device string) response {
	t.Helper()
	return call(t, r, "POST", "/auth/refresh", "", gin.H{"refresh_token": token, "device_id": device})
}

func TestRegisterAndMe(t *testing.T) {
	r, _ := newServer(t, nil)
	email := register(t, r)
	want(t, call(t, r, "POST", "/users", "", gin.H{"email": email, "full_name": "Again", "password": password}), 409)
	want(t, call(t, r, "POST", "/users", "", gin.H{"email": "bad", "full_name": "x", "password": "1"}), 400)
	want(t, call(t, r, "POST", "/users", "", gin.H{"email": "a" + email, "full_name": "Long", "password": strings.Repeat("ş", 60)}), 400)

	access, _ := login(t, r, email)
	me := want(t, call(t, r, "GET", "/users/me", access, nil), 200).Data
	if me["email"] != email || me["last_login_at"] == nil {
		t.Fatalf("me = %v", me)
	}
	want(t, call(t, r, "GET", "/users/me", "", nil), 401)
	want(t, call(t, r, "GET", "/users", access, nil), 405) // nobody can list other users
}

func TestLoginRejectsWrongPasswordAndDisabledUser(t *testing.T) {
	r, a := newServer(t, nil)
	email := register(t, r)
	want(t, call(t, r, "POST", "/auth/login", "", gin.H{"email": email, "password": "wrong password", "device_id": "phone"}), 401)
	_, refresh := login(t, r, email)
	if err := a.DB().Exec("UPDATE app_users SET is_active = FALSE WHERE email = ?", email).Error; err != nil {
		t.Fatal(err)
	}
	want(t, call(t, r, "POST", "/auth/login", "", gin.H{"email": email, "password": password, "device_id": "phone"}), 401)
	want(t, refreshWith(t, r, refresh, "phone"), 401)
}

func TestRefreshRotatesAndDetectsReuse(t *testing.T) {
	r, _ := newServer(t, nil)
	_, first := login(t, r, register(t, r))
	want(t, refreshWith(t, r, first, "other device"), 401)
	second := want(t, refreshWith(t, r, first, "phone"), 200).Data["refresh_token"].(string)

	want(t, refreshWith(t, r, first, "phone"), 401)  // stolen or replayed token
	want(t, refreshWith(t, r, second, "phone"), 401) // so the whole session is closed
}

func TestLogoutClosesOnlyThisSession(t *testing.T) {
	r, _ := newServer(t, nil)
	email := register(t, r)
	access1, refresh1 := login(t, r, email)
	access2, refresh2 := login(t, r, email)

	want(t, call(t, r, "POST", "/auth/logout", "", nil), 401)
	want(t, call(t, r, "POST", "/auth/logout", access1, nil), 204)
	want(t, call(t, r, "GET", "/users/me", access1, nil), 401)
	want(t, refreshWith(t, r, refresh1, "phone"), 401)

	want(t, call(t, r, "GET", "/users/me", access2, nil), 200)
	want(t, refreshWith(t, r, refresh2, "phone"), 200)
}

func TestLoginRateLimitIgnoresSpoofedHeaders(t *testing.T) {
	r, a := newServer(t, func(c *app.Config) { c.LoginRate = 3 })
	a.Redis().Del(t.Context(), "rl:login:192.0.2.1") // httptest's client address
	body := gin.H{"email": "nobody@example.com", "password": password, "device_id": "phone"}
	for i := range 4 {
		status := 401
		if i == 3 {
			status = 429
		}
		want(t, call(t, r, "POST", "/auth/login", "", body, "X-Forwarded-For", uuid.NewString()[:1]+".1.1.1", "X-Device-ID", uuid.NewString()), status)
	}
}
