package apirouterv1

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/sipcapture/homer-app/auth"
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
