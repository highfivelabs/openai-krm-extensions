// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// The manager's ClusterRole grants only get, create and update on Secrets,
// and its Deployment sets GOMEMLIMIT from the container's memory limit.
func TestDeployConfig(t *testing.T) { kindtest.ValidDeployConfig(t, ".") }
