//go:build cgo

package service

import (
	"testing"
	"time"

	"github.com/jinzhu/gorm"
	_ "github.com/jinzhu/gorm/dialects/sqlite"
	"github.com/sipcapture/homer-app/model"
)

func TestCanReplaceAgentsub(t *testing.T) {
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Minute)
	tests := []struct {
		name      string
		existing  *model.TableAgentLocationSession
		tokenGUID string
		want      bool
	}{
		{name: "missing row", existing: nil, tokenGUID: "tok-a", want: true},
		{name: "unowned legacy row", existing: &model.TableAgentLocationSession{TokenGUID: "", ExpireDate: future}, tokenGUID: "tok-a", want: true},
		{name: "same token", existing: &model.TableAgentLocationSession{TokenGUID: "tok-a", ExpireDate: future}, tokenGUID: "tok-a", want: true},
		{name: "different token", existing: &model.TableAgentLocationSession{TokenGUID: "tok-a", ExpireDate: future}, tokenGUID: "tok-b", want: false},
		{name: "expired row owned by another token", existing: &model.TableAgentLocationSession{TokenGUID: "tok-a", ExpireDate: past}, tokenGUID: "tok-b", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanReplaceAgentsub(tc.existing, tc.tokenGUID); got != tc.want {
				t.Fatalf("CanReplaceAgentsub() = %v, want %v", got, tc.want)
			}
		})
	}
}

func openAgentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.AutoMigrate(&model.TableAuthToken{}, &model.TableAgentLocationSession{}).Error; err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestAddAgentsubOwnershipViaService(t *testing.T) {
	db := openAgentTestDB(t)
	svc := &AgentsubService{ServiceConfig: ServiceConfig{Session: db}}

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

	agentGUID := "agent-guid-1"

	gotA, err := svc.GetAuthKeyByHeaderToken("secret-a")
	if err != nil {
		t.Fatalf("lookup token A: %v", err)
	}
	if gotA.GUID != tokenA.GUID {
		t.Fatalf("token A GUID = %q, want %q", gotA.GUID, tokenA.GUID)
	}

	existing, err := svc.GetAgentsubRecordAgainstGUID(agentGUID)
	if err != nil {
		t.Fatalf("lookup missing agent: %v", err)
	}
	if !CanReplaceAgentsub(existing, gotA.GUID) {
		t.Fatal("expected first registration to be allowed")
	}

	row := model.TableAgentLocationSession{
		GUID:       agentGUID,
		Gid:        10,
		Host:       "10.0.0.1",
		Port:       8080,
		Protocol:   "http",
		Path:       "/api/search",
		Node:       "node-a",
		Type:       "cdr",
		TokenGUID:  gotA.GUID,
		CreateDate: time.Now(),
		ExpireDate: time.Now().Add(time.Hour),
		Active:     1,
	}
	if _, err := svc.AddAgentsub(row); err != nil {
		t.Fatalf("add agent: %v", err)
	}

	existing, err = svc.GetAgentsubRecordAgainstGUID(agentGUID)
	if err != nil || existing == nil {
		t.Fatalf("reload agent: existing=%v err=%v", existing, err)
	}
	if !CanReplaceAgentsub(existing, gotA.GUID) {
		t.Fatal("same token should be allowed to re-register")
	}

	gotB, err := svc.GetAuthKeyByHeaderToken("secret-b")
	if err != nil {
		t.Fatalf("lookup token B: %v", err)
	}
	if CanReplaceAgentsub(existing, gotB.GUID) {
		t.Fatal("different token must not replace owned registration")
	}

	// Legacy unowned row remains replaceable once.
	unownedGUID := "agent-guid-legacy"
	if _, err := svc.AddAgentsub(model.TableAgentLocationSession{
		GUID:       unownedGUID,
		Gid:        10,
		Host:       "10.0.0.2",
		Port:       8080,
		Protocol:   "http",
		Path:       "/api/search",
		Node:       "node-legacy",
		Type:       "cdr",
		CreateDate: time.Now(),
		ExpireDate: time.Now().Add(time.Hour),
		Active:     1,
	}); err != nil {
		t.Fatalf("add legacy agent: %v", err)
	}
	legacy, err := svc.GetAgentsubRecordAgainstGUID(unownedGUID)
	if err != nil || legacy == nil {
		t.Fatalf("reload legacy agent: %v", err)
	}
	if !CanReplaceAgentsub(legacy, gotB.GUID) {
		t.Fatal("unowned legacy row should be replaceable")
	}
}
