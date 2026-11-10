// Package packs ships the kernel's Cedar schema, which every pack is checked
// against (ADR-029). The packs arrive with their own tickets.
package packs

import _ "embed"

//go:embed auro.cedarschema
var Schema []byte
