package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/auth"
)

func TestEveryOperationHasARole(t *testing.T) {
	ops := reflect.TypeFor[generated.StrictServerInterface]()
	for i := range ops.NumMethod() {
		if _, ok := roleTable[ops.Method(i).Name]; !ok {
			t.Errorf("%s has no entry in roleTable", ops.Method(i).Name)
		}
	}
	for name, a := range roleTable {
		if _, ok := ops.MethodByName(name); !ok {
			t.Errorf("roleTable has %s, which isn't an operation", name)
		}
		kinds := 0
		for _, set := range []bool{a.roles != nil, a.anySession, a.connectToken, a.botToken} {
			if set {
				kinds++
			}
		}
		// An empty roles slice is a roles entry that lets nobody in, which only
		// AURO-161's closed operations used until AURO-162 served them. AURO-208's
		// unbuilt operations name the readers instead.
		if a.roles != nil && len(a.roles) == 0 {
			t.Errorf("%s names no role, so nobody may use it", name)
		}
		if kinds != 1 {
			t.Errorf("%s has %d kinds of entry, want exactly one of roles, anySession, connectToken and botToken", name, kinds)
		}
	}
}

func TestRequireRole(t *testing.T) {
	reached := func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) { return "reached", nil }
	session := func(roles ...string) context.Context {
		return withSession(t.Context(), auth.Session{Roles: roles})
	}
	const connectRefused = "Auro Connect can't use this operation."
	for _, c := range []struct {
		name      string
		operation string
		ctx       context.Context
		want      bool
		title     string // of the refusal, when it matters
	}{
		{"a role the operation names", "DecisionsList", session("approver", "auditor"), true, ""},
		{"no role the operation names", "DecisionsList", session("approver"), false, ""},
		{"any session where any is allowed", "GetMe", session(), true, ""},
		{"an operation the table doesn't name", "ApproveEverything", session("admin"), false, ""},
		{"Connect's token on its own operation", "ConnectRunsCreate", withConnect(t.Context()), true, ""},
		{"a session on a token entry", "ConnectRunsCreate", session("admin"), false, connectOnlyTitle},
		{"no session and no token on a token entry", "ConnectRunsCreate", t.Context(), false, connectOnlyTitle},
		{"Connect's token on a role entry", "DecisionsList", withConnect(t.Context()), false, connectRefused},
		{"Connect's token on an any-session entry", "GetMe", withConnect(t.Context()), false, connectRefused},
		{"Connect's token with an admin session on a role entry", "DecisionsList", withConnect(session("admin")), false, connectRefused},
		{"Connect's token on an operation the table doesn't name", "ApproveEverything", withConnect(t.Context()), false, ""},
		{"approve for an approver", "ApprovalsApprove", session("approver"), true, ""},
		{"deny for an admin", "ApprovalsDeny", session("admin"), true, ""},
		{"approve for an auditor", "ApprovalsApprove", session("auditor"), false, "Approving needs the admin or approver role."},
		{"the bot's token on its own operation", "ApprovalNotificationsApprove", withBot(t.Context()), true, ""},
		{"a session on a bot entry", "ApprovalNotificationsDeny", session("admin", "approver"), false, botOnlyTitle},
		{"Connect's token on a bot entry", "ApprovalNotificationsApprove", withConnect(t.Context()), false, connectRefused},
		{"the bot's token on a role entry", "ApprovalsApprove", withBot(t.Context()), false, "The Teams bot can't use this operation."},
		{"the bot's token on an any-session entry", "GetMe", withBot(t.Context()), false, "The Teams bot can't use this operation."},
		{"the bot's token on a Connect entry", "ConnectRunsCreate", withBot(t.Context()), false, "The Teams bot can't use this operation."},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			got, err := requireRole(reached, c.operation)(c.ctx, rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.want && got != "reached" {
				t.Errorf("refused with %d %s", rec.Code, rec.Body)
			}
			if !c.want && (got != nil || rec.Code != http.StatusForbidden) {
				t.Errorf("let through, or answered %d %s", rec.Code, rec.Body)
			}
			if c.title != "" && !strings.Contains(rec.Body.String(), c.title) {
				t.Errorf("refused with %s, want the title %q", rec.Body, c.title)
			}
		})
	}
}
