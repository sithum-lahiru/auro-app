namespace Auro;

// The closed vocabulary, value for value with vocab.* in docs/data-model.md
// (ADR-009). A new value is a migration first, then a line here.

/** vocab.principal_type */
enum PrincipalType { person, app, agent, vendor_agent }

/** vocab.resource_type. `model` is a TypeSpec keyword, so it is escaped. */
enum ResourceType { `model`, data_source, tool, system }

/** vocab.action */
enum Action { invoke, read, write, call, export }

/** vocab.data_class */
enum DataClass { phi, pii, pci, internal, public }

/** vocab.effect */
enum Effect { allow, deny, require_approval, route, redact }

/** vocab.result */
enum Result { allow, deny, pending }

/** vocab.entry_point */
enum EntryPoint { gateway, hook, connect }

/** vocab.identification */
enum Identification { signed, asserted, observed }

/** vocab.object_source */
enum ObjectSource { declared, observed, seeded }
