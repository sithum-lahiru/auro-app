import "@typespec/http";
import "./common.tsp";

using Http;

/**
 * Shapes that exist only on the wire (ADR-030). They sit outside Auro because
 * the JSON Schema emitter emits every model in Auro and knows nothing of
 * @header or @query, so these would come out as object schemas that no body
 * ever matches.
 */
namespace AuroHttp;

/** A Problem, as application/problem+json with any status. */
@error
model ProblemResponse {
  @header contentType: "application/problem+json";
  @body body: Auro.Problem;
}

/** Spread into every list operation, as ...PageParams. */
model PageParams {
  /** The previous page's nextCursor. Absent for the first page. */
  @query cursor?: string;

  @query
  @minValue(1)
  @maxValue(200)
  limit?: int32 = 50;
}
