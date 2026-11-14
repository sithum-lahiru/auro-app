package extauthz

import (
	"strings"
	"testing"

	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
)

// BenchmarkRequest builds a request from a body of 64 KiB and of 1 MiB, with
// the model first and last in it, because the whole body is read to find it.
// design.md keeps a 64 KiB body under 1 ms.
func BenchmarkRequest(b *testing.B) {
	for _, size := range []struct {
		name  string
		bytes int
	}{{"64KiB", 64 << 10}, {"1MiB", 1 << 20}} {
		filler := strings.Repeat("a", size.bytes)
		for _, body := range []struct{ name, text string }{
			{"model first", `{"model": "model-x", "messages": [{"role": "user", "content": "` + filler + `"}]}`},
			{"model last", `{"messages": [{"role": "user", "content": "` + filler + `"}], "model": "model-x"}`},
		} {
			in := &authv3.CheckRequest{Attributes: &authv3.AttributeContext{
				Request: &authv3.AttributeContext_Request{Http: &authv3.AttributeContext_HttpRequest{Body: body.text}},
			}}
			b.Run(size.name+", "+body.name, func(b *testing.B) {
				b.SetBytes(int64(len(body.text)))
				for b.Loop() {
					if model(in.GetAttributes().GetRequest().GetHttp()) != "model-x" {
						b.Fatal("no model")
					}
				}
			})
		}
	}
}
