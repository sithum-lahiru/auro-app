package api

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// The conventions check (ADR-030) fails make check when the contract breaks a
// rule. It walks from the paths, so it judges only what an operation reaches. A
// shape no operation uses, such as a policy-YAML file contract, is left alone.

const (
	problemRef   = "#/components/schemas/Problem"
	uuidRef      = "#/components/schemas/uuid"
	problemMedia = "application/problem+json"
)

var (
	camelCase      = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	lowerSnakeCase = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
)

// conventions returns one finding per broken rule, as "where: rule".
func conventions(doc *openapi3.T) []string {
	c := &conventionChecker{seen: map[*openapi3.Schema]bool{}}
	if doc.Paths == nil {
		return nil
	}
	paths := doc.Paths.Map()
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		if !strings.HasPrefix(path, "/api/v1/") {
			c.add(path, "is outside /api/v1/")
		}
		item := paths[path]
		ops := item.Operations()
		for _, method := range slices.Sorted(maps.Keys(ops)) {
			op := ops[method]
			c.operation(method+" "+path, slices.Concat(item.Parameters, op.Parameters), op)
		}
	}
	return c.found
}

type conventionChecker struct {
	seen  map[*openapi3.Schema]bool
	found []string
}

func (c *conventionChecker) add(where, rule string) {
	c.found = append(c.found, where+": "+rule)
}

func (c *conventionChecker) operation(where string, params openapi3.Parameters, op *openapi3.Operation) {
	query := map[string]bool{}
	for _, p := range params {
		if p == nil || p.Value == nil {
			continue
		}
		if p.Value.In == openapi3.ParameterInQuery {
			query[p.Value.Name] = true
			if !camelCase.MatchString(p.Value.Name) {
				c.add(where+" ?"+p.Value.Name, "is not camelCase")
			}
		}
		c.schema(where+" "+p.Value.Name, p.Value.Schema)
	}
	if op.RequestBody != nil && op.RequestBody.Value != nil {
		c.content(where+" body", op.RequestBody.Value.Content)
	}

	responses := map[string]*openapi3.ResponseRef{}
	if op.Responses != nil {
		responses = op.Responses.Map()
	}
	if !isProblemResponse(responses["default"]) {
		c.add(where, "has no default Problem response")
	}
	for _, code := range slices.Sorted(maps.Keys(responses)) {
		r := responses[code]
		if r == nil || r.Value == nil {
			continue
		}
		switch {
		case code == "default":
		case code[0] == '4' || code[0] == '5':
			c.add(where+" "+code, "lists its own error status")
		case code[0] == '2':
			c.success(where+" "+code, query, r.Value.Content)
		}
		c.content(where+" "+code, r.Value.Content)
	}
}

// success holds the rules for what an operation answers: never a bare array,
// and a page always takes cursor and limit.
func (c *conventionChecker) success(where string, query map[string]bool, content openapi3.Content) {
	for _, media := range content {
		if media.Schema == nil || media.Schema.Value == nil {
			continue
		}
		s := media.Schema.Value
		if s.Type.Is(openapi3.TypeArray) {
			c.add(where, "answers a bare array")
		}
		_, items := s.Properties["items"]
		_, next := s.Properties["nextCursor"]
		if items && next && (!query["cursor"] || !query["limit"]) {
			c.add(where, "is a page without cursor and limit")
		}
	}
}

func (c *conventionChecker) content(where string, content openapi3.Content) {
	for _, media := range slices.Sorted(maps.Keys(content)) {
		c.schema(where, content[media].Schema)
	}
}

// schema holds the rules for names: fields are camelCase, enum values are lower
// snake_case, there is no total, and an id is the uuid scalar. A named schema is
// reported by its name, and each is checked once.
func (c *conventionChecker) schema(where string, ref *openapi3.SchemaRef) {
	if ref == nil || ref.Value == nil {
		return
	}
	if name, ok := strings.CutPrefix(ref.Ref, "#/components/schemas/"); ok {
		where = name
	}
	s := ref.Value
	if c.seen[s] {
		return
	}
	c.seen[s] = true

	for _, v := range s.Enum {
		if text, ok := v.(string); ok && !lowerSnakeCase.MatchString(text) {
			c.add(where, fmt.Sprintf("enum value %q is not lower snake_case", text))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		prop, at := s.Properties[name], where+"."+name
		switch {
		case name == "total":
			c.add(at, "is a total count")
		case !camelCase.MatchString(name):
			c.add(at, "is not camelCase")
		}
		if isAuroID(name) && !isUUID(prop) {
			c.add(at, "is not the uuid scalar")
		}
		c.schema(at, prop)
	}
	c.schema(where+"[]", s.Items)
	for _, r := range slices.Concat(s.AllOf, s.OneOf, s.AnyOf) {
		c.schema(where, r)
	}
	c.schema(where+"{}", s.AdditionalProperties.Schema)
}

// isAuroID is a field that names an Auro id. A vendor's own id, externalId or
// …ExternalId, is the vendor's string (docs/data-model.md's external_id).
func isAuroID(name string) bool {
	if name == "externalId" || strings.HasSuffix(name, "ExternalId") {
		return false
	}
	return name == "id" || strings.HasSuffix(name, "Id")
}

// isUUID is the uuid scalar, directly or as the one entry of an allOf, which is
// how TypeSpec emits a uuid field with a doc comment of its own. A wrapper that
// sets its own type isn't the scalar.
func isUUID(prop *openapi3.SchemaRef) bool {
	if prop.Ref == uuidRef {
		return true
	}
	v := prop.Value
	return v != nil && len(v.AllOf) == 1 && v.AllOf[0].Ref == uuidRef &&
		(v.Type == nil || len(*v.Type) == 0)
}

// isProblemResponse is a default response whose only body is the Problem, as
// application/problem+json
func isProblemResponse(r *openapi3.ResponseRef) bool {
	if r == nil || r.Value == nil || len(r.Value.Content) != 1 {
		return false
	}
	media := r.Value.Content[problemMedia]
	return media != nil && media.Schema != nil && media.Schema.Ref == problemRef
}

func TestTheContractFollowsTheConventions(t *testing.T) {
	doc, err := generated.GetSpec()
	if err != nil {
		t.Fatalf("the embedded contract doesn't load: %v", err)
	}
	if doc.Paths.Len() == 0 {
		t.Fatal("the embedded contract has no paths, so the check would pass on nothing")
	}
	for _, finding := range conventions(doc) {
		t.Error(finding)
	}
}

// validContract follows every rule. Each case below breaks one.
const validContract = `
openapi: 3.0.0
info: {title: Northwind conventions, version: 0.0.0}
paths:
  /api/v1/things:
    get:
      parameters:
        - {name: cursor, in: query, schema: {type: string}}
        - {name: limit, in: query, schema: {type: integer}}
        - {name: kind, in: query, schema: {$ref: '#/components/schemas/Kind'}}
      responses:
        '200': {description: A page, content: {application/json: {schema: {$ref: '#/components/schemas/ThingPage'}}}}
        default: {description: A Problem, content: {application/problem+json: {schema: {$ref: '#/components/schemas/Problem'}}}}
  /api/v1/things/{id}:
    get:
      parameters:
        - {name: id, in: path, required: true, schema: {$ref: '#/components/schemas/uuid'}}
      responses:
        '200': {description: A thing, content: {application/json: {schema: {$ref: '#/components/schemas/Thing'}}}}
        default: {description: A Problem, content: {application/problem+json: {schema: {$ref: '#/components/schemas/Problem'}}}}
components:
  schemas:
    uuid: {type: string, format: uuid}
    Problem:
      type: object
      required: [status, title]
      properties: {type: {type: string}, status: {type: integer}, title: {type: string}, detail: {type: string}}
    Kind: {type: string, enum: [data_source, tool]}
    Thing:
      type: object
      properties: {id: {$ref: '#/components/schemas/uuid'}, key: {type: string}, kind: {$ref: '#/components/schemas/Kind'}, ownerId: {$ref: '#/components/schemas/uuid'}}
    ThingPage:
      type: object
      properties: {items: {type: array, items: {$ref: '#/components/schemas/Thing'}}, nextCursor: {type: string}}
`

const problemDefault = "        default: {description: A Problem, content: {application/problem+json: {schema: {$ref: '#/components/schemas/Problem'}}}}\n"

func TestTheConventionsCheck(t *testing.T) {
	load := func(t *testing.T, contract string) *openapi3.T {
		t.Helper()
		doc, err := openapi3.NewLoader().LoadFromData([]byte(contract))
		if err != nil {
			t.Fatalf("the test contract doesn't load: %v", err)
		}
		return doc
	}

	t.Run("a contract that follows every rule", func(t *testing.T) {
		if found := conventions(load(t, validContract)); len(found) != 0 {
			t.Errorf("found %q, want nothing", found)
		}
	})

	for _, c := range []struct {
		name     string
		old, new string
		want     string // the one finding, or "" for none
	}{
		{"a path outside /api/v1/", "  /api/v1/things/{id}:", "  /things/{id}:",
			"/things/{id}: is outside /api/v1/"},
		{"no default response", problemDefault, "",
			"GET /api/v1/things: has no default Problem response"},
		{"a default that isn't a Problem", "application/problem+json", "application/json",
			"GET /api/v1/things: has no default Problem response"},
		{"an error status of its own", problemDefault,
			"        '404': {description: Not found, content: {application/problem+json: {schema: {$ref: '#/components/schemas/Problem'}}}}\n" + problemDefault,
			"GET /api/v1/things 404: lists its own error status"},
		{"a bare array", "{$ref: '#/components/schemas/ThingPage'}", "{type: array, items: {$ref: '#/components/schemas/Thing'}}",
			"GET /api/v1/things 200: answers a bare array"},
		{"a page without cursor", "        - {name: cursor, in: query, schema: {type: string}}\n", "",
			"GET /api/v1/things 200: is a page without cursor and limit"},
		{"a page without limit", "        - {name: limit, in: query, schema: {type: integer}}\n", "",
			"GET /api/v1/things 200: is a page without cursor and limit"},
		{"a total", "nextCursor: {type: string}}", "nextCursor: {type: string}, total: {type: integer}}",
			"ThingPage.total: is a total count"},
		{"a property that isn't camelCase", "key: {type: string}", "thing_key: {type: string}",
			"Thing.thing_key: is not camelCase"},
		{"a query parameter that isn't camelCase", "{name: kind, in: query", "{name: thing_kind, in: query",
			"GET /api/v1/things ?thing_kind: is not camelCase"},
		{"an enum value that isn't lower snake_case", "[data_source, tool]", "[data-source, tool]",
			`Kind: enum value "data-source" is not lower snake_case`},
		{"an id that isn't the uuid scalar", "{id: {$ref: '#/components/schemas/uuid'}", "{id: {type: string}",
			"Thing.id: is not the uuid scalar"},
		{"an …Id that isn't the uuid scalar", "ownerId: {$ref: '#/components/schemas/uuid'}", "ownerId: {type: integer}",
			"Thing.ownerId: is not the uuid scalar"},
		{"a uuid with a doc comment of its own", "ownerId: {$ref: '#/components/schemas/uuid'}",
			"ownerId: {allOf: [{$ref: '#/components/schemas/uuid'}], description: The owner.}",
			""},
		{"an allOf that isn't only the uuid scalar", "ownerId: {$ref: '#/components/schemas/uuid'}",
			"ownerId: {allOf: [{$ref: '#/components/schemas/uuid'}, {maxLength: 36}]}",
			"Thing.ownerId: is not the uuid scalar"},
		{"an allOf that sets its own type", "ownerId: {$ref: '#/components/schemas/uuid'}",
			"ownerId: {allOf: [{$ref: '#/components/schemas/uuid'}], type: integer}",
			"Thing.ownerId: is not the uuid scalar"},
		{"a vendor's own id", "key: {type: string}", "externalId: {type: string}, parentExternalId: {type: string}",
			""},
		{"a file shape no operation reaches", "    ThingPage:\n",
			"    ModelList:\n      type: object\n      properties: {schema_version: {type: integer}, total: {type: integer}, model_id: {type: string}}\n    ThingPage:\n",
			""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(validContract, c.old) {
				t.Fatalf("the valid contract has no %q to replace", c.old)
			}
			found := conventions(load(t, strings.Replace(validContract, c.old, c.new, 1)))
			want := []string{}
			if c.want != "" {
				want = append(want, c.want)
			}
			if !slices.Equal(found, want) {
				t.Errorf("found %q, want %q", found, want)
			}
		})
	}
}
