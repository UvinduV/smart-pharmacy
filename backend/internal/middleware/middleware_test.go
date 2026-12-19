package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"pharmacy/internal/handler"
	"pharmacy/internal/middleware"
	"pharmacy/internal/models"
	"pharmacy/internal/service"
)

func init() { gin.SetMode(gin.TestMode) }

// as logs a request in as a user with the given role, without touching the database.
func as(role models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		handler.SetCurrentUser(c, &models.User{Role: role, Active: true})
	}
}

func do(r *gin.Engine, header string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRequireRole(t *testing.T) {
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }

	tests := []struct {
		name    string
		user    gin.HandlerFunc // nil = not logged in
		allowed []models.Role
		want    int
	}{
		{"admin on admin-only", as(models.RoleAdmin), []models.Role{models.RoleAdmin}, 200},
		{"pharmacist on admin-only", as(models.RolePharmacist), []models.Role{models.RoleAdmin}, 403},
		{"cashier on admin-only", as(models.RoleCashier), []models.Role{models.RoleAdmin}, 403},
		{"cashier on pharmacist-only", as(models.RoleCashier), []models.Role{models.RolePharmacist}, 403},
		{"pharmacist on pharmacist+admin", as(models.RolePharmacist), []models.Role{models.RoleAdmin, models.RolePharmacist}, 200},
		{"cashier on sales roles", as(models.RoleCashier), []models.Role{models.RolePharmacist, models.RoleCashier}, 200},
		{"not logged in", nil, []models.Role{models.RoleAdmin}, 401},
		{"no roles allowed", as(models.RoleAdmin), nil, 403},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			if tc.user != nil {
				r.Use(tc.user)
			}
			r.GET("/x", middleware.RequireRole(tc.allowed...), ok)
			if got := do(r, "").Code; got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestForbiddenUsesStandardErrorFormat(t *testing.T) {
	r := gin.New()
	r.Use(as(models.RoleCashier))
	r.GET("/x", middleware.RequireRole(models.RoleAdmin), func(c *gin.Context) {})
	w := do(r, "")
	if w.Code != 403 || w.Body.String() != `{"error":{"code":"forbidden","message":"you do not have permission to do this"}}` {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
}

// signed builds a token the way the real login does, with a chosen secret and expiry.
func signed(t *testing.T, secret string, exp time.Time) string {
	t.Helper()
	claims := service.Claims{
		Role:             models.RoleAdmin,
		RegisteredClaims: jwt.RegisteredClaims{Subject: "6b262db583e33ba0f4c1ee5e", ExpiresAt: jwt.NewNumericDate(exp)},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// These cases are all rejected before the database is needed, so no repository is wired.
func TestAuthenticateRejectsBadTokens(t *testing.T) {
	auth := service.NewAuthService(nil, "right-secret", time.Hour)
	r := gin.New()
	r.GET("/x", middleware.Authenticate(auth), func(c *gin.Context) { c.Status(http.StatusOK) })

	tests := []struct{ name, header string }{
		{"no header", ""},
		{"wrong scheme", "Basic abc"},
		{"empty bearer", "Bearer "},
		{"garbage token", "Bearer abc.def.ghi"},
		{"wrong secret", "Bearer " + signed(t, "other-secret", time.Now().Add(time.Hour))},
		{"expired", "Bearer " + signed(t, "right-secret", time.Now().Add(-time.Minute))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := do(r, tc.header).Code; got != http.StatusUnauthorized {
				t.Fatalf("got %d, want 401", got)
			}
		})
	}
}
