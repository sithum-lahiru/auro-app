// Package models reads resources/models.yaml, the models a client approves and
// for which data. Its shape is api/jsonschema/ModelList.json. Parse checks the
// file once, at apply, and judges no request: the Approved models pack does that
// in Cedar, over the model entities apply builds from this list (ADR-029).
package models

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// maxSize is the largest file Parse reads. With yaml.v3's alias limits it stops
// expansion bombs.
const maxSize = 1 << 20

// DataClass is vocab.data_class.
type DataClass string

var dataClasses = []DataClass{"phi", "pii", "pci", "internal", "public"}

// List is one parsed models.yaml.
type List struct {
	Models []Model
}

// Model is one pinned deployment. A different version is a different model.
type Model struct {
	Key, DisplayName, Family, Provider, Version string
	DeploymentKind, Region, Residency, Status   string
	AllowedDataClasses                          []DataClass
	Conditions                                  Conditions
}

// Conditions are what the deployment itself must meet for the approval to stand.
// An empty field sets no condition.
type Conditions struct {
	Residency       string
	DeploymentKinds []string
}

// The file as YAML. Pointers tell a missing field from an empty one, so Go
// requires exactly what the schema requires. schema_version is a float because
// yaml.v3 truncates a float into an int, so 1.5 would load as 1; the schema
// takes any number equal to 1.
type file struct {
	SchemaVersion *float64    `yaml:"schema_version"`
	Models        *[]rawModel `yaml:"models"`
}

type rawModel struct {
	Key                *text          `yaml:"key"`
	DisplayName        *text          `yaml:"display_name"`
	Family             *text          `yaml:"family"`
	Provider           *text          `yaml:"provider"`
	Version            *text          `yaml:"version"`
	DeploymentKind     *text          `yaml:"deployment_kind"`
	Region             *text          `yaml:"region"`
	Residency          *text          `yaml:"residency"`
	Status             *text          `yaml:"status"`
	AllowedDataClasses []text         `yaml:"allowed_data_classes"`
	Conditions         *rawConditions `yaml:"conditions"`
}

type rawConditions struct {
	Residency       *text   `yaml:"residency"`
	DeploymentKinds *[]text `yaml:"deployment_kinds"`
}

// text is a YAML string. yaml.v3 would read any scalar into a Go string, so
// key: 123 would load here and fail the schema. An unquoted date is refused
// too, which is stricter than the schema: it reads the date as a string.
type text string

func (t *text) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
		return fmt.Errorf("line %d: want a string, not %s; quote it", n.Line, n.ShortTag())
	}
	*t = text(n.Value)
	return nil
}

var (
	keyPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)
	residencyPattern = regexp.MustCompile(`^[A-Z]{2}$`)
)

// Parse reads one models.yaml. Any problem fails the whole file, so it never
// returns part of a list. Errors name keys and fields.
func Parse(b []byte) (List, error) {
	if len(b) > maxSize {
		return List{}, fmt.Errorf("models.yaml is %d bytes, over the 1 MiB limit", len(b))
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var f file
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return List{}, errors.New("models.yaml is empty")
		}
		return List{}, fmt.Errorf("models.yaml: %w", err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return List{}, errors.New("models.yaml holds more than one YAML document")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return List{}, fmt.Errorf("models.yaml: %w", err)
	}
	if path := nullAt(&doc, ""); path != "" {
		return List{}, fmt.Errorf("models.yaml: %s is null; give it a value or leave it out", path)
	}
	list, err := f.validate()
	if err != nil {
		return List{}, fmt.Errorf("models.yaml: %w", err)
	}
	return list, nil
}

func (f file) validate() (List, error) {
	switch {
	case f.SchemaVersion == nil:
		return List{}, errors.New("schema_version is required")
	case *f.SchemaVersion != 1:
		return List{}, fmt.Errorf("schema_version %g is not a known format; use 1", *f.SchemaVersion)
	case f.Models == nil:
		return List{}, errors.New("models is required")
	}

	// deployment is what makes two keys the same model.
	type deployment struct{ provider, family, version, region, kind string }
	keys := map[string]bool{}
	deployments := map[deployment]string{}
	list := List{Models: make([]Model, 0, len(*f.Models))}
	for i, raw := range *f.Models {
		m, err := raw.model()
		if err != nil {
			if raw.Key != nil {
				return List{}, fmt.Errorf("models[%d] %q: %w", i, *raw.Key, err)
			}
			return List{}, fmt.Errorf("models[%d]: %w", i, err)
		}
		if keys[m.Key] {
			return List{}, fmt.Errorf("models[%d]: key %s repeats", i, m.Key)
		}
		keys[m.Key] = true
		d := deployment{m.Provider, m.Family, m.Version, m.Region, m.DeploymentKind}
		if other, ok := deployments[d]; ok {
			return List{}, fmt.Errorf("models[%d]: %s and %s are the same deployment; a deployment has one key", i, other, m.Key)
		}
		deployments[d] = m.Key
		list.Models = append(list.Models, m)
	}
	return list, nil
}

func (r rawModel) model() (Model, error) {
	for _, field := range []struct {
		name  string
		value *text
	}{
		{"key", r.Key},
		{"display_name", r.DisplayName},
		{"family", r.Family},
		{"provider", r.Provider},
		{"version", r.Version},
		{"deployment_kind", r.DeploymentKind},
		{"region", r.Region},
		{"residency", r.Residency},
		{"status", r.Status},
	} {
		if field.value == nil {
			return Model{}, fmt.Errorf("%s is required", field.name)
		}
	}
	m := Model{
		Key:            string(*r.Key),
		DisplayName:    string(*r.DisplayName),
		Family:         string(*r.Family),
		Provider:       string(*r.Provider),
		Version:        string(*r.Version),
		DeploymentKind: string(*r.DeploymentKind),
		Region:         string(*r.Region),
		Residency:      string(*r.Residency),
		Status:         string(*r.Status),
	}

	switch {
	case !keyPattern.MatchString(m.Key):
		return Model{}, errors.New("key must be lower-case letters, digits, dots and hyphens, starting with a letter or digit")
	case m.Version == "":
		return Model{}, errors.New("version is required")
	case strings.TrimSpace(m.Version) != m.Version:
		return Model{}, fmt.Errorf("version %q has spaces around it; remove them", m.Version)
	case floating(m.Version):
		return Model{}, fmt.Errorf("version %q floats; pin a version", m.Version)
	case !residencyPattern.MatchString(m.Residency):
		return Model{}, errors.New("residency must be an ISO 3166-1 alpha-2 code, such as CA")
	}
	switch m.Status {
	case "approved", "deprecated", "retired":
	default:
		return Model{}, fmt.Errorf("status %q is not a status; use approved, deprecated or retired", m.Status)
	}

	if len(r.AllowedDataClasses) == 0 {
		return Model{}, errors.New("allowed_data_classes needs at least one class")
	}
	for _, raw := range r.AllowedDataClasses {
		c := DataClass(raw)
		if !slices.Contains(dataClasses, c) {
			return Model{}, fmt.Errorf("allowed_data_classes: %q is not a data class", c)
		}
		if slices.Contains(m.AllowedDataClasses, c) {
			return Model{}, fmt.Errorf("allowed_data_classes: %s repeats", c)
		}
		m.AllowedDataClasses = append(m.AllowedDataClasses, c)
	}

	if r.Conditions != nil {
		c, err := r.Conditions.conditions()
		if err != nil {
			return Model{}, fmt.Errorf("conditions.%w", err)
		}
		m.Conditions = c
	}
	if m.Status == "approved" {
		if err := m.meetsConditions(); err != nil {
			return Model{}, err
		}
	}
	return m, nil
}

func (r rawConditions) conditions() (Conditions, error) {
	var c Conditions
	if r.Residency != nil {
		c.Residency = string(*r.Residency)
		if !residencyPattern.MatchString(c.Residency) {
			return Conditions{}, errors.New("residency must be an ISO 3166-1 alpha-2 code, such as CA")
		}
	}
	if r.DeploymentKinds != nil {
		if len(*r.DeploymentKinds) == 0 {
			return Conditions{}, errors.New("deployment_kinds needs at least one kind, or leave it out")
		}
		for _, k := range *r.DeploymentKinds {
			c.DeploymentKinds = append(c.DeploymentKinds, string(k))
		}
	}
	return c, nil
}

// meetsConditions checks an approved model's conditions against its own
// deployment. If they don't hold, the approval would be a lie, so the file fails.
// A deployment whose real SKU changes isn't caught here: Azure Policy and the
// SKU the registry records guard that (ADR-020).
func (m Model) meetsConditions() error {
	if c := m.Conditions.Residency; c != "" && c != m.Residency {
		return fmt.Errorf("residency %s breaks conditions.residency %s", m.Residency, c)
	}
	if kinds := m.Conditions.DeploymentKinds; kinds != nil && !slices.Contains(kinds, m.DeploymentKind) {
		return fmt.Errorf("deployment_kind %q breaks conditions.deployment_kinds %q", m.DeploymentKind, kinds)
	}
	return nil
}

// nullAt is the path of the first field or list item set to null, such as
// models[0].conditions, or "" if there is none. yaml.v3 decodes a null as a
// missing field, but the schema allows null nowhere. It doesn't follow aliases:
// what an alias names was already walked where its anchor is.
func nullAt(n *yaml.Node, path string) string {
	isNull := func(v *yaml.Node) bool {
		if v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		return v.ShortTag() == "!!null"
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			if p := nullAt(c, path); p != "" {
				return p
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			p := n.Content[i].Value
			if path != "" {
				p = path + "." + p
			}
			if isNull(n.Content[i+1]) {
				return p
			}
			if q := nullAt(n.Content[i+1], p); q != "" {
				return q
			}
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			p := fmt.Sprintf("%s[%d]", path, i)
			if isNull(c) {
				return p
			}
			if q := nullAt(c, p); q != "" {
				return q
			}
		}
	}
	return ""
}

// floating reports whether version names no fixed version: latest, *, or
// anything ending in -latest.
func floating(version string) bool {
	v := strings.ToLower(version)
	return v == "latest" || v == "*" || strings.HasSuffix(v, "-latest")
}
