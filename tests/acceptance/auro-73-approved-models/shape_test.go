//go:build acceptance

package approvedmodels

import "testing"

// Requirement: The approved-model list has one published shape.
//
// "The generated schema is current" is CI's check-generated job, as design.md's
// test strategy says, so it has no subtest here.
func TestTheApprovedModelListHasOnePublishedShape(t *testing.T) {
	t.Run("the Northwind file matches the schema", func(t *testing.T) {
		schema := modelListSchema(t)
		f := decode(t, northwindPath, northwindFile(t))
		if err := schema.Validate(instance(t, f)); err != nil {
			t.Fatalf("%s is invalid against api/jsonschema/ModelList.json, want valid:\n%v", northwindPath, err)
		}
	})

	t.Run("the schema rejects an unknown field", func(t *testing.T) {
		schema := modelListSchema(t)
		if err := schema.Validate(instance(t, decode(t, northwindPath, northwindFile(t)))); err != nil {
			t.Fatalf("the unchanged Northwind file is already invalid, so a field notes can't be what the schema rejects:\n%v", err)
		}
		for _, field := range unknownFields {
			t.Run(field.name, func(t *testing.T) {
				f := decode(t, northwindPath, northwindFile(t))
				field.add(t, f)
				if err := schema.Validate(instance(t, f)); err == nil {
					t.Errorf("a copy of the Northwind file with a field notes %s is valid against ModelList.json, want invalid", field.name)
				}
			})
		}
	})
}
