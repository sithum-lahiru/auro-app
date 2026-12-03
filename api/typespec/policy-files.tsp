import "@typespec/json-schema";
import "./vocab.tsp";

using JsonSchema;
using Auro;

namespace AuroFiles;

/** policies/<key>.yaml in a policy repo: one policy, as rule references, a scope and a version. */
model PolicyFile {
  /** The file format. Only 1 exists. */
  schema_version: 1;

  /** The file's name without .yaml, and registry.policy.key. */
  key: Key;

  @minLength(1) name: string;

  version: SemVer;

  /** The Auro library version it comes from: on an Auro default, its own version; on a client's copy, the default's version it copies. Absent for a policy the client wrote. */
  base_version?: SemVer;

  /** The laws or frameworks it maps to, such as "Privacy Act". */
  @uniqueItems maps_to?: string[];

  /** None means every request. An empty scope is refused, so that has one spelling. */
  scope?: PolicyScope;

  /** Rule keys, in order: registry.policy_rule.position. */
  @minItems(1) @uniqueItems rules: Key[];

  ...Record<never>;
}

/** Values within a kind are OR'd; kinds are AND'd. The five kinds are registry.policy_scope.target_kind. */
@minProperties(1)
model PolicyScope {
  @minItems(1) @uniqueItems principal_type?: PrincipalType[];
  @minItems(1) @uniqueItems principal?: PrincipalName[];
  @minItems(1) @uniqueItems group?: Key[];
  @minItems(1) @uniqueItems resource?: ResourceName[];
  @minItems(1) @uniqueItems data_class?: DataClass[];
  ...Record<never>;
}

/** defaults.yaml in a client's policy repo: the Auro defaults it applies, each at a version. */
model DefaultsFile {
  /** The file format. Only 1 exists. */
  schema_version: 1;

  /** An Auro default's policy key to the version applied. An empty map applies none. */
  defaults: Record<SemVer>;

  ...Record<never>;
}

/** A version as major.minor.patch, with no leading zeros. */
@pattern("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$")
scalar SemVer extends string;

/** A registry key: a policy, a rule or a group. */
@pattern("^[a-z0-9][a-z0-9._-]{0,127}$")
scalar Key extends string;

/** A principal as type:key, such as agent:intake-agent. */
@pattern("^(person|app|agent|vendor_agent):[a-z0-9][a-z0-9._-]*$")
scalar PrincipalName extends string;

/** A resource as type:key, such as system:case-system. */
@pattern("^(model|data_source|tool|system):[a-z0-9][a-z0-9._-]*$")
scalar ResourceName extends string;
