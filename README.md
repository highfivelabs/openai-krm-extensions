# openai-krm-extensions

Kubernetes kinds for the OpenAI platform configuration that OpenAI's own
Terraform provider (`openai/openai`) manages through the Administration API:
projects and their users, groups, roles, service accounts, rate limits,
spend limits and alerts, data retention, model and hosted-tool permissions,
service tiers; organization users, groups, roles, invites, certificates,
external keys, health alert rules, webhook endpoints and workload identity
federation. OpenAI publishes no Kubernetes operator.

By the numbers: `openai/openai` 1.8.1 has 36 resources. This repository adds
**31 kinds** standing in for **31 of 36 (86%)** of them. The other 5 are in
"Not covered" below.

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
resource (`hack/gen/terraform-gaps.json`) and writes:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list

`hack/gen/vendor.yaml` holds the corrections the spec alone can't give
(which path a Terraform type stands for, a rate limit found in its project's
list, updates by POST). `hack/handwritten/types.yaml` holds the one kind the
generator can't express: `Project`, which is archived rather than deleted.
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

## Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
5 of the 36 Terraform gap types have no kind: 1 is a draft (generated, never reconciled; each open item in `zz_generated.report.md`), and 4 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `openai_mcp_tunnel` | draft `McpTunnel` | no API in spec: no path has the words mcp, tunnel; fields from Terraform schema; confirm against API: name |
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
