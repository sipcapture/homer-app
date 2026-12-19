//go:build cgo

package apirouterv1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jinzhu/gorm"
	_ "github.com/jinzhu/gorm/dialects/sqlite"
	"github.com/labstack/echo/v4"
	"github.com/sipcapture/homer-app/config"
	"github.com/sipcapture/homer-app/model"
	"gopkg.in/go-playground/validator.v9"
)

const (
	authKeyTestAgentGUID = "eacdae5b-4203-40a2-b388-969312ffcffe"
	authKeyTestBody      = `{"uuid":"eacdae5b-4203-40a2-b388-969312ffcffe","gid":10,"host":"10.0.0.1","port":8080,"protocol":"http","path":"/api/search","node":"node1","type":"cdr","ttl":300}`
)

// testValidator is a copy of main.CustomValidator so c.Validate works in tests.
type testValidator struct {
	v *validator.Validate
}

func (tv *testValidator) Validate(i interface{}) error {
	return tv.v.Struct(i)
}

func openAuthKeyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.AutoMigrate(&model.TableAuthToken{}, &model.TableAgentLocationSession{}).Error; err != nil {
		t.Fatalf("migrate: %v", err)
	}

	active := true
	tokenA := model.TableAuthToken{
		GUID:          "token-guid-a",
		Name:          "agent-a",
		Token:         "secret-a",
		UserObject:    []byte(`{"username":"a","usergroup":"user"}`),
		CreateDate:    time.Now(),
		LastUsageDate: time.Now(),
		ExpireDate:    time.Now().Add(time.Hour),
		Active:        &active,
	}
	tokenB := model.TableAuthToken{
		GUID:          "token-guid-b",
		Name:          "agent-b",
		Token:         "secret-b",
		UserObject:    []byte(`{"username":"b","usergroup":"user"}`),
		CreateDate:    time.Now(),
		LastUsageDate: time.Now(),
		ExpireDate:    time.Now().Add(time.Hour),
		Active:        &active,
	}
	if err := db.Create(&tokenA).Error; err != nil {
		t.Fatalf("create token A: %v", err)
	}
	if err := db.Create(&tokenB).Error; err != nil {
		t.Fatalf("create token B: %v", err)
	}
	return db
}

func newAuthKeyEcho(t *testing.T, db *gorm.DB) *echo.Echo {
	t.Helper()
	e := echo.New()
	e.Validator = &testValidator{v: validator.New()}

	prevHeader := config.Setting.AUTH_SETTINGS.AuthTokenHeader
	config.Setting.AUTH_SETTINGS.AuthTokenHeader = "Auth-Token"
	t.Cleanup(func() {
		config.Setting.AUTH_SETTINGS.AuthTokenHeader = prevHeader
	})

	RouteAgentsubAuthKeyApis(e.Group("/api/v3"), db)
	return e
}

func registerAgent(e *echo.Echo, token, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, "/api/v3/agent/subscribe", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Auth-Token", token)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func agentRowCount(t *testing.T, db *gorm.DB, guid string) int {
	t.Helper()
	var n int
	if err := db.Table("agent_location_session").Where("guid = ?", guid).Count(&n).Error; err != nil {
		t.Fatalf("count agent rows for %s: %v", guid, err)
	}
	return n
}

func loadAgentRow(t *testing.T, db *gorm.DB, guid string) model.TableAgentLocationSession {
	t.Helper()
	var row model.TableAgentLocationSession
	if err := db.Table("agent_location_session").Where("guid = ?", guid).First(&row).Error; err != nil {
		t.Fatalf("load agent row %s: %v", guid, err)
	}
	return row
}

func TestAddAgentsubWithKey_Ownership(t *testing.T) {
	db := openAuthKeyTestDB(t)
	e := newAuthKeyEcho(t, db)

	code, body := registerAgent(e, "secret-a", authKeyTestBody)
	if code != http.StatusCreated {
		t.Fatalf("first registration with token A: got %d %s, want 201", code, body)
	}
	row := loadAgentRow(t, db, authKeyTestAgentGUID)
	if row.TokenGUID != "token-guid-a" {
		t.Fatalf("first registration token_guid = %q, want %q", row.TokenGUID, "token-guid-a")
	}

	code, body = registerAgent(e, "secret-a", authKeyTestBody)
	if code != http.StatusCreated {
		t.Fatalf("re-registration with token A: got %d %s, want 201", code, body)
	}
	if n := agentRowCount(t, db, authKeyTestAgentGUID); n != 1 {
		t.Fatalf("after re-registration with token A: row count = %d, want 1", n)
	}
	row = loadAgentRow(t, db, authKeyTestAgentGUID)
	if row.TokenGUID != "token-guid-a" {
		t.Fatalf("after re-registration token_guid = %q, want %q", row.TokenGUID, "token-guid-a")
	}

	code, body = registerAgent(e, "secret-b", authKeyTestBody)
	if code != http.StatusForbidden {
		t.Fatalf("token B against live row owned by A: got %d %s, want 403", code, body)
	}
	if !strings.Contains(body, "owned by another auth token") {
		t.Fatalf("token B against live row: body %q does not mention ownership", body)
	}
	if n := agentRowCount(t, db, authKeyTestAgentGUID); n != 1 {
		t.Fatalf("token B 403 must not delete the live row: count = %d, want 1", n)
	}
	row = loadAgentRow(t, db, authKeyTestAgentGUID)
	if row.TokenGUID != "token-guid-a" {
		t.Fatalf("after token B 403, token_guid = %q, want %q", row.TokenGUID, "token-guid-a")
	}

	past := time.Now().Add(-time.Minute)
	if err := db.Table("agent_location_session").Where("guid = ?", authKeyTestAgentGUID).Update("expire_date", past).Error; err != nil {
		t.Fatalf("expire agent row: %v", err)
	}
	code, body = registerAgent(e, "secret-b", authKeyTestBody)
	if code != http.StatusCreated {
		t.Fatalf("token B after expiry: got %d %s, want 201", code, body)
	}
	if n := agentRowCount(t, db, authKeyTestAgentGUID); n != 1 {
		t.Fatalf("after token B takeover: row count = %d, want 1", n)
	}
	row = loadAgentRow(t, db, authKeyTestAgentGUID)
	if row.TokenGUID != "token-guid-b" {
		t.Fatalf("after token B takeover, token_guid = %q, want %q", row.TokenGUID, "token-guid-b")
	}
	if !row.ExpireDate.After(time.Now()) {
		t.Fatalf("after token B takeover, expire_date = %v, want in the future", row.ExpireDate)
	}
}

func TestAddAgentsubWithKey_UnknownToken(t *testing.T) {
	db := openAuthKeyTestDB(t)
	e := newAuthKeyEcho(t, db)

	code, body := registerAgent(e, "nope", authKeyTestBody)
	if code != http.StatusBadRequest {
		t.Fatalf("unknown token: got %d %s, want 400", code, body)
	}
	if n := agentRowCount(t, db, authKeyTestAgentGUID); n != 0 {
		t.Fatalf("unknown token must not create a row: count = %d, want 0", n)
	}
}

func TestAddAgentsubWithKey_LegacyRowClaimable(t *testing.T) {
	db := openAuthKeyTestDB(t)
	e := newAuthKeyEcho(t, db)

	legacy := model.TableAgentLocationSession{
		GUID:       authKeyTestAgentGUID,
		Gid:        10,
		Host:       "10.0.0.1",
		Port:       8080,
		Protocol:   "http",
		Path:       "/api/search",
		Node:       "node1",
		Type:       "cdr",
		TokenGUID:  "",
		CreateDate: time.Now(),
		ExpireDate: time.Now().Add(time.Hour),
		Active:     1,
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatalf("insert legacy agent row: %v", err)
	}

	code, body := registerAgent(e, "secret-b", authKeyTestBody)
	if code != http.StatusCreated {
		t.Fatalf("claim legacy row with token B: got %d %s, want 201", code, body)
	}
	if n := agentRowCount(t, db, authKeyTestAgentGUID); n != 1 {
		t.Fatalf("after claiming legacy row: count = %d, want 1", n)
	}
	row := loadAgentRow(t, db, authKeyTestAgentGUID)
	if row.TokenGUID != "token-guid-b" {
		t.Fatalf("claimed legacy row token_guid = %q, want %q", row.TokenGUID, "token-guid-b")
	}
}
