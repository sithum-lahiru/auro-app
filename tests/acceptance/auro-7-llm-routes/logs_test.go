//go:build acceptance

package llmroutes

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

// Requirement: Prompts stay out of the gateway's logs.
//
// Every stubbedGateway also checks its own log when its test ends, so the calls of
// every scenario above are cases of this one. This test makes each kind of call
// those scenarios make, on purpose, and reads the logs itself.
func TestPromptsStayOutOfTheGatewaysLogs(t *testing.T) {
	t.Run("nothing sensitive in the log", func(t *testing.T) {
		s := newStub(t)
		caller := http.Header{"Authorization": {"Bearer " + callerToken}}
		var gateways []*gateway

		// model-x on each backend with the plain call, and on Anthropic with the
		// streamed call and the tool call too. Each answer has to carry the reply's
		// canary back, or the gateway never had it to log.
		for _, to := range []backend{toOpenAI, toAnthropic, toAzure, toLocal} {
			g := stubbedGateway(t, s, &to)
			gateways = append(gateways, g)
			calls := map[string]map[string]any{"the plain call": sayHello("model-x")}
			if to == toAnthropic {
				calls["the streamed call"] = streamed("model-x")
				calls["the tool call"] = forcedTool("model-x")
			}
			for what, body := range calls {
				what += " on " + to.provider
				resp := g.chat(t, body, caller)
				if !g.wantStatus(t, what, resp, http.StatusOK) {
					continue
				}
				if !bytes.Contains(resp.body, []byte(replyCanary)) {
					t.Errorf("%s answered without the reply's canary, so the stub's reply didn't pass through:\n%s", what, resp.body)
				}
			}
		}

		// The shipped routes as they are, and two names the gateway doesn't hold.
		shipped := stubbedGateway(t, s, nil)
		gateways = append(gateways, shipped)
		for _, name := range []string{"model-x", "model-y", "not-a-model", "gpt-4o-2024-11-20"} {
			shipped.chat(t, sayHello(name), caller)
		}

		time.Sleep(2 * time.Second) // for the last request lines
		for _, g := range gateways {
			g.wantNothingSensitive(t)
		}
	})
}
