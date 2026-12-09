// Package policycases reads a PolicyCaseFile, api/jsonschema/PolicyCaseFile.json,
// into the cases that `auro test-policy` checks and the Calls that
// `authorizer -cases` evaluates, and writes each answer as the contract's
// DecideResponse (ADR-026). It builds each Call by key, with no lookup of its
// own, so Evaluate's name check is the one that denies an unknown name, as it
// does for Decide. Check compares an answer with its case.
package policycases

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// MaxSize is the largest file Parse reads. With yaml.v3's alias limits it stops
// expansion bombs.
const MaxSize = 1 << 20

// file is a PolicyCaseFile. schema_version is a float because yaml.v3 truncates
// a float into an int, so 1.5 would read as 1.
type file struct {
	SchemaVersion float64   `yaml:"schema_version"`
	Cases         []rawCase `yaml:"cases"`
}

// rawCase is a PolicyCase. A pointer tells a field left out from one set empty,
// which the schema refuses.
type rawCase struct {
	Name         string   `yaml:"name"`
	EntryPoint   *string  `yaml:"entry_point"`
	Principal    string   `yaml:"principal"`
	OnBehalfOf   *string  `yaml:"on_behalf_of"`
	Action       string   `yaml:"action"`
	Resource     string   `yaml:"resource"`
	Purpose      *string  `yaml:"purpose"`
	DataClasses  []string `yaml:"data_classes"`
	Approved     boolean  `yaml:"approved"`
	Expect       string   `yaml:"expect"`
	Rule         string   `yaml:"rule"`
	ReasonCode   string   `yaml:"reason_code"`
	RoutedTo     *string  `yaml:"routed_to"`
	Tags         []string `yaml:"tags"`
	KnownFailure string   `yaml:"known_failure"`
}

// boolean is a YAML true or false. yaml.v3 reads yes and on into a Go bool too,
// and approved clears a gate, so it takes only what the schema takes.
type boolean bool

func (b *boolean) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" {
		return fmt.Errorf("line %d: want true or false, not %q", n.Line, n.Value)
	}
	var v bool
	if err := n.Decode(&v); err != nil {
		return err
	}
	*b = boolean(v)
	return nil
}

// The schema's patterns. A name's first group is its type, and its second its key.
var (
	principalName = regexp.MustCompile(`^(person|app|agent|vendor_agent):([a-z0-9][a-z0-9._-]*)$`)
	personName    = regexp.MustCompile(`^(person):([a-z0-9][a-z0-9._-]*)$`)
	resourceName  = regexp.MustCompile(`^(model|data_source|tool|system):([a-z0-9][a-z0-9._-]*)$`)
	modelName     = regexp.MustCompile(`^model:[a-z0-9][a-z0-9._-]*$`)
	purposeKey    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// The vocabulary the schema's enums hold, as policy spells it.
var (
	entryPoints = []policy.EntryPoint{policy.EntryPointGateway, policy.EntryPointHook, policy.EntryPointConnect}
	actions     = []policy.Action{policy.ActionInvoke, policy.ActionRead, policy.ActionWrite, policy.ActionCall, policy.ActionExport}
	dataClasses = []policy.DataClass{policy.DataClassPHI, policy.DataClassPII, policy.DataClassPCI, policy.DataClassInternal, policy.DataClassPublic}
	results     = []policy.Result{policy.ResultAllow, policy.ResultDeny, policy.ResultPending}
)

// Case is one PolicyCase: the call, and what the rules should answer.
type Case struct {
	Name         string
	Call         policy.Call
	Expect       policy.Result
	Rule         string // "" when the case names none
	ReasonCode   string
	RoutedTo     string // a model key, "" when none
	KnownFailure string
}

// Parse reads a case file as Cases does, into each case's Call.
func Parse(b []byte) ([]policy.Call, error) {
	cases, err := Cases(b)
	if err != nil {
		return nil, err
	}
	calls := make([]policy.Call, len(cases))
	for i, c := range cases {
		calls[i] = c.Call
	}
	return calls, nil
}

// Cases reads one case file, YAML or JSON, into one Case per case, in file
// order. It refuses what PolicyCaseFile.json refuses, except that it reads any
// scalar as a string where the schema wants one. Any problem fails the whole
// file, naming the case by its position.
func Cases(b []byte) ([]Case, error) {
	if len(b) > MaxSize {
		return nil, fmt.Errorf("the case file is %d bytes, over the 1 MiB limit", len(b))
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var f file
	if err := dec.Decode(&f); errors.Is(err, io.EOF) {
		return nil, errors.New("the case file is empty")
	} else if err != nil {
		return nil, fmt.Errorf("the case file: %w", err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("the case file holds more than one YAML document")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("the case file: %w", err)
	}
	if line := null(&doc); line != 0 {
		return nil, fmt.Errorf("the case file: line %d is null; give it a value or leave it out", line)
	}
	if f.SchemaVersion != 1 {
		return nil, fmt.Errorf("schema_version %g is not a known format; use 1", f.SchemaVersion)
	}
	if len(f.Cases) == 0 {
		return nil, errors.New("the case file holds no cases")
	}
	cases := make([]Case, len(f.Cases))
	for i, c := range f.Cases {
		call, err := c.call()
		if err != nil {
			return nil, fmt.Errorf("case %d: %w", i+1, err)
		}
		cases[i] = Case{Name: c.Name, Call: call, Expect: policy.Result(c.Expect), Rule: c.Rule,
			ReasonCode: c.ReasonCode, KnownFailure: c.KnownFailure}
		if c.RoutedTo != nil {
			cases[i].RoutedTo = strings.TrimPrefix(*c.RoutedTo, "model:")
		}
	}
	return cases, nil
}

// Check compares d with what c expects: the result always, and the winning
// rule, the reason code and the routed-to model when c names them. It returns
// one line for each field that differs, in that order, as
// `<field>: want "<x>", got "<y>"` with the case file's field name and
// spelling, so "" is a value that's missing. Empty means d passes. It leaves
// KnownFailure to the caller.
func Check(c Case, d policy.Decision) []string {
	var diffs []string
	compare := func(field, want, got string) {
		if want != got {
			diffs = append(diffs, fmt.Sprintf("%s: want %q, got %q", field, want, got))
		}
	}
	compare("expect", string(c.Expect), string(d.Result))
	if c.Rule != "" {
		compare("rule", c.Rule, d.Winning.Rule)
	}
	if c.ReasonCode != "" {
		compare("reason_code", c.ReasonCode, d.ReasonCode)
	}
	if c.RoutedTo != "" {
		got := ""
		if d.RoutedTo != "" {
			got = "model:" + d.RoutedTo
		}
		compare("routed_to", "model:"+c.RoutedTo, got)
	}
	return diffs
}

// null returns the line of the first null in n, or 0. The schema has no
// nullable field, and yaml.v3 would read a null as the field left out.
func null(n *yaml.Node) int {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" {
		return n.Line
	}
	for _, c := range n.Content {
		if line := null(c); line != 0 {
			return line
		}
	}
	return 0
}

// call checks one case and builds its Call: entry_point defaults to gateway,
// and approved sets Approved.
func (c rawCase) call() (policy.Call, error) {
	call := policy.Call{EntryPoint: policy.EntryPointGateway, Action: policy.Action(c.Action), Approved: bool(c.Approved)}
	var ok bool
	switch {
	case c.Name == "":
		return policy.Call{}, errors.New("name is required")
	case c.EntryPoint != nil && !slices.Contains(entryPoints, policy.EntryPoint(*c.EntryPoint)):
		return policy.Call{}, fmt.Errorf("entry_point %q isn't one of %v", *c.EntryPoint, entryPoints)
	case !slices.Contains(actions, call.Action):
		return policy.Call{}, fmt.Errorf("action %q isn't one of %v", c.Action, actions)
	case c.Purpose != nil && !purposeKey.MatchString(*c.Purpose):
		return policy.Call{}, fmt.Errorf("purpose %q isn't a purpose key", *c.Purpose)
	case !slices.Contains(results, policy.Result(c.Expect)):
		return policy.Call{}, fmt.Errorf("expect %q isn't one of %v", c.Expect, results)
	case c.RoutedTo != nil && !modelName.MatchString(*c.RoutedTo):
		return policy.Call{}, fmt.Errorf("routed_to %q isn't a model:key", *c.RoutedTo)
	case len(slices.Compact(slices.Sorted(slices.Values(c.Tags)))) != len(c.Tags):
		return policy.Call{}, errors.New("tags repeat a tag")
	}
	if call.Actor, ok = name(principalName, c.Principal); !ok {
		return policy.Call{}, fmt.Errorf("principal %q isn't a person, app, agent or vendor_agent as type:key", c.Principal)
	}
	if call.Resource, ok = name(resourceName, c.Resource); !ok {
		return policy.Call{}, fmt.Errorf("resource %q isn't a model, data_source, tool or system as type:key", c.Resource)
	}
	if c.OnBehalfOf != nil {
		person, ok := name(personName, *c.OnBehalfOf)
		if !ok {
			return policy.Call{}, fmt.Errorf("on_behalf_of %q isn't a person as person:key", *c.OnBehalfOf)
		}
		call.OnBehalfOf = &person
	}
	if c.EntryPoint != nil {
		call.EntryPoint = policy.EntryPoint(*c.EntryPoint)
	}
	if c.Purpose != nil {
		call.Purpose = *c.Purpose
	}
	for _, dc := range c.DataClasses {
		if !slices.Contains(dataClasses, policy.DataClass(dc)) || slices.Contains(call.DataClasses, policy.DataClass(dc)) {
			return policy.Call{}, fmt.Errorf("data_classes: %q isn't one of %v, or repeats", dc, dataClasses)
		}
		call.DataClasses = append(call.DataClasses, policy.DataClass(dc))
	}
	return call, nil
}

// name reads s as type:key if pattern matches it.
func name(pattern *regexp.Regexp, s string) (policy.Ref, bool) {
	m := pattern.FindStringSubmatch(s)
	if m == nil {
		return policy.Ref{}, false
	}
	return policy.Ref{Type: m[1], Key: m[2]}, true
}

// Write evaluates each call against s, in order, and writes each answer as one
// line of protojson with proto field names and enum names, unset fields left
// out.
func Write(w io.Writer, s *policy.Snapshot, calls []policy.Call) error {
	out := bufio.NewWriter(w)
	for _, c := range calls {
		line, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(Response(s.Evaluate(c)))
		if err != nil {
			return fmt.Errorf("write an answer: %w", err)
		}
		_, _ = out.Write(append(line, '\n'))
	}
	return out.Flush() // a failed write is kept until Flush returns it
}

// Response is d as the contract's DecideResponse, in the shape AURO-18's
// authorizerrpc gives Decide's answers: a zero id is "", a zero Winning is
// unset, and a result or effect the contract doesn't have is UNSPECIFIED, which
// the contract makes a deny.
func Response(d policy.Decision) *pb.DecideResponse {
	out := &pb.DecideResponse{
		DecisionId: text(d.ID),
		Result:     pb.Result(pb.Result_value["RESULT_"+strings.ToUpper(string(d.Result))]),
		Reason:     d.Reason,
		ReasonCode: d.ReasonCode,
		ApprovalId: text(d.ApprovalID),
		RoutedTo:   d.RoutedTo,
		ApplyId:    text(d.ApplyID),
	}
	if d.Winning != (policy.Match{}) {
		out.Winning = match(d.Winning)
	}
	for _, m := range d.Matched {
		out.Matched = append(out.Matched, match(m))
	}
	return out
}

func match(m policy.Match) *pb.Match {
	return &pb.Match{
		Rule: m.Rule, Policy: m.Policy, OnBehalfOf: m.OnBehalfOf,
		Effect: pb.Effect(pb.Effect_value["EFFECT_"+strings.ToUpper(string(m.Effect))]),
	}
}

// text is an id as the contract carries it, and "" for one that isn't set.
func text(u uuid.UUID) string {
	if u == uuid.Nil {
		return ""
	}
	return u.String()
}
