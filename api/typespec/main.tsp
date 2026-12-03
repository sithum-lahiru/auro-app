import "@typespec/http";
import "@typespec/openapi";
import "@typespec/json-schema";
import "./vocab.tsp";
import "./common.tsp";
import "./http.tsp";
import "./console.tsp";
import "./approvals.tsp";
import "./models.tsp";
import "./policy-cases.tsp";
import "./policy-files.tsp";
import "./connect.tsp";

using Http;
using JsonSchema;
using OpenAPI;
using AuroHttp;

/**
 * The Auro API: the one way in for the console, the CLI and the Python
 * services (ADR-014). Every operation is under /api/v1 and follows ADR-030.
 * Operations and models arrive with their own tickets.
 */
@service(#{ title: "Auro API" })
@info(#{ version: "0.0.0" })
@jsonSchema
@route("/api/v1")
namespace Auro;

/**
 * What a service reports at its health endpoint. The operations arrive with
 * each service's own ticket; the model is here so every generator has one
 * type to emit, which is what keeps `make generate` honest.
 */
model Health {
  status: "ok";
  service: string;
  version: string;
}

/** What a signed-in person may do in Auro. A closed set: anything else an issuer sends is dropped. */
enum Role {
  admin,
  approver,
  auditor,
}

/** The signed-in person, for the console's header and role checks. */
model Me {
  displayName: string;
  roles: Role[];
}

/** Who is signed in. Answers 401 without a session. */
@route("me")
@get
op getMe(): Me | ProblemResponse;
