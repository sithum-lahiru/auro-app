// Package packs ships the kernel's Cedar schema, which every rule is checked
// against (ADR-029), and Auro's default policies as a policy repo: one Cedar
// rule per file in rules/, and one policy per file in policies/.
package packs

import "embed"

//go:embed auro.cedarschema
var Schema []byte

// Repo is Auro's policy repo, rules/ and policies/, for repo.Load.
//
//go:embed rules policies
var Repo embed.FS
