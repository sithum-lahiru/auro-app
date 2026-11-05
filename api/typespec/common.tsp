import "@typespec/http";

using Http;

namespace Auro;

/** An Auro id: a UUIDv7 made in Go (docs/data-model.md). */
@format("uuid")
scalar uuid extends string;

/**
 * Every refusal and failure (ADR-030). It is the default response of every
 * operation, so no operation lists its own error codes. title is one plain
 * sentence a person can read. Nothing in it comes from a request value, a
 * prompt, a payload or personal information.
 */
@error
model Problem {
  /** A stable name for code to branch on, such as no-session. Never shown to a person. */
  type?: string;

  /** The HTTP status, repeated in the body. */
  @minValue(400)
  @maxValue(599)
  status: int32;

  title: string;
  detail?: string;
}

/** One page of a list. items is never null; nextCursor is absent on the last page. */
@friendlyName("{name}Page", T)
model Page<T> {
  items: T[];

  /** Opaque. Pass it back as cursor for the next page. */
  nextCursor?: string;
}
