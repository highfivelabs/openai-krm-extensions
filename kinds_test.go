// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"maps"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// Every kind, against the fake API built from types.yaml: create, update,
// drift repair, delete. It proves the descriptors and the controller agree;
// it does not prove OpenAI's API behaves as the descriptors say.
func TestEveryKindOnFake(t *testing.T) {
	hooks := maps.Clone(Hooks)
	// The fake reads a file list under the field's own name, not files[]:
	// TestSkillFiles checks what these two send.
	delete(hooks, "Skill")
	delete(hooks, "SkillVersion")
	kindtest.EveryKind(t, Types, Vendor, hooks)
}
