// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// What OpenAI leaves out of an answer is no drift, and what it answers
// differently is: the fake API of the other tests answers what it was sent.
func TestWithheldFieldsAreNotDrift(t *testing.T) {
	for _, c := range []struct {
		name, kind, spec, answer string
		drift                    string
	}{
		{"template", "AgentEnvironmentTemplate",
			`{"files":[{"type":"inline","path":"/a","data":"x"}],"skills":[{"type":"skill_reference","skill_id":"s1"},{"type":"inline","name":"n","description":"d","source":{"type":"base64","data":"x"}}]}`,
			`{"files":[{"type":"inline","path":"/a","size_bytes":1}],"skills":[{"type":"skill_reference","skill_id":"s1","version":null},{"type":"inline","name":"n","description":"d"}]}`, ""},
		{"another path", "AgentEnvironmentTemplate", `{"files":[{"type":"inline","path":"/a","data":"x"}]}`,
			`{"files":[{"type":"inline","path":"/b","size_bytes":1}]}`, "files[0].path"},
		{"file removed elsewhere", "AgentEnvironmentTemplate", `{"files":[{"type":"inline","path":"/a","data":"x"}]}`, `{"files":[]}`, "files"},
		{"automation", "AgentAutomation",
			`{"target":{"type":"new_session","agent":{"model":"m","tools":[{"type":"mcp","transport":{"type":"http","server_url":"https://a","headers":{"X":"y"}}}]},"environment":{"plugins":[{"name":"p","source":{"data":"x"}}]}}}`,
			`{"target":{"type":"new_session","agent":{"model":"m","tools":[{"type":"mcp","transport":{"type":"http","server_url":"https://a"}}]},"environment":{"plugins":[{"name":"p"}]}}}`, ""},
		{"another server", "AgentAutomation",
			`{"target":{"agent":{"tools":[{"type":"mcp","transport":{"server_url":"https://a","headers":{"X":"y"}}}]}}}`,
			`{"target":{"agent":{"tools":[{"type":"mcp","transport":{"server_url":"https://b"}}]}}}`, "target.agent.tools[0].transport.server_url"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, c.answer) }))
			defer srv.Close()
			spec, api := decode(t, c.spec), rest.New(Vendor, srv.URL, map[string]string{"apiKey": "k"})
			runHooks(t, c.kind, api, spec)
			got, err := api.Do(t.Context(), http.MethodGet, "/object", nil)
			if err != nil {
				t.Fatal(err)
			}
			if drift := reconciler.Drift(spec, got, nil); drift != c.drift {
				t.Errorf("drift %q, want %q", drift, c.drift)
			}
		})
	}
}

// What the create of a skill sends: its files as files[], an archive of them
// as files, and no default version, which only an update takes.
func TestSkillFiles(t *testing.T) {
	for _, c := range []struct {
		name, spec string
		want       map[string][]string // the files sent, by part name
	}{
		{"files", `{"default_version":"2","files":[{"name":"s/SKILL.md","content":"a"},{"name":"s/run.py","content":"b"}]}`,
			map[string][]string{"files[]": {"s/SKILL.md=a", "s/run.py=b"}}},
		{"archive", `{"default_version":"2","files":[{"name":"s.zip","contentBase64":"UEs=","contentType":"application/zip"}]}`,
			map[string][]string{"files": {"s.zip=PK"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := map[string][]string{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				form, err := r.MultipartReader()
				if err != nil {
					t.Error(err)
					return
				}
				for {
					part, err := form.NextRawPart()
					if err != nil {
						break
					}
					data, _ := io.ReadAll(part)
					got[part.FormName()] = append(got[part.FormName()], fileName(part.Header.Get("Content-Disposition"))+"="+string(data))
				}
				_, _ = io.WriteString(w, `{}`)
			}))
			defer srv.Close()
			spec, api := decode(t, c.spec), rest.New(Vendor, srv.URL, map[string]string{"apiKey": "k"})
			runHooks(t, "Skill", api, spec)
			if _, err := api.Do(t.Context(), http.MethodPost, "/skills", &rest.MultipartBody{Fields: spec, Files: []string{"files"}}); err != nil {
				t.Fatal(err)
			}
			if !maps.EqualFunc(got, c.want, slices.Equal) {
				t.Errorf("sent %v, want %v", got, c.want)
			}
		})
	}
}

// A Connection holds an Admin API key or a project's API key.
func TestEitherKeySignsIn(t *testing.T) {
	for _, key := range []string{"adminKey", "apiKey"} {
		if missing := Vendor.MissingKeys(map[string][]byte{key: []byte("k")}); missing != "" {
			t.Errorf("%s alone: missing %s", key, missing)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		Vendor.Authorize(r, map[string]string{key: "k"})
		if got := r.Header.Get("Authorization"); got != "Bearer k" {
			t.Errorf("%s: Authorization %q", key, got)
		}
	}
	if Vendor.MissingKeys(nil) == "" {
		t.Error("no key: nothing missing")
	}
}

func runHooks(t *testing.T, kind string, api *rest.Client, spec map[string]any) {
	t.Helper()
	f, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Kinds {
		if f.Kinds[i].Kind != kind {
			continue
		}
		for _, hook := range Hooks[kind] {
			if err := hook(t.Context(), api, &f.Kinds[i], map[string]string{}, spec); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	t.Fatalf("no kind %s", kind)
}

// fileName is a part's whole file name: Part.FileName keeps only its last
// element, and OpenAI takes the path.
func fileName(disposition string) string {
	_, params, _ := mime.ParseMediaType(disposition)
	return params["filename"]
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return m
}
