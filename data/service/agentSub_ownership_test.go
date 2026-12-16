package service

import (
	"testing"
	"time"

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
