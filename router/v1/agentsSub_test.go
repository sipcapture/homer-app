package apirouterv1

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/sipcapture/homer-app/auth"
	"github.com/sipcapture/homer-app/model"
)

func TestRouteAgentsubApis_requiresAdminForMutations(t *testing.T) {
	e := echo.New()
	group := e.Group("/api/v3")
	group.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("user", &jwt.Token{
				Claims: &auth.JwtUserClaim{
					UserName:  "regular-user",
					UserAdmin: false,
					UserGroup: "user",
				},
			})
			return next(c)
		}
	})

	RouteAgentsubApis(group, nil)

	for _, tc := range []struct {
		method string
		target string
	}{
		{http.MethodPut, "/api/v3/agent/subscribe/test-guid"},
		{http.MethodDelete, "/api/v3/agent/subscribe/test-guid"},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for non-admin user, got %d", rec.Code)
			}
		})
	}
}

func TestRouteAgentsubApis_nonAdminAuthTokenForbiddenOnMutations(t *testing.T) {
	e := echo.New()
	group := e.Group("/api/v3")
	group.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Set("authtoken", model.KeyContext{
				UserName:  "token-user",
				UserAdmin: false,
				UserGroup: "user",
				AuthKey:   "non-admin-token",
			})
			return next(c)
		}
	})

	RouteAgentsubApis(group, nil)

	for _, tc := range []struct {
		method string
		target string
	}{
		{http.MethodPut, "/api/v3/agent/subscribe/test-guid"},
		{http.MethodDelete, "/api/v3/agent/subscribe/test-guid"},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for non-admin auth token, got %d", rec.Code)
			}
		})
	}
}

func TestIsAdmin_allowsAdminJWTAndAdminAuthToken(t *testing.T) {
	e := echo.New()
	e.PUT("/admin-check", auth.IsAdmin(func(c echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	}))

	t.Run("admin JWT", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/admin-check", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user", &jwt.Token{
			Claims: &auth.JwtUserClaim{
				UserName:  "admin-user",
				UserAdmin: true,
				UserGroup: "admin",
			},
		})
		if err := auth.IsAdmin(func(c echo.Context) error {
			return c.NoContent(http.StatusNoContent)
		})(c); err != nil {
			t.Fatalf("admin JWT should pass IsAdmin: %v", err)
		}
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 from stub handler, got %d", rec.Code)
		}
	})

	t.Run("admin auth token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/admin-check", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("authtoken", model.KeyContext{
			UserName:  "token-admin",
			UserAdmin: true,
			UserGroup: "admin",
			AuthKey:   "admin-token",
		})
		if err := auth.IsAdmin(func(c echo.Context) error {
			return c.NoContent(http.StatusNoContent)
		})(c); err != nil {
			t.Fatalf("admin auth token should pass IsAdmin: %v", err)
		}
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 from stub handler, got %d", rec.Code)
		}
	})
}

func TestRouteAgentsubApis_registersExpectedRoutes(t *testing.T) {
	e := echo.New()
	group := e.Group("/api/v3")
	RouteAgentsubApis(group, nil)

	want := map[string]bool{
		http.MethodPut + " /api/v3/agent/subscribe/:guid":     true,
		http.MethodDelete + " /api/v3/agent/subscribe/:guid":  true,
		http.MethodGet + " /api/v3/agent/subscribe":           true,
		http.MethodGet + " /api/v3/agent/subscribe/:guid":     true,
		http.MethodGet + " /api/v3/agent/type/:type":          true,
		http.MethodPost + " /api/v3/agent/search/:guid/:type": true,
	}
	for _, r := range e.Routes() {
		delete(want, r.Method+" "+r.Path)
	}
	if len(want) != 0 {
		t.Fatalf("missing expected agent subscribe routes: %#v", want)
	}
}
