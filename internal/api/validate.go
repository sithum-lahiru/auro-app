package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// probedMethods are the methods tried on a path that matched no route, to tell a
// wrong method (405) from a path the contract doesn't hold (404).
var probedMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// errNotUUID is the uuid format's one error. uuid.Parse's own errors quote part of
// the input, and kin-openapi puts the format's error into SchemaError.Reason,
// which becomes a Problem's detail.
var errNotUUID = errors.New("not a uuid")

// validate answers what the contract refuses before next runs (ADR-030): 404 for
// a path it doesn't hold, 405 with Allow for a method it doesn't, and 400 for a
// parameter it rejects. It writes each missing parameter's default into the
// query, so the generated binding sees it. Bodies are left to the strict handler,
// which decodes them.
func validate(spec *openapi3.T, next http.Handler) (http.Handler, error) {
	router, err := legacy.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("api: the contract doesn't route: %w", err)
	}
	opts := &openapi3filter.Options{
		ExcludeRequestBody: true,
		// The session is checked by middleware, so the contract declares no
		// security scheme. If one is ever declared, it isn't a 400 here.
		AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		SchemaValidationOptions: []openapi3.SchemaValidationOption{
			openapi3.WithStringFormatValidator("uuid", openapi3.NewCallbackValidator(func(s string) error {
				if _, err := uuid.Parse(s); err != nil {
					return errNotUUID
				}
				return nil
			})),
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, params, err := router.FindRoute(r)
		if err != nil {
			// The router's errors can't be told apart with errors.Is, and it reads a
			// wrong method on a path with a parameter as not found. So try the others.
			if allow := allowedMethods(router, r); len(allow) > 0 {
				w.Header().Set("Allow", strings.Join(allow, ", "))
				writeProblem(w, http.StatusMethodNotAllowed, typeMethodNotAllowed, "This path doesn't take this method.")
				return
			}
			writeProblem(w, http.StatusNotFound, typeNotFound, "Auro has nothing at this path.")
			return
		}
		in := &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route, Options: opts}
		if err := openapi3filter.ValidateRequest(r.Context(), in); err != nil {
			sendProblem(w, invalidRequest(err))
			return
		}
		next.ServeHTTP(w, r)
	}), nil
}

// allowedMethods are the methods the contract takes at the request's path.
func allowedMethods(router routers.Router, r *http.Request) []string {
	var allow []string
	for _, method := range probedMethods {
		if method == r.Method {
			continue
		}
		probe := r.Clone(r.Context())
		probe.Method = method
		if _, _, err := router.FindRoute(probe); err == nil {
			allow = append(allow, method)
		}
	}
	return allow
}

// invalidRequest is the 400 for a request the contract refuses. The title names
// the parameter, and the detail is kin-openapi's reason, which never holds the
// value. The error's own text is never used, because it does.
func invalidRequest(err error) generated.Problem {
	p := problem(http.StatusBadRequest, typeInvalidRequest, "Auro couldn't read this request.")
	var re *openapi3filter.RequestError
	if !errors.As(err, &re) || re.Parameter == nil {
		return p
	}
	p.Title = fmt.Sprintf("The %s parameter isn't valid.", re.Parameter.Name)
	var se *openapi3.SchemaError
	if errors.As(re.Err, &se) && se.Reason != "" {
		p.Detail = &se.Reason
	}
	return p
}
