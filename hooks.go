// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Hooks are for what a descriptor can't say about a kind.
var Hooks = map[string][]reconciler.Hook{
	"AgentAutomation": {toolSearch, withheld(
		"target.agent.tools[].transport.authorization",
		"target.agent.tools[].transport.env",
		"target.agent.tools[].transport.headers",
		"target.environment.files[].data",
		"target.environment.plugins[].source",
		"target.environment.skills[].source",
	)},
	"AgentEnvironmentTemplate": {withheld("files[].data", "plugins[].source", "skills[].source")},
	"Skill":                    {skillFiles},
	"SkillVersion":             {skillFiles},
	"VaultCredential":          {publicClient},
}

// withheld: fields inside lists that OpenAI takes and leaves out of its
// answers, being confidential. Each is given the spec's value, so that it is
// not drift; a change of the spec is sent all the same. Fields outside lists
// are the descriptor's writeOnly.
func withheld(paths ...string) reconciler.Hook {
	return func(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
		exchange{answer: func(object map[string]any) error {
			for _, path := range paths {
				fillWithheld(body, object, strings.Split(path, "."))
			}
			return nil
		}}.with(api)
		return nil
	}
}

// fillWithheld copies the field at path from want to got where got does not
// have it, for each element of a list on the way ("files[]").
func fillWithheld(want, got any, path []string) {
	w, _ := want.(map[string]any)
	g, _ := got.(map[string]any)
	if w == nil || g == nil {
		return
	}
	field, isList := strings.CutSuffix(path[0], "[]")
	switch {
	case len(path) == 1:
		if _, answered := g[field]; !answered && w[field] != nil {
			g[field] = w[field]
		}
	case isList:
		wl, _ := w[field].([]any)
		gl, _ := g[field].([]any)
		for i := range min(len(wl), len(gl)) {
			fillWithheld(wl[i], gl[i], path[1:])
		}
	default:
		fillWithheld(w[field], g[field], path[1:])
	}
}

// toolSearch: an automation's agent takes a tool_search tool, and is answered
// without it. It is put back where the spec has it: else the tools after it
// would be compared with each other's.
func toolSearch(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	want, _ := tools(body)
	exchange{answer: func(object map[string]any) error {
		got, agent := tools(object)
		if agent == nil || slices.ContainsFunc(got, isToolSearch) {
			return nil
		}
		for i, tool := range want {
			if isToolSearch(tool) && i <= len(got) {
				got = slices.Insert(got, i, tool)
			}
		}
		agent["tools"] = got
		return nil
	}}.with(api)
	return nil
}

// tools are those of an automation's own agent, and that agent.
func tools(automation map[string]any) ([]any, map[string]any) {
	target, _ := automation["target"].(map[string]any)
	agent, _ := target["agent"].(map[string]any)
	list, _ := agent["tools"].([]any)
	return list, agent
}

func isToolSearch(tool any) bool {
	t, _ := tool.(map[string]any)
	return t["type"] == "tool_search"
}

// publicClient: a credential of an OAuth client without a secret is made with
// token_endpoint_auth none, which an update, having no secret to replace, does
// not take.
func publicClient(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, _ map[string]any) error {
	exchange{update: func(body, _ map[string]any) error {
		auth, _ := body["auth"].(map[string]any)
		refresh, _ := auth["refresh"].(map[string]any)
		if client, _ := refresh["token_endpoint_auth"].(map[string]any); client["type"] == "none" {
			delete(refresh, "token_endpoint_auth")
		}
		return nil
	}}.with(api)
	return nil
}

// skillFiles: a skill's files are sent as files[], and only one zip archive
// of them all as files. Its default version is for an update to set.
func skillFiles(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	name := "files[]"
	if files, _ := body["files"].([]any); len(files) == 1 {
		if f, _ := files[0].(map[string]any); f["contentType"] == "application/zip" {
			name = "files"
		}
	}
	client := *api.HTTP
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = formParts{names: map[string]string{"files": name, "default_version": ""}, next: next}
	api.HTTP = &client
	return nil
}

var quoted = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "%0D", "\n", "%0A")

// formParts gives the parts of a multipart request other names; "" leaves
// the part out.
type formParts struct {
	names map[string]string
	next  http.RoundTripper
}

func (t formParts) RoundTrip(req *http.Request) (*http.Response, error) {
	kind, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/form-data" || req.Body == nil {
		return t.next.RoundTrip(req)
	}
	var out bytes.Buffer
	w := multipart.NewWriter(&out)
	r := multipart.NewReader(req.Body, params["boundary"])
	defer func() { _ = req.Body.Close() }()
	for {
		part, err := r.NextRawPart()
		// Not errors.Is: a body cut short answers an error that wraps io.EOF,
		// and would be sent on as if it were whole.
		if err == io.EOF { //nolint:errorlint // a wrapped io.EOF is a truncated body
			break
		}
		if err != nil {
			return nil, err
		}
		if name, set := t.names[part.FormName()]; set {
			if name == "" {
				continue
			}
			_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
			if err != nil {
				return nil, err
			}
			// By hand: mime.FormatMediaType writes a name that is not ASCII
			// as filename*, which a form may not have (RFC 7578, 4.2).
			part.Header.Set("Content-Disposition", `form-data; name="`+name+`"; filename="`+quoted.Replace(disposition["filename"])+`"`)
		}
		to, err := w.CreatePart(part.Header)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(to, part); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Body = io.NopCloser(bytes.NewReader(out.Bytes()))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(out.Bytes())), nil }
	req.ContentLength = int64(out.Len())
	return t.next.RoundTrip(req)
}
