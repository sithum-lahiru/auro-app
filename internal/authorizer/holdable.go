package authorizer

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// holdable refuses a request the log couldn't hold (decision 9). Postgres takes
// no NUL character in text, in jsonb or in a query's parameter, and Validate
// lets one through. It checks every string, not only the ones a row holds, and
// its error names the field, never the value. A resource's key, a purpose and
// a ref's key need no check, because Validate holds each to a pattern.
func holdable(r policy.Request) error {
	fields := map[string][]string{
		"actor":          append([]string{r.Actor.Issuer, r.Actor.Subject}, r.Actor.GroupClaims...),
		"trace_id":       {r.TraceID},
		"approval_token": {string(r.ApprovalToken)},
	}
	if p := r.OnBehalfOf; p != nil {
		fields["on_behalf_of"] = []string{p.Issuer, p.Subject}
	}
	if res := r.Resource; res != nil {
		fields["resource.tool"] = []string{res.Tool.Connector, res.Tool.Name}
	}
	for _, l := range r.Labels {
		fields["labels"] = append(fields["labels"], l.Vendor, l.Account, l.ID)
	}
	for _, v := range r.Refs {
		fields["refs"] = append(fields["refs"], v)
	}
	if len(r.Findings) > 0 {
		// Through JSON, as the row will hold them, so a []string or a struct is
		// read as surely as a []any.
		var findings any
		b, err := json.Marshal(r.Findings)
		if err == nil {
			err = json.Unmarshal(b, &findings)
		}
		if err != nil {
			return fmt.Errorf("%w: findings aren't JSON", policy.ErrInvalid)
		}
		fields["findings"] = texts(nil, findings)
	}
	for field, values := range fields {
		for _, v := range values {
			if strings.ContainsRune(v, 0) {
				return fmt.Errorf("%w: %s holds a NUL character", policy.ErrInvalid, field)
			}
		}
	}
	return nil
}

// texts appends every key and every string in v, however deep.
func texts(out []string, v any) []string {
	switch v := v.(type) {
	case string:
		out = append(out, v)
	case map[string]any:
		for k, e := range v {
			out = texts(append(out, k), e)
		}
	case []any:
		for _, e := range v {
			out = texts(out, e)
		}
	}
	return out
}
