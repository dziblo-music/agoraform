# Manifest format (`v1alpha1`)

Agoraform configuration is a versioned YAML document containing declarative
provider configuration and desired resources.

```yaml
apiVersion: agoraform.io/v1alpha1
providers:
  matomo:
    publish: true
    environment: live
resources:
  - address: matomo.goal.trial_started
    attributes:
      name: Trial Started
      matchAttribute: event_action
      pattern: trialStarted
```

## Top-level fields

| Field | Required | Description |
| --- | --- | --- |
| `apiVersion` | yes | Must be `agoraform.io/v1alpha1`. |
| `providers` | no | Non-secret provider-specific desired state. |
| `assets` | no | Optional local-file source configuration. |
| `resources` | no | Desired resources. Omitted/empty is valid. A resource is managed unless `lifecycle.ownership` is `external`. |
| `applicationEvents` | no | Provider-neutral instrumentation contracts. See [Application instrumentation contracts](application-events.md). |

Provider credentials, tokens, passwords, and other secrets must never be put
in the manifest. They belong in runtime configuration such as environment
variables.

Provider configuration is intentionally separate from credentials. For
example, these are desired state and belong in Git:

```yaml
providers:
  matomo:
    publish: true
    environment: live
```

These do not:

```text
MATOMO_TOKEN_AUTH
MATOMO_URL
GOOGLE_ADS_DEVELOPER_TOKEN
GOOGLE_ADS_REFRESH_TOKEN
META_ACCESS_TOKEN
META_AD_ACCOUNT_ID
```

See [Matomo Tag Manager publication](matomo-publishing.md) and the
[Google Ads provider](../providers/googleads/README.md), and the
[Meta Ads provider](../providers/meta/README.md).

## Resource addresses

A resource address is three lowercase identifiers separated by dots:

```text
provider.type.name
```

Example:

```text
matomo.goal.trial_started
```

Each segment starts with a letter and may then contain lowercase letters,
digits, or underscores. Duplicate addresses are rejected.

## Resource references

Provider-neutral dependencies use a `$ref` object containing a logical
Agoraform address. Address-only references stay a single-key map:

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
      eventCategory: signup
      eventAction: trialStarted
```

The `$ref` value is always a logical Agoraform address, never a provider-native
ID. Ordinary strings remain provider-owned values even if they happen to look
like an address.

An optional `output` selector consumes one declared non-sensitive named
output from the referenced resource, including across providers:

```yaml
conversionId:
  $ref: googleads.conversion_action.trial_started
  output: conversionId
```

A reference without `output` still resolves to the full runtime binding
(provider-native identity plus computed outputs). A reference with `output`
resolves to that one value. Unknown, sensitive, unavailable, and wrong-kind
outputs fail before the dependent mutation. Arbitrary computed fields are not
automatically selectable.

Agoraform validates references and builds a directed dependency graph. Missing
references, self-references, and cycles fail before remote mutations.
Cross-provider output references create the same kind of dependency edge.
In a configuration directory, `$ref` values may target resources declared in
other `*.agoraform.yaml` files; they are resolved after the files are merged.

At apply time, logical references are resolved in dependency order. Those
provider-native values are not written back into the manifest.

## External resources

A resource can name an existing object without Agoraform taking lifecycle
ownership. Set `lifecycle.ownership: external` and `lifecycle.id` to the
provider-native identity. Managed resources use normal `$ref` values. Plan,
apply, and destroy never create, update, or delete that object.

```yaml
resources:
  - address: matomo.container.main
    lifecycle:
      ownership: external
      id: Aa000001
```

External resources cannot declare `attributes`. See
[External resources](external-resources.md) for import, destroy, and
ownership changes.

## Resource attributes

`resources[].attributes` is provider-owned configuration. The core normalizes
YAML types and understands `$ref`; providers validate the actual schema.
Computed/read-only provider fields do not belong in configuration and must not
produce changes merely because provider-native IDs differ.

## Local assets

Agoraform can take already-produced image and video files from a project
directory, validate them, fingerprint them, and make them available to
provider resources during `plan` and `apply`. Creative production — generating,
editing, transcoding, resizing, or optimizing files — stays outside Agoraform.

`assets.root` is optional and resolved relative to the selected manifest
directory, including when you pass `-f`. For a configuration directory, paths
resolve against that directory after the files are merged. When omitted,
`source.file` paths resolve against the manifest directory itself. Agoraform
never uploads every file in that directory; provider resources must name the
file they consume.

```yaml
apiVersion: agoraform.io/v1alpha1
assets:
  root: ./assets

resources:
  - address: fake.widget.hero
    attributes:
      title: Hero
      source:
        file: meta/product-demo.jpg
```

`source.file` is the provider-neutral local source convention. The rest of a
resource schema remains provider-owned. Relative paths are cleaned
deterministically and stored as forward-slash project paths so the same
repository layout is portable across machines. Absolute paths are rejected
because they encode a host-specific location.

`validate` and `plan` fail when a referenced file is missing, unreadable, a
directory, another non-regular file, or escapes the asset root through `..`
or a symlink. Content is
fingerprinted with SHA-256 by streaming the file. Plans show the relative
path and `sha256:…` digest. File bytes never appear in attributes, plan
output, logs, YAML, or state. Each open verifies a temporary copy against
the planned size and digest before a provider can read it. Allow enough
temporary disk space for the file. Closing the stream removes the copy.

Providers receive a resolved local-asset descriptor (relative path, digest,
size, media type, and an `Open` stream) rather than raw bytes in the
attribute map. Unchanged files produce a stable digest; changing the bytes
at the same path is visible to plan even when the path does not change.

See [plan.md](plan.md) and [state.md](state.md).

## Matomo resources

### `matomo.goal`

v0.1.0 introduced Matomo analytics goals. Common attributes:

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Goal name; immutable once local state binds the resource. |
| `matchAttribute` | yes | Goal matching mode such as `event_action`, `url`, or `manually`. |
| `pattern` | unless `manually` | Value to match. |
| `patternType` | no | `contains` (default), `exact`, or `regex`; numeric modes use provider defaults. |

Provider-native goal IDs live in local state, not attributes.

### `matomo.container`

A Tag Manager container can be declared instead of requiring
`MATOMO_CONTAINER_ID`:

```yaml
- address: matomo.container.main
  attributes:
    name: Main Website
    context: web
```

`name` and `context` (`web`, `android`, or `ios`) are required.
`description` is optional. Provider-native container IDs stay in local
state. v0.5.0 allows at most one `matomo.container` resource.

When that resource is present, Tag Manager children must reference it:

```yaml
container:
  $ref: matomo.container.main
```

When it is absent, omit `container` and set `MATOMO_CONTAINER_ID`. Mixing
the two modes is rejected. See the
[Matomo provider reference](../providers/matomo/README.md).

### `matomo.variable`

v0.2.0 supports Tag Manager Data Layer variables. v0.5.0 also supports
Matomo Configuration variables:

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

For `dataLayer`, `type` and `key` are required; `name` is optional and
defaults to `key`. For `matomoConfiguration`, `type`, `name`, `matomoUrl`,
and `siteId` are required; `enableLinkTracking` is an optional boolean and
`userId` is an optional `$ref` to a managed `dataLayer` variable. Agoraform
configures Tag Manager to consume that data-layer value as Matomo User ID.
The application still pushes a stable non-sensitive internal identifier; do
not put email addresses or other PII in the manifest.

### `matomo.trigger`

v0.2.0 supports Custom Event triggers:

```yaml
- address: matomo.trigger.trial_started
  attributes:
    type: customEvent
    event: trialStarted
```

`type` and `event` are required; `name` is optional and defaults to `event`.

### `matomo.tag`

v0.2.0 supports Matomo Analytics event tags. Google Ads conversion tags use
the Matomo Tag Manager `GoogleAdsConversion` template:

```yaml
- address: matomo.tag.trial_started
  attributes:
    type: matomoAnalytics
    trigger:
      $ref: matomo.trigger.trial_started
    eventCategory: signup
    eventAction: trialStarted
    matomoConfiguration:
      $ref: matomo.variable.config

- address: matomo.tag.google_ads_trial_started
  attributes:
    type: googleAdsConversion
    trigger:
      $ref: matomo.trigger.trial_started
    conversionId:
      $ref: googleads.conversion_action.trial_started
      output: conversionId
    conversionLabel:
      $ref: googleads.conversion_action.trial_started
      output: conversionLabel
```

Supported event fields may be literals or, where documented, references to
managed variables. `matomoConfiguration` is an optional `$ref` to a managed
`matomo.variable` of type `matomoConfiguration` and applies to Matomo
Analytics tags. Google Ads conversion tags consume `conversionId` and
`conversionLabel` as literals or as selected outputs from a managed
`googleads.conversion_action`. Agoraform does not emit the application event;
the application still pushes the configured data-layer event. See the
[Matomo provider reference](../providers/matomo/README.md)
for the complete resource-specific schema, template parameter mapping, and
preservation behavior. The
[v0.5 Matomo + Google Ads lifecycle example](../examples/matomo-googleads/README.md)
is a complete managed-container workflow that consumes those outputs.

## Google Ads resources

v0.4.0 Search resources form a dependency graph. Campaigns require a budget;
ad groups, targeting, and campaign conversion goals require a campaign;
keywords and Responsive Search Ads require an ad group:

```text
googleads.conversion_action
googleads.customer_conversion_goal
googleads.campaign_budget
  └── googleads.campaign
        ├── googleads.campaign_conversion_goal
        ├── googleads.campaign_location
        ├── googleads.campaign_language
        ├── googleads.campaign_negative_keyword
        ├── googleads.campaign_asset
        └── googleads.ad_group
              ├── googleads.keyword
              └── googleads.responsive_search_ad
googleads.asset
  └── googleads.campaign_asset
```

New campaigns, ad groups, positive keywords, and Responsive Search Ads
default to `PAUSED`. See the
[complete Google Ads Search campaign example](../examples/googleads-search/README.md).

### `googleads.conversion_action`

Website conversion actions. Common attributes:

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Conversion action name. |
| `category` | yes | Website category such as `SIGNUP` or `PURCHASE`. |
| `value` | no | Default conversion value. |
| `count` | no | `ONE` or `MANY`. |
| `primaryForGoal` | no | Whether the action is primary for its conversion goal. |
| `status` | no | `ENABLED`, `HIDDEN`, or `REMOVED`. |

`type` is always website (`WEBPAGE`) and is computed. Provider-native IDs and
resource names live in local state, not attributes. Optional conversion
windows, currency, and `alwaysUseDefaultValue` are documented in the
[Google Ads provider reference](../providers/googleads/README.md).

```yaml
- address: googleads.conversion_action.trial_started
  attributes:
    name: Trial Started
    category: SIGNUP
    value: 0
    count: ONE
    primaryForGoal: true
```

See the [complete Google Ads conversion example](../examples/googleads-conversion/README.md)
and the [complete Google Ads Search campaign example](../examples/googleads-search/README.md).

### `googleads.customer_conversion_goal`

Account-default website conversion-goal biddability. Google Ads creates
these objects automatically; Agoraform only updates `biddable`.

| Attribute | Required | Description |
| --- | --- | --- |
| `category` | yes | Website category such as `SIGNUP` or `PURCHASE`. |
| `origin` | yes | `WEBSITE`. |
| `biddable` | yes | Whether the goal is an account-default optimization goal. |
| `conversionAction` | no | `$ref` to a managed `googleads.conversion_action` so apply creates that action first. |

```yaml
- address: googleads.customer_conversion_goal.signup
  attributes:
    category: SIGNUP
    origin: WEBSITE
    biddable: true
    conversionAction:
      $ref: googleads.conversion_action.trial_started
```

### `googleads.campaign_budget`

Daily Search campaign budgets. Amounts are declared in account-currency
units and normalized to Google Ads micros for API calls and plan
comparison.

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Budget name used for creation and unmanaged discovery. For dedicated budgets, Google synchronizes the live name with the attached campaign and Agoraform does not treat that synchronization as drift. |
| `amount` | yes | Daily budget in account-currency units. |
| `explicitlyShared` | yes | `false` for a dedicated budget; `true` for a shared budget. A shared budget cannot be changed back to dedicated. |
| `deliveryMethod` | no | `STANDARD` only for the supported Search workflow. `ACCELERATED` is rejected. |

```yaml
- address: googleads.campaign_budget.brand
  attributes:
    name: Brand daily budget
    amount: 50
    deliveryMethod: STANDARD
    explicitlyShared: false
```

Search campaigns reference the budget by logical address:

```yaml
- address: googleads.campaign.brand
  attributes:
    name: Brand
    budget:
      $ref: googleads.campaign_budget.brand
    bidding:
      strategy: MANUAL_CPC
```

Provider-native IDs, resource names, micros, period, and type are
computed. Updates use sparse field masks so unchanged sharing fields and
Google-managed dedicated-budget names are not resent. Converting a dedicated
budget to shared includes its name in the same mutation, as required by Google
Ads. See the [Google Ads provider reference](../providers/googleads/README.md).

### `googleads.campaign`

Search campaigns. The advertising channel is `SEARCH`. New campaigns default
to `PAUSED`. Campaigns must reference a `googleads.campaign_budget`.
Dynamic Search Ads settings are out of scope.

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Campaign name. |
| `budget` | yes | `$ref` to a `googleads.campaign_budget`. |
| `bidding` | yes | Search bidding strategy such as `MANUAL_CPC` or `MAXIMIZE_CONVERSIONS`. |
| `status` | no | `PAUSED` (default) or `ENABLED`. |
| `network` | no | Search network / partner flags. |
| `startDate` / `endDate` | no | `YYYY-MM-DD`. |
| `trackingUrlTemplate` / `finalUrlSuffix` | no | Optional URL tracking fields. |
| `locationTargeting` | no | Presence vs interest geotargeting: `positive` is `PRESENCE`, `PRESENCE_OR_INTEREST`, or `SEARCH_INTEREST`; `negative` is `PRESENCE` or `PRESENCE_OR_INTEREST`. |

```yaml
- address: googleads.campaign.brand
  attributes:
    name: Brand
    status: PAUSED
    budget:
      $ref: googleads.campaign_budget.brand
    bidding:
      strategy: MANUAL_CPC
```

Unsupported channel types fail validation before mutation. Ads, keywords,
and location/language criteria are separate resources. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.ad_group`

Search standard ad groups. The type is `SEARCH_STANDARD`. New ad groups
default to `PAUSED`. Ad groups must reference a `googleads.campaign`.

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Ad group name. Unique within the campaign. |
| `campaign` | yes | `$ref` to a `googleads.campaign`. |
| `status` | no | `PAUSED` (default) or `ENABLED`. |
| `type` | no | Must be `SEARCH_STANDARD` when set. |
| `cpcBid` | no | Max CPC bid in account-currency units. |

```yaml
- address: googleads.ad_group.brand
  attributes:
    name: Brand
    status: PAUSED
    campaign:
      $ref: googleads.campaign.brand
    type: SEARCH_STANDARD
    cpcBid: 1.5
```

Unsupported types fail validation before mutation. Targeting and ads
remain separate resources. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.keyword`

Search ad-group keyword criteria, including negative keywords. Keywords
must reference a `googleads.ad_group`. Match types are `EXACT`,
`PHRASE`, and `BROAD`. Keyword text is normalized to lowercase without
changing user intent. Text, match type, negative, and ad group are
immutable after create.

| Attribute | Required | Description |
| --- | --- | --- |
| `adGroup` | yes | `$ref` to a `googleads.ad_group`. |
| `text` | yes | Keyword text without match-type punctuation. |
| `matchType` | yes | `EXACT`, `PHRASE`, or `BROAD`. |
| `negative` | no | `true` for a negative keyword. Defaults to `false`. |
| `status` | no | Positive keywords default to `PAUSED` and may use `PAUSED` or `ENABLED`. Negative keywords default to `ENABLED`; their status is immutable after creation. |
| `cpcBid` | no | Optional max CPC bid override in account-currency units. Not allowed on negative keywords. |

```yaml
- address: googleads.keyword.brand_exact
  attributes:
    adGroup:
      $ref: googleads.ad_group.brand
    text: brand
    matchType: EXACT
    status: PAUSED
    cpcBid: 1.5
- address: googleads.keyword.competitor_neg
  attributes:
    adGroup:
      $ref: googleads.ad_group.brand
    text: competitor
    matchType: PHRASE
    negative: true
```

New negative keywords are created `ENABLED` when `status` is omitted. Creating
a new negative keyword as `PAUSED` is rejected because Google Ads does not
allow negative ad-group criteria to be updated later. For an existing negative
keyword, a requested status change fails during planning before any mutation.
Positive keyword status remains mutable.

Campaign-level negative keywords use `googleads.campaign_negative_keyword`.
Keyword Planner, audience or DSA criteria, and keyword-level URL or
tracking overrides are out of scope. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.responsive_search_ad`

Responsive Search Ads attached to a Search ad group. Ads must reference
a `googleads.ad_group`. Agoraform manages serving copy, URLs, optional
display paths, optional pinning, and status. It does not generate
headlines or descriptions. Creative changes replace the underlying ad
lists; status updates the ad-group-ad relationship.

| Attribute | Required | Description |
| --- | --- | --- |
| `adGroup` | yes | `$ref` to a `googleads.ad_group`. |
| `finalUrls` | yes | One or more absolute `http` or `https` landing-page URLs. |
| `headlines` | yes | 3–15 headlines as strings or `{text, pin}` objects. |
| `descriptions` | yes | 2–4 descriptions as strings or `{text, pin}` objects. |
| `path1` | no | Optional display-path segment. Requires no `/`. |
| `path2` | no | Optional second path segment. Requires `path1`. |
| `status` | no | `PAUSED` (default) or `ENABLED`. |

```yaml
- address: googleads.responsive_search_ad.brand
  attributes:
    adGroup:
      $ref: googleads.ad_group.brand
    status: PAUSED
    finalUrls:
      - https://example.com/
    path1: shoes
    headlines:
      - text: Buy shoes online
        pin: HEADLINE_1
      - Free shipping today
      - Shop the collection
    descriptions:
      - Find shoes that fit your style.
      - Free returns on every order.
```

Dynamic Search Ads, Display, video, and Performance Max ads are out of
scope. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.campaign_location`

Search campaign location criteria, including excluded locations. Locations
must reference a `googleads.campaign`. Prefer canonical names or country
codes; Agoraform resolves them to Google Ads geo target constants and
fails when a name is missing or ambiguous. Campaign, location, and
negative are immutable after create.

| Attribute | Required | Description |
| --- | --- | --- |
| `campaign` | yes | `$ref` to a `googleads.campaign`. |
| `location` | yes | Canonical name, ISO country code, or `geoTargetConstants/{id}`. |
| `negative` | no | `true` to exclude the location. Defaults to `false`. |

```yaml
- address: googleads.campaign_location.united_states
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    location: United States
- address: googleads.campaign_location.exclude_canada
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    location: Canada
    negative: true
```

Radius/proximity targeting and audience segments are out of scope.
Presence vs interest behavior is `locationTargeting` on
`googleads.campaign`. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.campaign_language`

Search campaign language criteria. Languages must reference a
`googleads.campaign`. Prefer ISO codes such as `en`. Campaign and
language are immutable after create.

| Attribute | Required | Description |
| --- | --- | --- |
| `campaign` | yes | `$ref` to a `googleads.campaign`. |
| `language` | yes | ISO code, language name, or `languageConstants/{id}`. |

```yaml
- address: googleads.campaign_language.english
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    language: en
```

See the [Google Ads provider reference](../providers/googleads/README.md).

### `googleads.campaign_negative_keyword`

Campaign-level negative keyword criteria. Campaign negatives must
reference a `googleads.campaign`. Match types are `EXACT`, `PHRASE`, and
`BROAD`. Keyword text is normalized to lowercase without changing user
intent. Campaign, text, and match type are immutable after create.
`negative` is implied and must be omitted.

| Attribute | Required | Description |
| --- | --- | --- |
| `campaign` | yes | `$ref` to a `googleads.campaign`. |
| `text` | yes | Keyword text without match-type punctuation. |
| `matchType` | yes | `EXACT`, `PHRASE`, or `BROAD`. |

```yaml
- address: googleads.campaign_negative_keyword.jobs
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    text: jobs
    matchType: PHRASE
```

Use this resource for shared Search exclusions instead of duplicating
the same negative on every ad group. See the
[Google Ads provider reference](../providers/googleads/README.md).

### `googleads.asset`

Search image uploads, business-name text, sitelinks, and callouts. IMAGE
assets use `source.file` under optional `assets.root`. TEXT assets use
`text`. Sitelinks use `linkText` and `finalUrls`. Callouts use
`calloutText`. Creative production stays outside Agoraform. Image bytes
never enter the manifest, plan, or state.

| Attribute | Required | Description |
| --- | --- | --- |
| `type` | yes | `IMAGE`, `TEXT`, `SITELINK`, or `CALLOUT`. |
| `source.file` | IMAGE create | Project-relative JPEG, PNG, or GIF. |
| `text` | TEXT | Business-name copy (at most 25 characters). |
| `linkText` | SITELINK | Sitelink display text (at most 25 characters). |
| `finalUrls` | SITELINK | Absolute http/https landing-page URLs. |
| `description1` / `description2` | no | Optional paired sitelink description lines. |
| `calloutText` | CALLOUT | Callout display text (at most 25 characters). |
| `name` | no | Optional Google Ads friendly name. |

```yaml
- address: googleads.asset.product_image
  attributes:
    type: IMAGE
    source:
      file: google/product-ui.png
- address: googleads.asset.features_sitelink
  attributes:
    type: SITELINK
    linkText: Features
    finalUrls:
      - https://example.com/features
```

### `googleads.campaign_asset`

Attaches a managed asset to a Search campaign. Search images use
`fieldType: AD_IMAGE`. Business logo and business name use
`BUSINESS_LOGO` and `BUSINESS_NAME`. Sitelinks and callouts use
`SITELINK` and `CALLOUT`.

| Attribute | Required | Description |
| --- | --- | --- |
| `campaign` | yes | `$ref` to a `googleads.campaign`. |
| `asset` | yes | `$ref` to a `googleads.asset`. |
| `fieldType` | yes | `AD_IMAGE`, `BUSINESS_LOGO`, `BUSINESS_NAME`, `SITELINK`, or `CALLOUT`. |
| `status` | no | `ENABLED` (default) or `PAUSED`. |

```yaml
- address: googleads.campaign_asset.product_image
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    asset:
      $ref: googleads.asset.product_image
    fieldType: AD_IMAGE
- address: googleads.campaign_asset.features_sitelink
  attributes:
    campaign:
      $ref: googleads.campaign.brand
    asset:
      $ref: googleads.asset.features_sitelink
    fieldType: SITELINK
```

See the [Google Ads provider reference](../providers/googleads/README.md).

### `googleads.campaign_conversion_goal`

Campaign-level website conversion-goal biddability. Google Ads creates
these objects automatically; Agoraform only updates `biddable`.

| Attribute | Required | Description |
| --- | --- | --- |
| `campaign` | yes | `$ref` to a managed `googleads.campaign`. |
| `category` | yes | Website category such as `SIGNUP` or `PURCHASE`. |
| `origin` | yes | `WEBSITE`. |
| `biddable` | yes | Whether the goal is a campaign-level optimization goal. |
| `conversionAction` | no | `$ref` to a managed `googleads.conversion_action` so apply creates that action first. |

```yaml
- address: googleads.campaign_conversion_goal.trial_signup
  attributes:
    campaign:
      $ref: googleads.campaign.search_acquisition
    category: SIGNUP
    origin: WEBSITE
    biddable: true
    conversionAction:
      $ref: googleads.conversion_action.trial_started
```

See the [complete Google Ads Search campaign example](../examples/googleads-search/README.md).

## Meta Ads resources

v0.6.0 supports one complete Meta website-conversion campaign graph.
Declare the provider with an empty configuration block:

```yaml
providers:
  meta: {}
```

The provider block accepts no fields. `META_ACCESS_TOKEN` and
`META_AD_ACCOUNT_ID` are runtime settings and must not be placed in YAML.

The supported resources form this graph:

```text
meta.ad
├── meta.ad_set
│   ├── meta.campaign
│   ├── meta.custom_conversion
│   │   └── meta.pixel
│   └── meta.pixel
└── meta.ad_creative
    ├── meta.image
    └── meta.video
```

Managed relationships use logical `$ref` values. Provider-native IDs for
managed pixels, conversions, campaigns, ad sets, creatives, ads, images, and
videos are kept in local state. External Page and Instagram identifiers remain
literal attributes because Agoraform does not manage those objects. Creatives
may also keep external `imageHash` / `videoId` values when media is not
managed locally.

New campaigns, ad sets, and ads default to `PAUSED`. Setting all three to
`ACTIVE` is an explicit manifest change that appears in `plan`. Agoraform does
not install browser Pixel code, send Conversions API events, or generate
creative assets. Finished local image and video files can be uploaded through
`meta.image` and `meta.video`.

Meta money attributes — `dailyBudget`, `lifetimeBudget`, and `bidAmount` — are
declared in ad account currency units with at most two decimal places, so `20`
in a USD account means USD 20.00. Agoraform reads the ad account's currency and
converts to the unit Meta's API expects; currencies without a minor unit, such
as JPY, therefore reject fractional amounts.

See the
[complete Meta website conversion campaign example](../examples/meta-website-campaign/README.md)
and [Meta provider reference](../providers/meta/README.md).

### `meta.pixel`

Declares an existing Pixel/Dataset event source by name:

```yaml
- address: meta.pixel.website
  attributes:
    name: Website
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Exact Pixel/Dataset name used for unique adoption. |

Agoraform does not create, rename, or delete Pixels/Datasets. Import binds a
specific numeric ID; otherwise apply adopts exactly one account event source
whose name matches. The provider-owned object remains bound after destroy.

### `meta.custom_conversion`

Website Custom Conversions reference a managed Pixel/Dataset:

```yaml
- address: meta.custom_conversion.trial_started
  attributes:
    name: Trial Started
    eventType: START_TRIAL
    pixel:
      $ref: meta.pixel.website
    rule:
      and:
        - event:
            eq: StartTrial
    defaultValue: 0
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Custom Conversion name. |
| `pixel` | yes | `$ref` to a managed `meta.pixel`. |
| `rule` | yes | Meta rule object, such as an event or URL condition. |
| `eventType` | yes | Meta `custom_event_type`, such as `START_TRIAL`, `PURCHASE`, or `LEAD`. |
| `defaultValue` | no | Non-negative default conversion value. |

`pixel`, `rule`, and `eventType` are immutable after creation. `name` and
`defaultValue` can be updated. Browser and server event delivery remain
external to Agoraform.

### `meta.campaign`

Meta campaigns use current Outcome-Driven Ad Experiences (ODAX) objectives:

```yaml
- address: meta.campaign.website_acquisition
  attributes:
    name: Website Acquisition
    objective: OUTCOME_SALES
    status: PAUSED
    specialAdCategories: []
    buyingType: AUCTION
    adSetBudgetSharingEnabled: false
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Campaign name. |
| `objective` | yes | Supported `OUTCOME_*` objective. |
| `specialAdCategories` | yes | Applicable categories, or an empty list when none apply. |
| `status` | no | `PAUSED` (default) or `ACTIVE`. |
| `buyingType` | no | `AUCTION` (default and only supported value). |
| `dailyBudget` / `lifetimeBudget` | no | Mutually exclusive positive amounts in account-currency units. For USD, `50` means USD 50.00. Omit both for ad-set budget ownership. |
| `bidStrategy` | no | Campaign bid strategy; valid only with a campaign-level budget. |
| `adSetBudgetSharingEnabled` | no | Ad-set budget-sharing flag; defaults to `false` and cannot be true with a campaign-level budget. |

Objective, buying type, and budget ownership/type cannot change in place.
Declare a new logical resource when one of those immutable fields must change.

### `meta.ad_set`

Ad sets connect the campaign to its budget, targeting, placement, and website
conversion configuration:

```yaml
- address: meta.ad_set.instagram_trial
  attributes:
    name: Instagram Trial Acquisition
    status: PAUSED
    campaign:
      $ref: meta.campaign.website_acquisition
    dailyBudget: 50
    billingEvent: IMPRESSIONS
    optimizationGoal: OFFSITE_CONVERSIONS
    bidStrategy: LOWEST_COST_WITHOUT_CAP
    destinationType: WEBSITE
    pixel:
      $ref: meta.pixel.website
    customConversion:
      $ref: meta.custom_conversion.trial_started
    targeting:
      countries: [US]
      publisherPlatforms: [INSTAGRAM]
      instagramPositions: [FEED, STORIES, REELS]
      interests:
        - id: "6003139266461"
          name: Music production
      excludedCustomAudiences:
        - id: "111000222333444"
          name: Existing customers
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Ad-set name. |
| `campaign` | yes | `$ref` to a managed `meta.campaign`. |
| `optimizationGoal` | yes | `OFFSITE_CONVERSIONS` or `LINK_CLICKS`. |
| `destinationType` | yes | `WEBSITE`. |
| `targeting` | yes | Typed targeting object with at least one country or region. |
| `status` | no | `PAUSED` (default) or `ACTIVE`. |
| `dailyBudget` / `lifetimeBudget` | conditional | Exactly one is required when the campaign has no campaign-level budget; values are account-currency units. |
| `startTime` / `endTime` | conditional | RFC3339 timestamps; both are required with `lifetimeBudget`. |
| `billingEvent` | no | `IMPRESSIONS` (default and only supported value). |
| `bidStrategy` / `bidAmount` | no | Defaults to `LOWEST_COST_WITHOUT_CAP`; capped strategies require `bidAmount`, also in account-currency units. |
| `pixel` / `customConversion` | conditional | Required `$ref` values for `OFFSITE_CONVERSIONS`; forbidden for `LINK_CLICKS`. |

Targeting supports countries, Meta region IDs, ages 18–65, genders, Meta
locale IDs, Instagram placements, mobile/desktop device platforms, existing
Custom Audience inclusion/exclusion references, and a single OR-group of
detailed-targeting interest IDs. Optional `name` values are display metadata
only; stable numeric IDs are the identity. Name-only audience matching is
rejected. Arbitrary targeting JSON, lookalike generation, and additional
publishers are rejected. Agoraform never stores audience membership or PII,
and destroying an ad set does not delete referenced Custom Audiences. For
website conversions, the custom conversion and ad set must reference the same
pixel, and the campaign objective must be `OUTCOME_SALES`.

### `meta.image`

Uploads a finished local image and exposes the Meta image hash:

```yaml
assets:
  root: ./assets

resources:
  - address: meta.image.instagram_trial_hero
    attributes:
      source:
        file: hero.jpg
```

| Attribute | Required | Description |
| --- | --- | --- |
| `source.file` | create | Project-relative JPEG, PNG, or GIF under `assets.root` (or the manifest directory). At most 30 MB. |

The declared output is `imageHash`. Content is immutable after upload.
Import binds an existing hash and does not invent a local filename.

### `meta.video`

Uploads a finished local video, waits until Meta reports it ready, and
exposes the numeric video id:

```yaml
- address: meta.video.product_demo
  attributes:
    source:
      file: meta/product-demo.mp4
```

| Attribute | Required | Description |
| --- | --- | --- |
| `source.file` | create | Project-relative MP4 or MOV. At most 4 GB. |

The declared output is `videoId`, and only after `status.video_status` is
`ready`. Changed bytes fail planning instead of silently re-uploading.

### `meta.ad_creative`

Ad creatives use either an existing Meta media identifier or a `$ref` to a
managed `meta.image` / `meta.video`:

```yaml
- address: meta.ad_creative.instagram_trial
  attributes:
    name: Instagram Trial Creative
    pageId: "123456789012345"
    instagramUserId: "234567890123456"
    destinationUrl: https://example.com/trial
    primaryText: Start organizing your catalog today.
    headline: Start Your Free Trial
    callToAction: LEARN_MORE
    image:
      $ref: meta.image.instagram_trial_hero
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Creative name. Meta may append a generated `YYYY-MM-DD-<32 hex>` suffix after create. Agoraform keeps that remote name on read and import, and treats it as equal to this configured name when planning. |
| `pageId` | yes | Literal numeric ID of an externally administered Facebook Page. |
| `instagramUserId` | no | Literal numeric ID of an externally administered Instagram account. |
| `destinationUrl` | yes | Absolute HTTP(S) landing-page URL. |
| `primaryText` | yes | Main ad copy. |
| `headline` | yes | Creative headline. |
| `description` | no | Optional description. |
| `callToAction` | yes | `GET_STARTED`, `LEARN_MORE`, or `SIGN_UP`. |
| `imageHash` / `image` / `videoId` / `video` | yes | Exactly one media source: an external Meta identifier or a `$ref` to `meta.image` / `meta.video`. |
| `thumbnail` / `thumbnailImageHash` | no | Video creatives only, at most one: a `$ref` to a `meta.image` or an external Meta image hash used as the video thumbnail. Without either, Meta's preferred generated thumbnail is used. |
| `urlTags` | no | Query-string parameters without a leading `?`. |

A video creative with a chosen thumbnail:

```yaml
- address: meta.image.product_demo_thumbnail
  attributes:
    source:
      file: product-demo-thumbnail.jpg

- address: meta.ad_creative.instagram_video
  attributes:
    name: Instagram Trial Video
    pageId: "123456789012345"
    destinationUrl: https://example.com/trial
    primaryText: Start organizing your catalog today.
    headline: Start Your Free Trial
    callToAction: LEARN_MORE
    video:
      $ref: meta.video.product_demo
    thumbnail:
      $ref: meta.image.product_demo_thumbnail
```

The thumbnail a creative was created with is recorded in
`agoraform.state.json`, and plans compare against that record, not against
what Meta returns.

Only `name` is mutable. To change identity, copy, destination, CTA, media,
video thumbnail, or URL tags, declare a new creative and update the ad's `creative` reference.
A genuine rename still plans an update. Meta's generated suffix does not.

### `meta.ad`

An ad binds one managed ad set to one managed creative:

```yaml
- address: meta.ad.instagram_trial
  attributes:
    name: Instagram Trial Ad
    adSet:
      $ref: meta.ad_set.instagram_trial
    creative:
      $ref: meta.ad_creative.instagram_trial
    status: PAUSED
```

| Attribute | Required | Description |
| --- | --- | --- |
| `name` | yes | Ad name. |
| `adSet` | yes | `$ref` to a managed `meta.ad_set`. |
| `creative` | yes | `$ref` to a managed `meta.ad_creative`. |
| `status` | no | `PAUSED` (default) or `ACTIVE`. |

`name`, `status`, and `creative` can be updated. The parent `adSet` is
immutable after creation.

## Matomo provider desired state

v0.2.0 recognizes:

```yaml
providers:
  matomo:
    publish: true
    environment: live
```

| Field | Required | Description |
| --- | --- | --- |
| `publish` | no | Boolean; default `false`. When true, converge the configured Tag Manager container into the target environment through normal `plan`/`apply`. |
| `environment` | no | Tag Manager environment; default `live`. |

Unknown provider configuration fields are rejected.

## Multi-file configuration

A large campaign can be split across YAML files while remaining one logical
configuration, one dependency graph, and one local state file.

```bash
agoraform validate .
agoraform plan path/to/campaign/
agoraform apply -f path/to/campaign/
agoraform destroy path/to/campaign/
```

When the path is a directory, Agoraform discovers only:

- `*.agoraform.yaml`
- `*.agoraform.yml`

Discovery is not recursive. Neighboring files such as `agoraform.yaml`,
`README.md`, and nested subdirectories are ignored. Passing an explicit file
still loads that document only and does not pull in siblings.

Recommended layout:

```text
campaign/
├── providers.agoraform.yaml
├── matomo.agoraform.yaml
├── google-ads.agoraform.yaml
└── meta-ads.agoraform.yaml
```

Each file is a complete v1alpha1 document (`apiVersion` is required). After
every file is parsed, Agoraform merges providers, `assets`,
`applicationEvents`, and resources, then resolves `$ref` values. A resource
in `meta-ads.agoraform.yaml` may reference a resource declared in another
file with the same `$ref` syntax used in a single file.

Merge rules:

- `apiVersion` values must be compatible. Unsupported versions fail with the
  source filename.
- Duplicate resource addresses fail and name both source files.
- Duplicate `applicationEvents` names fail and name both source files.
- The same provider may appear in more than one file only when the
  declarations are identical. Conflicting provider fields fail and name both
  source files.
- `assets.root` may be declared once, or identically in more than one file.
  Conflicting roots fail.
- File names and lexical file order have no effect on dependency order or
  apply/destroy execution. Resources still run prerequisite-first.

State for a directory is `agoraform.state.json` inside that directory, not
one state file per YAML document. `.agoraform.env` is loaded from the same
directory.

The default path remains the single file `agoraform.yaml`. Directory mode
does not implicitly replace that default. See the
[multi-file example](../examples/multi-file/README.md).

## Validation

```bash
agoraform validate
agoraform validate -f path/to/manifest.yaml
agoraform validate path/to/manifest.yaml
agoraform validate .
agoraform validate path/to/campaign/
```

A file path loads that document only. A directory path merges every
`*.agoraform.yaml` and `*.agoraform.yml` file in that directory into one
logical configuration. The default path remains `agoraform.yaml`.

Validation covers:

- YAML and `apiVersion`;
- provider names and provider-specific configuration;
- resource address syntax and duplicates;
- `$ref` validity and dependency cycles;
- registered provider/resource support;
- provider connectivity;
- provider-specific resource fields.

Matomo runtime connection settings come from `MATOMO_URL`,
`MATOMO_TOKEN_AUTH`, and `MATOMO_SITE_ID`. Tag Manager resources and
publication also require either a `matomo.container` resource or
`MATOMO_CONTAINER_ID`. Google Ads connection settings come
from `GOOGLE_ADS_DEVELOPER_TOKEN`, `GOOGLE_ADS_CLIENT_ID`,
`GOOGLE_ADS_CLIENT_SECRET`, `GOOGLE_ADS_REFRESH_TOKEN`, and
`GOOGLE_ADS_CUSTOMER_ID`. Meta connection settings come from
`META_ACCESS_TOKEN` and `META_AD_ACCOUNT_ID`; Meta provider configuration in
the manifest is an empty `meta: {}` block because both values are runtime
settings.

See [plan.md](plan.md), [apply.md](apply.md), [import.md](import.md), and
[state.md](state.md).
