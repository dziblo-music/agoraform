# Agoraform

**Marketing Infrastructure as Code for humans and AI agents.**

Agoraform is an open-source Go CLI and declarative execution layer for
marketing infrastructure. Define marketing-platform configuration in YAML,
review changes with a non-mutating plan, and reconcile supported resources
through provider APIs.

Start with [Matomo](providers/matomo/README.md),
[Google Ads](providers/googleads/README.md), and
[Meta Ads](providers/meta/README.md) using a shared workflow rather than
separate orchestration logic for each platform.

## Why Agoraform?

AI agents can design campaigns, generate creative, and interact directly with
marketing-platform APIs. For a one-off campaign, direct API access may be
sufficient. Managing infrastructure over time, however, requires more than
executing a sequence of API calls.

Just as infrastructure as code complements AI agents that provision cloud
resources, marketing infrastructure as code gives marketers, engineers, and
agents a persistent, reviewable definition of the configuration they manage.

Agoraform separates **deciding what should change** from **managing how those
changes are applied**:

- **Declarative desired state:** store campaign and tracking configuration in
  YAML that can be reviewed, versioned, and reused.
- **Reviewable changes:** inspect a non-mutating plan before changing remote
  resources, including changes to managed budgets and serving status.
- **Repeatable execution:** reconcile supported resources against live state
  and retain provider identities in local state instead of relying on an
  agent's conversation history.
- **Cross-platform dependencies:** use logical references and declared outputs
  to connect resources and apply prerequisites in dependency order.
- **Existing infrastructure:** import or reference supported remote resources
  without treating every resource as a new creation.
- **Explicit lifecycle boundaries:** new serving resources default to paused
  where supported; teardown is a separate, explicitly confirmed operation.
- **Agent independence:** use the same manifests and CLI whether a person,
  script, CI pipeline, or AI agent is driving the workflow.

The goal is not to replace marketing expertise or campaign optimization. It
is to avoid rebuilding resource management, validation, dependency ordering,
and state reconciliation for every campaign or every agent.

## AI-powered marketing workflows

Agoraform can be used by an AI agent through its existing CLI. The agent can
help design a campaign, generate or revise the manifest, inspect a plan, and
propose changes based on performance data. Agoraform handles the supported
infrastructure operations; the decision to enable spend or change campaign
strategy remains with the user or the surrounding automation.

```mermaid
flowchart TD
    H[Human or marketing team] -->|Goals, budget, constraints| A[AI agent or automation]
    A -->|Propose desired state| M[YAML manifest]
    M --> E[Agoraform]
    E -->|Non-mutating plan| R[Human or external approval workflow]
    R -->|Authorize apply| E
    E -->|Reconcile supported resources| P[Matomo, Google Ads, Meta Ads]
    P -->|Performance data via separate reporting| A
```

A typical workflow is:

1. Define marketing objectives, budgets, audiences, and measurement needs.
2. Have a person or agent write the desired configuration and supply
   finished creative assets.
3. Run `agoraform validate` and `agoraform plan` to check the configuration
   and review the proposed changes.
4. After review, run `agoraform apply` and then `agoraform plan` again to
   verify convergence of the supported configuration.
5. Verify application events, conversion tracking, and campaign readiness
   independently before enabling spend.
6. Analyze campaign performance outside Agoraform, update the manifest when
   changes are warranted, and repeat the review and reconciliation cycle.

Agoraform does not require an AI model or provide one of its own. It does not
currently generate marketing strategies or creative, collect campaign
performance data for optimization, or make autonomous bidding decisions.
`apply` builds a fresh plan; it does not execute an immutable, previously
approved plan artifact. Approval and spend policies must currently be
implemented by the surrounding workflow.

## Project direction

Agoraform aims to become a dependable, model-agnostic infrastructure layer
for AI-assisted marketing and for teams that prefer marketing as code without
AI. The priority is to make the existing providers reliable and prove their
value in complete campaign workflows before expanding platform coverage.

Potential future improvements include:

- Structured, machine-readable plans and diagnostics for agents and CI.
- First-class agent integrations, such as a dedicated skill or MCP server.
- Budget and lifecycle policies, approval enforcement, and execution history.
- Shared state and locking for teams and concurrent automation.
- Automated verification of supported tracking and campaign configuration.

These are areas for exploration, not guarantees of the current release or
commitments to a release date. See [current development limitations](#current-development-limitations)
for the boundaries of the existing implementation.

## Core workflow

The provider-neutral workflow is:

```text
validate -> plan -> apply -> plan
```

Use `import` to adopt supported existing remote objects without mutating them.
Use `destroy` to tear down managed resources that are present in the manifest
and bound in state, in reverse dependency order, after an explicit
confirmation (or `--auto-approve`). Removing a resource from the manifest
does not destroy or prune it.

## v0.7.0 preview

This release focuses on production hardening across three providers. See
[upgrade notes and release limitations](docs/v0.7.md) before changing a
v0.6 project.

- **Matomo** tracks initial and route-change SPA pageviews and can read
  an authenticated User ID from the Data Layer.
- **Google Ads** supports Search campaign negatives, sitelinks, callouts
  and eligible image, business logo and business name assets.
- **Meta Ads** supports managed local media and references to existing
  interests and Custom Audiences, including audience exclusions.

Agoraform creates and configures marketing infrastructure. You supply
finished creative, copy and application events. Your team monitors results,
reviews search terms and decides whether to change bids, budgets or ads.
Agoraform never optimizes campaigns from performance data.

The [30-day paid acquisition example](examples/paid-acquisition/README.md)
combines all three providers in one paused campaign workflow. Its
[variants](examples/paid-acquisition/variants/README.md) demonstrate Google
image and business assets and existing Meta media and audience references.

### Meta website campaigns

The provider pins
Graph and Marketing API v26.0. `meta.pixel` is an import/adopt binding for an
existing website Pixel/Dataset. `meta.custom_conversion` manages website
Custom Conversions against that event source. `meta.campaign` manages safe,
paused-by-default ODAX campaigns and optional campaign-level budgets.
`meta.ad_set` manages budget ownership, schedules, a typed targeting subset
with Custom Audience and interest references, Instagram Feed/Stories/Reels
placements, and website-conversion
optimization. `meta.image` and `meta.video` upload finished local files
through `source.file`. `meta.ad_creative` manages typed image and
video website creatives via those managed resources or external media ids,
Instagram identity, and attribution URL
tags. `meta.ad` binds an ad set to a creative,
defaults new ads to `PAUSED`, supports explicit creative repointing, and
completes the initial serving-resource graph.

## Install

Official release artifacts require no runtime besides the binary. They are
built with Go 1.26.7 and `CGO_ENABLED=0`.

### GitHub Releases

1. Once published, download the `v0.7.0` archive for your OS and architecture from GitHub
   Releases.
2. Download `checksums.txt` from the same release and verify the archive.
3. Extract `agoraform` (`agoraform.exe` on Windows) and place it on `PATH`.
4. Confirm the version:

```bash
agoraform --version
```

A v0.7.0 binary prints `0.7.0`. Git tags use the Go convention with a `v`
prefix. Untagged local builds print `0.0.0-dev`.

Release archives:

| File | Platform |
| --- | --- |
| `agoraform_0.7.0_linux_amd64.tar.gz` | Linux amd64 |
| `agoraform_0.7.0_linux_arm64.tar.gz` | Linux arm64 |
| `agoraform_0.7.0_darwin_amd64.tar.gz` | macOS amd64 |
| `agoraform_0.7.0_darwin_arm64.tar.gz` | macOS arm64 |
| `agoraform_0.7.0_windows_amd64.zip` | Windows amd64 |

Archives include the license and notice, README, changelog, upgrade
notes and examples for all three providers, including the multi-file
configuration and the Meta website campaign with its sample image.

### go install (after publication)

Requires Go 1.26.7 or newer:

```bash
go install github.com/dziblo-music/agoraform/cmd/agoraform@v0.7.0
```

### Build current source

```bash
git clone https://github.com/dziblo-music/agoraform.git
cd agoraform
go build -o agoraform ./cmd/agoraform
./agoraform --version
```

On Windows:

```powershell
go build -o agoraform.exe ./cmd/agoraform
```

## Runtime configuration

Matomo credentials and connection details stay outside the manifest:

```text
MATOMO_URL            Matomo base URL, for example https://matomo.example.com
MATOMO_TOKEN_AUTH     API token
MATOMO_SITE_ID        numeric site id
MATOMO_CONTAINER_ID   existing Tag Manager container id when no matomo.container resource is declared
```

Credentials never belong in YAML, plan output, logs, or local state.

Google Ads credentials stay outside the manifest as well:

```text
GOOGLE_ADS_DEVELOPER_TOKEN     Google Ads API developer token
GOOGLE_ADS_CLIENT_ID           OAuth 2.0 client ID
GOOGLE_ADS_CLIENT_SECRET       OAuth 2.0 client secret
GOOGLE_ADS_REFRESH_TOKEN       OAuth 2.0 refresh token
GOOGLE_ADS_CUSTOMER_ID         10-digit customer ID (hyphens optional)
GOOGLE_ADS_LOGIN_CUSTOMER_ID   optional manager-account customer ID
```

The `googleads` provider manages supported website conversion actions,
customer conversion-goal biddability, daily Search campaign budgets, Search
campaigns, campaign conversion-goal biddability, Search ad groups, Search
keywords, Responsive Search Ads, and campaign location and language
targeting. See the [Google Ads setup guide](docs/google-ads-setup.md),
[provider reference](providers/googleads/README.md),
[v0.4 Search campaign example](examples/googleads-search/README.md), and
[v0.3 conversion example](examples/googleads-conversion/README.md). The
[v0.5 Matomo + Google Ads lifecycle example](examples/matomo-googleads/README.md)
joins both providers across greenfield apply, import, and destroy.

The Meta provider foundation uses runtime-only configuration:

```text
META_ACCESS_TOKEN    Meta access token; prefer a system-user token for automation
META_AD_ACCOUNT_ID   numeric or act_<numeric> ad account ID
```

Declare `meta: {}` in the providers block. Validation checks the granted
`ads_management` permission and ad-account access with non-mutating requests.
All requests are pinned to Graph and Marketing API v26.0. See the
[Meta provider reference](providers/meta/README.md).

Non-secret publication desired state belongs in the Matomo provider manifest:

```yaml
providers:
  matomo:
    publish: true
    environment: live
```

`publish` defaults to `false`; `environment` defaults to `live` when
publication is enabled.

## v0.5 Matomo + Google Ads lifecycle

The primary v0.5 example manages a website `trialStarted` conversion across
Matomo Tag Manager and Google Ads:

- an Agoraform-managed Matomo container, Matomo Configuration variable,
  Data Layer variable, and custom-event trigger;
- a Google Ads website `SIGNUP` conversion action and account-default
  `SIGNUP` / `WEBSITE` goal biddability;
- a Matomo Google Ads conversion tag that consumes `conversionId` and
  `conversionLabel` from the managed conversion action through
  `{ $ref, output }`;
- declarative publication to `live`;
- import of an equivalent existing setup and destroy in reverse
  dependency order.

Omit `MATOMO_CONTAINER_ID` for the managed-container manifest. Set Matomo
and Google Ads runtime configuration, then copy the included example. Load
secret values from your normal secret manager; for an interactive Bash
session, `read -s` avoids placing typed secrets in shell command history:

```bash
export MATOMO_URL=https://matomo.example.com
export MATOMO_SITE_ID=1
export GOOGLE_ADS_CLIENT_ID=replace-with-your-oauth-client-id
export GOOGLE_ADS_CUSTOMER_ID=1234567890

read -rsp "Matomo API token: " MATOMO_TOKEN_AUTH; echo
export MATOMO_TOKEN_AUTH
read -rsp "Google Ads developer token: " GOOGLE_ADS_DEVELOPER_TOKEN; echo
export GOOGLE_ADS_DEVELOPER_TOKEN
read -rsp "Google Ads OAuth client secret: " GOOGLE_ADS_CLIENT_SECRET; echo
export GOOGLE_ADS_CLIENT_SECRET
read -rsp "Google Ads refresh token: " GOOGLE_ADS_REFRESH_TOKEN; echo
export GOOGLE_ADS_REFRESH_TOKEN

cp examples/matomo-googleads/agoraform.yaml agoraform.yaml
```

Do not substitute literal secret values into those prompt commands. On
automated systems, inject the secrets from your secret manager.

Run:

```bash
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Review the first plan before applying. Apply creates the Google Ads
conversion action before the Matomo conversion tag. The customer conversion
goal is created by Google Ads; Agoraform adopts or updates it. The final
plan should report `No changes.` when desired configuration, local state,
and remote state are unchanged.

See [the Matomo + Google Ads lifecycle example](examples/matomo-googleads/README.md)
for the application-side event contract, exact apply and destroy ordering,
the external-container variant, import, and verification.

## v0.4 Google Ads Search campaign

The primary v0.4 example manages a paused SaaS paid-acquisition Search
campaign in Google Ads:

- website `Trial Started` conversion measurement and account-default
  `SIGNUP` / `WEBSITE` goal biddability;
- a dedicated daily Search budget and paused Search campaign that
  maximizes conversions;
- campaign-level conversion-goal selection, United States location
  targeting, and English language targeting;
- a paused Search ad group with explicit `EXACT`, `PHRASE`, and `BROAD`
  keywords plus negative-keyword coverage;
- a paused Responsive Search Ad with placeholder copy and
  `https://example.com/` landing URLs;
- logical `$ref` values so Agoraform applies the graph in dependency
  order.

The example stays paused until you verify the campaign in Google Ads and
intentionally change `status`. Agoraform does not generate creative or
enable spend automatically.

Set Google Ads runtime configuration, then copy the included example. Load
secret values from your normal secret manager; for an interactive Bash session,
`read -s` avoids placing typed secrets in shell command history:

```bash
export GOOGLE_ADS_CLIENT_ID=replace-with-your-oauth-client-id
export GOOGLE_ADS_CUSTOMER_ID=1234567890

read -rsp "Google Ads developer token: " GOOGLE_ADS_DEVELOPER_TOKEN; echo
export GOOGLE_ADS_DEVELOPER_TOKEN
read -rsp "Google Ads OAuth client secret: " GOOGLE_ADS_CLIENT_SECRET; echo
export GOOGLE_ADS_CLIENT_SECRET
read -rsp "Google Ads refresh token: " GOOGLE_ADS_REFRESH_TOKEN; echo
export GOOGLE_ADS_REFRESH_TOKEN

cp examples/googleads-search/agoraform.yaml agoraform.yaml
```

Do not substitute literal secret values into those prompt commands. On
automated systems, inject the `GOOGLE_ADS_*` secrets from your secret manager.

Run:

```bash
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Review the first plan before applying. Customer and campaign conversion
goals are created by Google Ads; Agoraform adopts or updates them and never
attempts unsupported create or delete operations. The final plan should
report `No changes.` when desired configuration, local state, and remote
state are unchanged.

See [the Google Ads Search campaign example](examples/googleads-search/README.md)
for Google Ads verification before enabling spend, and import of an
equivalent manually configured campaign.

## Safe serving state and replacement

v0.4.0 Search resources stay paused until you review them in Google Ads and
change `status` in the manifest:

- new campaigns, ad groups, positive keywords, and Responsive Search Ads
  default to `PAUSED`;
- negative keywords default to `ENABLED` because Google Ads does not allow
  paused negative ad-group criteria;
- enabling spend is a reviewed `status` update, not an automatic side
  effect of apply.

Agoraform `apply` never deletes remote Google Ads objects. Immutable identity
fields fail planning instead of hiding a destroy-and-recreate:

- keyword `text`, `matchType`, `negative`, and parent ad group;
- campaign location, language, and whether a location is excluded;
- Responsive Search Ad parent ad group;
- ad group parent campaign.

Create a new resource address for those identity changes. Responsive Search
Ad **status** updates the ad-group-ad relationship in place. Creative
changes (headlines, descriptions, final URLs, display paths, pinning)
replace the underlying ad lists and appear as list diffs in `plan`.

Customer and campaign conversion goals are created by Google Ads. Agoraform
adopts or updates `biddable` and never attempts unsupported create or delete
operations.

## v0.3 Google Ads conversion measurement

The primary v0.3 example manages a website `Trial Started` conversion in Google
Ads:

- `googleads.conversion_action.trial_started` as a `SIGNUP` website conversion;
- `googleads.customer_conversion_goal.signup` so `SIGNUP` / `WEBSITE` is
  biddable as an account-default optimization goal;
- a logical `$ref` so the conversion action exists before goal reconciliation.

Agoraform manages Google Ads configuration only. Website tags, Google Tag
Manager, and application event emission stay outside the provider. After apply,
use the conversion ID and conversion label from Google Ads when configuring
those external tools.

Set Google Ads runtime configuration, then copy the included example. Load
secret values from your normal secret manager; for an interactive Bash session,
`read -s` avoids placing typed secrets in shell command history:

```bash
export GOOGLE_ADS_CLIENT_ID=replace-with-your-oauth-client-id
export GOOGLE_ADS_CUSTOMER_ID=1234567890

read -rsp "Google Ads developer token: " GOOGLE_ADS_DEVELOPER_TOKEN; echo
export GOOGLE_ADS_DEVELOPER_TOKEN
read -rsp "Google Ads OAuth client secret: " GOOGLE_ADS_CLIENT_SECRET; echo
export GOOGLE_ADS_CLIENT_SECRET
read -rsp "Google Ads refresh token: " GOOGLE_ADS_REFRESH_TOKEN; echo
export GOOGLE_ADS_REFRESH_TOKEN

cp examples/googleads-conversion/agoraform.yaml agoraform.yaml
```

Do not substitute literal secret values into those prompt commands. On
automated systems, inject the `GOOGLE_ADS_*` secrets from your secret manager.

Run:

```bash
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Review the first plan before applying. The conversion action is created. The
customer conversion goal is created by Google Ads; Agoraform adopts or updates
it and never attempts unsupported create or delete operations. The final plan
should report `No changes.` when desired configuration, local state, and remote
state are unchanged.

See [the Google Ads conversion example](examples/googleads-conversion/README.md)
for Google Ads verification, conversion identifiers for website tags, and
import of equivalent manually configured conversion measurement.

## v0.2 Matomo conversion tracking

The primary v0.2 example manages a complete `trialStarted` conversion flow:

- a Data Layer variable that reads `userId`;
- a Custom Event trigger for `trialStarted`;
- a Matomo Analytics event tag;
- logical references that force the variable/trigger to exist before the tag;
- declarative publication to a Matomo Tag Manager environment.

Set Matomo runtime configuration, then copy the included example:

```bash
export MATOMO_URL=https://matomo.example.com
export MATOMO_TOKEN_AUTH=replace-with-your-api-token
export MATOMO_SITE_ID=1
export MATOMO_CONTAINER_ID=replace-with-your-container-id

cp examples/matomo-conversion/agoraform.yaml agoraform.yaml
```

Run:

```bash
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Review the first plan before applying. With publication enabled, the plan makes
the potential container publication visible before mutation. `apply` performs
draft resource changes in dependency order and only then creates/publishes a
container version when the converged draft still differs from the published
environment.

The final plan should report `No changes.` when desired configuration, local
state, and remote state are unchanged. Repeated unchanged apply must not create
duplicate container versions.

See [the complete Matomo conversion example](examples/matomo-conversion/README.md)
for Matomo verification and the application-side data-layer event contract.

## Resource references and dependency ordering

Dependencies are expressed with a `$ref` object containing a logical
Agoraform address. Address-only references remain a single-key map:

```yaml
resources:
  - address: matomo.trigger.trial_started
    attributes:
      type: customEvent
      event: trialStarted

  - address: matomo.tag.trial_started
    attributes:
      type: matomoAnalytics
      trigger:
        $ref: matomo.trigger.trial_started
      eventCategory: trial
      eventAction: started
```

An optional `output` selector consumes one declared non-sensitive named
output, including from another provider:

```yaml
conversionId:
  $ref: googleads.conversion_action.trial_started
  output: conversionId
```

Agoraform validates references before remote mutation, rejects missing
references/self-references/cycles, and plans/applies prerequisites first.
Provider-native IDs are resolved at runtime and remain in local state rather
than leaking into configuration.

## Supported Matomo Tag Manager resources

### `matomo.variable`

v0.2.0 supports Data Layer variables. v0.5.0 also supports Matomo
Configuration variables:

```yaml
- address: matomo.variable.user_id
  attributes:
    type: dataLayer
    key: userId
    name: User ID

- address: matomo.variable.config
  attributes:
    type: matomoConfiguration
    name: Matomo Configuration
    matomoUrl: https://matomo.example.com
    siteId: 1
    enableLinkTracking: true
    userId:
      $ref: matomo.variable.user_id
```

### `matomo.trigger`

v0.2.0 supports Custom Event triggers:

```yaml
- address: matomo.trigger.trial_started
  attributes:
    type: customEvent
    event: trialStarted
```

### `matomo.tag`

v0.2.0 supports Matomo Analytics event tags. The fire trigger is a logical
`$ref`; supported event fields can use literals or supported managed-variable
references where documented. Tags may reference a managed Matomo
Configuration variable with `matomoConfiguration: { $ref: matomo.variable.* }`.

`type: googleAdsConversion` uses Matomo Tag Manager's Google Ads conversion
template. `conversionId` and `conversionLabel` may be literals or selected
outputs from a managed `googleads.conversion_action`. Agoraform does not emit
the application event or manage Google Tag (`gtag.js`) in the container.

See the [Matomo provider reference](providers/matomo/README.md) for the complete
supported schemas.

## Import existing resources

`agoraform import` binds a supported existing remote resource to its logical
Agoraform address, records the remote identity in `agoraform.state.json`, and
prints canonical YAML. It does not mutate the remote platform or edit your
manifest.

```bash
agoraform import matomo.variable.user_id VARIABLE_ID
agoraform import matomo.variable.config VARIABLE_ID
agoraform import matomo.trigger.trial_started TRIGGER_ID
agoraform import matomo.tag.trial_started TAG_ID
agoraform import googleads.conversion_action.trial_started 123456789
agoraform import googleads.customer_conversion_goal.signup SIGNUP~WEBSITE
agoraform import googleads.campaign_budget.brand 123456789
agoraform import googleads.campaign.brand 987654321
agoraform import googleads.ad_group.brand 555666777
agoraform import googleads.keyword.brand_exact 555666777~888999000
agoraform import googleads.responsive_search_ad.brand 555666777~888999000
agoraform import googleads.campaign_location.united_states 987654321~888999000
agoraform import googleads.campaign_language.english 987654321~888999001
agoraform import googleads.campaign_negative_keyword.jobs 987654321~888999002
agoraform import googleads.campaign_conversion_goal.trial_signup 987654321~SIGNUP~WEBSITE
```

For a Tag Manager tag, import its dependencies first so Agoraform can
reconstruct logical references. Review the printed YAML, update your manifest
if necessary, and run `agoraform plan`. An equivalent imported configuration
should produce no changes.

Google Ads import accepts supported website conversion actions, supported
`WEBSITE` customer conversion goals, daily Search campaign budgets, Search
campaigns, Search ad groups, Search keywords including negatives,
Responsive Search Ads, campaign location and language criteria, campaign
negative keywords, and campaign conversion goals. Import a campaign budget
before the campaign, the campaign before an ad group, campaign conversion
goal, location, language, or campaign negative keyword, and the ad group
before a keyword or Responsive Search Ad, so Agoraform can reconstruct
logical `$ref`s.
Unsupported conversion types, origins, channel types, Dynamic Search Ads
settings, ad group types, ad types, criterion types, keyword-level URL
or tracking settings, and budget periods fail with actionable diagnostics
instead of producing a lossy manifest.

## Declarative Matomo Tag Manager publication

Agoraform deliberately does not add a provider-specific `publish` command.
Publication is desired state:

```yaml
providers:
  matomo:
    publish: true
    environment: live
```

When publication is required, `plan` shows a provider action such as:

```text
> matomo.container.main: publish -> live [conditional]
```

With `MATOMO_CONTAINER_ID` and no `matomo.container` resource, that action
is addressed as `matomo.container.external`.

`apply` first reconciles all planned draft resources. Only after those
mutations succeed does it recheck the converged draft, create a container
version if needed, and publish it to the configured environment. The recheck
prevents duplicate publication after convergence.

Set `publish: false` or omit the provider publication configuration to manage
Tag Manager draft resources without publishing them.

Before version creation, Agoraform verifies that the credentials can publish
to the configured environment. Unknown environments or insufficient publish
capability fail before the version-creation mutation.

See [Matomo Tag Manager publication](docs/matomo-publishing.md).

## Commands

Default path: `agoraform.yaml`. Pass a directory explicitly (for example, `agoraform plan .`) to merge `*.agoraform.yaml` and `*.agoraform.yml` files.

```bash
agoraform validate [-f path]
agoraform plan [-f path]
agoraform apply [-f path]
agoraform import [-f path] ADDRESS REMOTE-ID
agoraform destroy [-f path]
```

| Command | Purpose |
| --- | --- |
| `validate` | Validate manifest, provider configuration, dependencies, connectivity, and resource schemas |
| `plan` | Read remote state and show all resource/provider actions; never mutate |
| `apply` | Execute the reviewed resource changes and configured provider finalization |
| `import` | Bind an existing remote identity and print configurable YAML; no remote mutation |
| `destroy` | Tear down managed resources present in the manifest and bound in state; requires confirmation or `--auto-approve` |

### Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success; for `plan`, no changes |
| `1` | Runtime/validation/provider failure; `destroy` also exits `1` when provider-owned or unsupported remnants remain after supported teardown |
| `2` | `plan` succeeded and changes are present |
| `3` | Invalid CLI usage |

## Current development limitations

- Google Ads campaign support is Search only. Performance Max, Display,
  Video, Shopping, App, Dynamic Search Ads, and other campaign families
  are not implemented.
- Agoraform uploads finished files. It does not generate creative,
  enable spend automatically, or apply Google Ads optimization
  recommendations.
- Offline/call/app conversion workflows and conversion-event uploads are
  not implemented.
- Agoraform Google Ads authentication uses developer-token + single-user
  OAuth refresh-token credentials. Service-account, multi-user, and
  interactive OAuth flows are not implemented.
- One Matomo Tag Manager container is selected at a time, either by a
  `matomo.container` resource or by `MATOMO_CONTAINER_ID`.
- Tag Manager support includes `matomo.container` plus the variable, trigger,
  and tag types documented in the Matomo provider, including Matomo Analytics
  and Google Ads conversion tags. Agoraform does not emit application events
  or manage Google Tag (`gtag.js`) in the Matomo container. Agoraform-managed
  containers can be destroyed after their children; containers selected only
  by `MATOMO_CONTAINER_ID` are never deleted.
- There is no provider-specific `agoraform publish` command; publication is
  declarative through normal `plan`/`apply`/`destroy`.
- Rollback, scheduled publication, approval workflows, generalized deployment
  pipelines, and multi-container deployment orchestration are not implemented.
- Remote state, workspaces, locking, and encryption are not implemented.
- `apply` does not delete remote resources. Removing a resource from the
  manifest does not destroy or prune it. Use `agoraform destroy` to tear
  down managed resources that remain in both the manifest and local state.
  Immutable Google Ads identity fields fail planning rather than planning a
  replacement delete. Google Ads destroy uses native `remove` operations;
  customer and campaign conversion goals are provider-owned, remain in
  state, and cause a non-zero destroy result after supported teardown.
- There is no drift command.
- Pre-1.0 releases may intentionally introduce documented breaking changes.

## Documentation

- [Manifest format](docs/manifest.md)
- [Plan engine](docs/plan.md)
- [Apply execution](docs/apply.md)
- [Destroy](docs/destroy.md)
- [Import](docs/import.md)
- [Local provider configuration](docs/local-configuration.md)
- [Google Ads setup](docs/google-ads-setup.md)
- [Matomo Tag Manager publication](docs/matomo-publishing.md)
- [Local state](docs/state.md)
- [Matomo provider](providers/matomo/README.md)
- [Google Ads provider](providers/googleads/README.md)
- [Meta Ads provider](providers/meta/README.md)
- [v0.2 Matomo conversion example](examples/matomo-conversion/README.md)
- [v0.3 Google Ads conversion example](examples/googleads-conversion/README.md)
- [v0.4 Google Ads Search campaign example](examples/googleads-search/README.md)
- [v0.5 Matomo + Google Ads lifecycle example](examples/matomo-googleads/README.md)
- [v0.6 Meta conversion example](examples/meta-conversion/README.md)
- [v0.7 Meta website conversion campaign example](examples/meta-website-campaign/README.md)
- [Release process](docs/release.md)
- [Changelog](CHANGELOG.md)

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for the build, test, branch, and pull
request workflow.

Agoraform is licensed under the [Apache License 2.0](LICENSE).
