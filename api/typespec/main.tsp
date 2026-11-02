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
