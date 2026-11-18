//go:build acceptance

package mcproute

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Requirement: Arguments and people stay out of the gateway's logs.
func TestArgumentsAndPeopleStayOutOfTheGatewaysLogs(t *testing.T) {
	t.Run("canaries", func(t *testing.T) {
		s := endToEnd(t)
		resp := s.callTool(t, s.mayaToken(subjectCanary), "search_cases",
			map[string]any{"query": argumentCanary}, withApprovalToken())
		if resp.status == http.StatusUnauthorized || resp.status == http.StatusForbidden {
			t.Fatalf("the call didn't get past the caller check, so the logs would prove nothing. %s", resp.show())
		}

		time.Sleep(2 * time.Second) // for the call's last log lines
		for _, log := range []struct{ whose, text string }{
			{"the gateway's", s.logs(s.gateway)},
			{"the Authorizer's", s.logs(s.authorizer)},
		} {
			for _, canary := range []string{argumentCanary, approvalCanary, subjectCanary} {
				if strings.Contains(log.text, canary) {
					t.Errorf("%s log holds %s", log.whose, canary)
				}
			}
		}
	})
}
