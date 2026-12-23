# openai-krm-extensions

Kubernetes kinds for the OpenAI platform. Those OpenAI's own Terraform
provider (`openai/openai`) manages through the Administration API: projects
and their users, groups, roles, service accounts, rate limits, spend limits
and alerts, data retention, model and hosted-tool permissions, service tiers;
organization users, groups, roles, invites, certificates, external keys,
health alert rules, webhook endpoints and workload identity federation. And
those it does not: agents, their automations and environment templates,
vaults, vector stores, files, skills, API keys, external storage and
organization settings. OpenAI publishes no Kubernetes operator.

By the numbers: `openai/openai` 1.8.1 has 36 resources. Of this repository's
**48 kinds**, 32 stand in for **32 of 36 (89%)** of them; the other 4 are in
"Not covered" below. The other 16 kinds are for API resources it has no type
for. `docs/coverage` counts the whole API, and its `priority.csv` says why a
resource has no kind; a test keeps that list whole.

**Readiness:** every kind is `fake`: proven against the fake API built from
`types.yaml` (`TestEveryKindOnFake`, and the rehearsal cassettes in
`hack/fake/cassettes`), not yet against the real API. The live tests wait on
a test organization's Admin API key (`hack/live/live.yaml`).

## How it works

The kinds are generated from OpenAI's OpenAPI spec
([openai/openai-openapi](https://github.com/openai/openai-openapi), MIT,
pinned to a commit in `hack/gen/vendor.yaml`) by
[krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator, which keeps the API resources that stand in for a Terraform
resource (`hack/gen/terraform-gaps.json`) and those `vendor.yaml`'s
`apiKinds` names, and writes:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list

`hack/gen/vendor.yaml` holds the corrections the spec alone can't give
(which path a Terraform type stands for, a rate limit found in its project's
list, updates by POST). `hack/handwritten/types.yaml` holds the one kind the
generator can't express: `Project`, which is archived rather than deleted.
`hooks.go` fills in what OpenAI leaves out of its answers inside a list, so
that it is not taken for drift, and sends a skill's files the way it takes them.
Each kind's calls were checked against the ones the provider makes.

One generic manager (`cmd/manager`) runs every kind on krm-rest-runtime's
reconciler: it creates the resource, reads it back every 10 minutes and puts
back anything changed outside Kubernetes, and deletes it with the object.
Spec fields keep the API's own names, so OpenAI's API reference applies
field for field. Path parameters are spec fields too.

Field descriptions come from the OpenAPI spec, never from the Terraform
provider.

Deleting a `Project` archives it, as the provider's destroy does. An
archived project counts as gone, so the object makes a new one. Settings
that always exist (`OrganizationDataRetention`, `ProjectDataRetention`,
`ProjectServiceTierSettings`, `ProjectHostedToolPermissions`) and a
project's rate limits (`ProjectRateLimit`) are taken over and updated, never
deleted: deleting the object leaves them as they are, as Terraform does.

## Install

```sh
kubectl kustomize config/default | KO_DOCKER_REPO=<registry> ko resolve -f - | kubectl apply --server-side -f -
```

Then, in each namespace that manages OpenAI resources, a Secret with
`adminKey` (an Admin API key) and a Connection named `default`
(`config/samples/connection.yaml`). Objects use it unless
`spec.connectionRef.name` names another.

Agents, vaults, vector stores, files and skills belong to a project, and
OpenAI takes a project's API key for them, not an Admin API key. Give them a
Connection of their own whose Secret holds `apiKey` instead of `adminKey`,
and name it in `spec.connectionRef`.

To run only some API groups, install those groups' CRDs from `config/crds`
and pass `--groups` to the manager.

A project with a service account:

```yaml
apiVersion: project.openai.hfl.dev/v1alpha1
kind: Project
metadata:
  name: search
spec:
  name: search
---
apiVersion: project.openai.hfl.dev/v1alpha1
kind: ProjectServiceAccount
metadata:
  name: search-indexer
spec:
  projectID: proj_abc123
  name: indexer
```

The kinds and their calls are in `zz_generated.report.md`.

## Agents, vector stores, skills and keys

These have no Terraform type.

| Kind (`<group>.openai.hfl.dev/v1alpha1`) | Key | What it manages |
| --- | --- | --- |
| `agent` `Agent`, `AgentAutomation` | project | A reusable agent, and when it runs |
| `agent` `AgentEnvironmentTemplate` | project | What a session's environment starts with |
| `vault` `Vault`, `VaultCredential` | project | Credentials agents may use |
| `vector` `VectorStore`, `VectorStoreFile` | project | A store for file search and the files in it |
| `file` `File` | project | An uploaded file, up to about 1 MiB |
| `skill` `Skill`, `SkillVersion` | project | A skill and its later versions |
| `admin` `AdminApiKey` | admin | An Admin API key |
| `project` `ProjectApiKey` | admin | The spend limit and scopes of a key that is there already |
| `external` `ExternalStorage` | admin | A bucket of yours for a project's data |
| `organization` `Organization`, `OrganizationApiKeySettings`, `OrganizationServiceTierSettings` | admin | The organization's name, which keys may be made, and its service tiers |

**Keys shown once.** `AdminApiKey`, and an `ExternalStorage` with a
`custom_endpoint`, must name a Secret in `spec.writeSecretRef`: OpenAI answers
the key or signing secret only when it makes it. An Admin API key can change
the whole organization, so give the right to create `AdminApiKey` objects, and
to read their Secrets, only to people who may have one.

**Secrets you give.** Set a `VaultCredential`'s value with `secretRefs`, for
example `secretRefs: {auth.token: {name: mcp, key: token}}`. OpenAI never
answers it, so a value changed elsewhere is not seen; a changed spec is sent.
OpenAI refreshes an OAuth token itself: put the current tokens in the Secret
before you change such a credential, or the old ones are sent again.
The same goes for an environment template's `env` and `setup_commands` and a
key's `scopes`.

**Deleting.** A `Vault` takes its credentials with it, a `Skill` its versions
and a `VectorStore` its index. An `AdminApiKey` or a `ProjectApiKey` stops
whatever uses the key, and an `ExternalStorage` disconnects your bucket. Each
is deleted at OpenAI only if the object carries
`krm.hfl.dev/deletion-policy: delete`.

**What ends on its own.** A `File` with `expires_after` is uploaded again, and
an `AdminApiKey` with `expires_in_seconds` made again, once it is gone and
while the object is there. An expired `VectorStore` stays and is not Ready.

## Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
4 of the 36 Terraform gap types have no kind: 4 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `openai_tenant_workload_identity_federation_rule` | not built | Another API and credential: the tenant admin API (a tenant admin key, tenant_base_url), not the organization Administration API this manager's Connection reaches, and not in the pinned spec. |
| `openai_tenant_workload_identity_provider` | not built | Another API and credential: the tenant admin API (a tenant admin key, tenant_base_url), not the organization Administration API this manager's Connection reaches, and not in the pinned spec. |
| `openai_workspace_workload_identity_federation_rule` | not built | Another API and credential: the ChatGPT workspace admin API (api.chatgpt.com, a workspace admin personal access token), not the organization Administration API, and not in the pinned spec. |
| `openai_workspace_workload_identity_provider` | not built | Another API and credential: the ChatGPT workspace admin API (api.chatgpt.com, a workspace admin personal access token), not the organization Administration API, and not in the pinned spec. |
<!-- END generated: not covered -->

## For agents (MCP)

`cmd/mcp` serves this repository's kinds over the Model Context Protocol
(stdio), from `types.yaml`, `config/crds` and the live tests' records.
`.mcp.json` registers it, so an agent session opened in this repository has
it without setup. Elsewhere, run it from the repository root:

```sh
go run ./cmd/mcp
```

Nothing it does reaches the real API. krm-rest-runtime's README ("For
agents") has the details.

## Regenerate

```sh
hack/gen/generate.sh             # needs python3 + pyyaml, and krm-rest-runtime beside this repo
go test ./...
```

To move to a new spec: change its commit in `hack/gen/vendor.yaml` and
`hack/gen/fetch-specs.sh`, delete `hack/gen/specs/`, and regenerate. To move
to a new provider release: change `tf_version` in
`hack/gen/terraform-gaps.json` (and its list of resources), run
krm-rest-runtime's `gen/tfschema.py hack/gen/vendor.yaml`, and regenerate.

## Licence

Apache-2.0. The OpenAPI spec is OpenAI's, under MIT.
