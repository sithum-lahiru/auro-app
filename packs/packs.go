// Package packs ships the kernel's Cedar schema, which every pack is checked
// against (ADR-029). Auro's default packs sit beside it as Cedar files.
package packs

import _ "embed"

//go:embed auro.cedarschema
var Schema []byte
