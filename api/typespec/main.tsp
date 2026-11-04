import "@typespec/http";
import "@typespec/openapi";
import "@typespec/json-schema";

using Http;
using JsonSchema;
using OpenAPI;

/**
 * The Auro API: the one way in for the console, the CLI and the Python
 * services (ADR-014). Operations and models arrive with their own tickets;
 * this file fixes the namespace and the emitters.
 */
@service(#{ title: "Auro API" })
@info(#{ version: "0.0.0" })
@jsonSchema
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

/** Every refusal and failure. title is plain language a person can read; there is no raw code. */
@error
model Problem {
  @statusCode status: 400 | 401 | 403 | 404 | 409 | 500 | 503;
  title: string;
  detail?: string;
}

/** Who is signed in. Answers 401 without a session. */
@route("/api/me")
@get
op getMe(): Me | Problem;
