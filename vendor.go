// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"cmp"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Vendor is how the manager reaches OpenAI's API, which takes a key as a
// bearer token: the Administration API an organization's Admin API key
// (adminKey), and a project's own resources (agents, vaults, files, vector
// stores, skills) one of the project's API keys (apiKey). A Connection holds
// one of the two.
var Vendor = &rest.Vendor{
	Name:           "openai",
	DefaultBaseURL: "https://api.openai.com/v1",
	// AllowedHosts: under the "public" endpoint policy (--endpoints), only
	// these.
	AllowedHosts:      []string{"api.openai.com"},
	CredentialKeys:    []string{"adminKey"},
	AltCredentialKeys: [][]string{{"apiKey"}},
	Authorize: func(r *http.Request, c map[string]string) {
		r.Header.Set("Authorization", "Bearer "+cmp.Or(c["adminKey"], c["apiKey"]))
	},
}
