// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Vendor is how the manager reaches OpenAI's Administration API, which
// takes an organization's Admin API key as a bearer token.
var Vendor = &rest.Vendor{
	Name:           "openai",
	DefaultBaseURL: "https://api.openai.com/v1",
	// AllowedHosts: under the "public" endpoint policy (--endpoints), only
	// these.
	AllowedHosts:   []string{"api.openai.com"},
	CredentialKeys: []string{"adminKey"},
	Authorize:      func(r *http.Request, c map[string]string) { r.Header.Set("Authorization", "Bearer "+c["adminKey"]) },
}
