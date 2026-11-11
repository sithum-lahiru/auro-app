import "@typespec/json-schema";
import "./vocab.tsp";

using JsonSchema;
using Auro;

/**
 * Shapes clients write as files, such as policy YAML (ADR-014). They sit
 * outside Auro so the OpenAPI emitter never writes them, and keep snake_case
 * because they are file contracts, not the API.
 */
@jsonSchema
namespace AuroFiles;

/** resources/models.yaml: the models a client approves, and for which data. */
model ModelList {
  /** The file format. Only 1 exists. */
  schema_version: 1;

  models: ApprovedModel[];
  ...Record<never>;
}

/** One pinned deployment. A different version is a different model. */
model ApprovedModel {
  /** The stable key a route names, such as gpt-4.1-mini-canada-east. */
  @pattern("^[a-z0-9][a-z0-9.-]*$")
  key: string;

  display_name: string;

  /** The name people recognise, such as gpt-4.1-mini. */
  family: string;

  /** Adapter key, such as azure-openai. */
  provider: string;

  /** The pinned version date or tag. Never latest. */
  @minLength(1)
  version: string;

  /** The provider's deployment type, which on Azure decides where a prompt is processed (ADR-020). */
  deployment_kind: string;

  region: string;

  /** Where prompts are processed, as an ISO 3166-1 alpha-2 code. */
  @pattern("^[A-Z]{2}$")
  residency: string;

  /** Only approved passes. deprecated stops traffic now, the same as retired. */
  status: "approved" | "deprecated" | "retired";

  @minItems(1)
  @uniqueItems
  allowed_data_classes: DataClass[];

  conditions?: ModelConditions;
  ...Record<never>;
}

/** What the deployment itself must meet for the approval to stand. */
model ModelConditions {
  @pattern("^[A-Z]{2}$")
  residency?: string;

  @minItems(1)
  deployment_kinds?: string[];

  ...Record<never>;
}
