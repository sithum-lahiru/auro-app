// Package jsonschema embeds the JSON Schema that `make generate` emits from
// api/typespec, so code that reads a file contract, such as a policy repo's
// policies/<key>.yaml, checks it against the schema clients see. This file is
// hand-written; every .json beside it is generated.
package jsonschema

import "embed"

// FS holds every generated schema, by file name, such as PolicyFile.json.
//
//go:embed *.json
var FS embed.FS
