// Package agentharness carries the rules and stack templates that
// `harness apply` installs into a project.
package agentharness

import "embed"

// Files holds base/ and stacks/ as they are in this repository.
//
//go:embed all:base all:stacks all:profiles
var Files embed.FS
