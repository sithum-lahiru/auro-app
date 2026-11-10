import "@typespec/json-schema";
import "./vocab.tsp";

using JsonSchema;
using Auro;

/** Shapes clients write as files. Not part of the Auro API. */
@jsonSchema
namespace AuroFiles;

/**
 * cases.yaml in a policy repo: the allow, deny and pending cases that
 * `auro test-policy` runs with the Authorizer's own evaluator (ADR-026).
 */
model PolicyCaseFile {
  /** The file format. Only 1 exists. */
  schema_version: 1;

  @minItems(1) cases: PolicyCase[];
  ...Record<never>;
}

/** One call, and what the rules should answer. Names are type:key from the registry. */
model PolicyCase {
  @minLength(1) name: string;

  /** Defaults to gateway. It sets the kind and identification, as the decision contract does. */
  entry_point?: EntryPoint;

  @pattern("^(person|app|agent|vendor_agent):[a-z0-9][a-z0-9._-]*$")
  principal: string;

  /** The person an agent acts for. */
  @pattern("^person:[a-z0-9][a-z0-9._-]*$")
  on_behalf_of?: string;

  action: Action;

  @pattern("^(model|data_source|tool|system):[a-z0-9][a-z0-9._-]*$")
  resource: string;

  @pattern("^[a-z][a-z0-9_]*$") purpose?: string;
  @uniqueItems data_classes?: DataClass[];

  /** The caller presented a valid approval token (ADR-024). */
  approved?: boolean;

  expect: Result;

  /** The key of the rule that should decide. */
  rule?: string;

  /** The reason code the decision should carry. */
  reason_code?: string;

  /** The model a route rule should send the call to. */
  @pattern("^model:[a-z0-9][a-z0-9._-]*$")
  routed_to?: string;

  @uniqueItems tags?: string[];

  /** Why every engine answers this case wrongly today. A marked case that starts passing fails, so the mark is removed. */
  known_failure?: string;
  ...Record<never>;
}
