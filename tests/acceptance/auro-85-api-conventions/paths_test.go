//go:build acceptance

package apiconventions

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Requirement: Every operation is under /api/v1.
func TestEveryOperationIsUnderAPIV1(t *testing.T) {
	t.Run("the contract's paths", func(t *testing.T) {
		paths := fieldMap(t, openAPI(t), "paths")
		if len(paths) == 0 {
			t.Fatal("the contract has no paths")
		}
		for _, path := range sortedKeys(paths) {
			if !strings.HasPrefix(path, "/api/v1/") {
				t.Errorf("the path %s is not under /api/v1/", path)
			}
		}

		me := fieldMap(t, paths, "/api/v1/me")
		var held []string
		for _, method := range operationKeys {
			if _, ok := me[method]; ok {
				held = append(held, method)
			}
		}
		if !slices.Equal(held, []string{"get"}) {
			t.Errorf("/api/v1/me holds %q, want only get", held)
		}
		if id, _ := lookup(me, "get", "operationId"); id != "getMe" {
			t.Errorf("GET /api/v1/me's operationId is %v, want getMe", id)
		}
	})

	t.Run("the old path", func(t *testing.T) {
		e := newEnv(t)
		s := e.admin(t)
		wantProblem(t, e.get(t, "/api/me", &s), http.StatusNotFound, "not-found")
	})
}
