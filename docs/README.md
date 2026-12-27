# Documentation

User and contributor documentation beyond the root README and CONTRIBUTING
guides lives here.

## Contents

- [v0.7 paid acquisition example](../examples/paid-acquisition/README.md)
- [v0.7 production hardening and upgrade from v0.6](v0.7.md)
- [Manifest format (0.1.0)](manifest.md)
- [Plan engine (0.1.0)](plan.md)
- [Apply execution (0.1.0)](apply.md)
- [Destroy lifecycle](destroy.md)
- [Import (0.1.0)](import.md)
- [External resources](external-resources.md)
- [Local provider configuration](local-configuration.md)
- [Matomo Tag Manager publication (v0.2.0)](matomo-publishing.md)
- [Matomo SPA pageviews](matomo-spa-pageviews.md)
- [Google Ads account and OAuth setup](google-ads-setup.md)
- [Local state (0.1.0)](state.md)
- [Releasing](release.md)
- [Matomo provider](../providers/matomo/README.md)
- [Google Ads provider](../providers/googleads/README.md)
- [Meta Ads provider](../providers/meta/README.md)
- [v0.2 Matomo conversion example](../examples/matomo-conversion/README.md)
- [v0.7 Meta website conversion campaign example](../examples/meta-website-campaign/README.md)
- [v0.6 Meta conversion example](../examples/meta-conversion/README.md)
- [v0.6 Meta campaign example](../examples/meta-campaign/README.md)
- [v0.3 Google Ads conversion example](../examples/googleads-conversion/README.md)
- [v0.4 Google Ads Search campaign example](../examples/googleads-search/README.md)
- [v0.5 Matomo + Google Ads lifecycle example](../examples/matomo-googleads/README.md)

The 0.1.0 product release manages `matomo.goal` only. v0.2.0 also manages
Tag Manager `matomo.variable`, `matomo.trigger`, and `matomo.tag`, plus
declarative container publication through `plan` and `apply`. v0.5.0 adds
`agoraform destroy` for managed resources in reverse dependency order. The
Matomo provider also manages `matomo.container` so the Tag Manager container
itself can be declared, imported, or destroyed when Agoraform-managed.
`matomo.variable` also supports `type: matomoConfiguration`, including an
optional User ID `$ref` to a managed Data Layer variable. Matomo SPA
pageviews can use native Pageview and History Change triggers; see
[Matomo SPA pageviews](matomo-spa-pageviews.md) for duplicate-route-event
filtering with `historySource`. v0.3.0 adds supported website
`googleads.conversion_action` and `googleads.customer_conversion_goal`
resources plus import/adoption of existing conversion measurement. v0.4.0 adds
the complete Search campaign graph: daily `googleads.campaign_budget`
resources, Search `googleads.campaign` resources, Search
`googleads.ad_group` resources, Search `googleads.keyword` criteria, Search
`googleads.responsive_search_ad` resources, campaign location and language
targeting, and campaign `googleads.campaign_conversion_goal` biddability.
`agoraform destroy` uses Google Ads mutate `remove` for supported resources;
customer and campaign conversion goals remain provider-owned. Removing a
resource from the manifest does not destroy or prune it. See the
[Google Ads setup guide](google-ads-setup.md),
[Google Ads Search campaign example](../examples/googleads-search/README.md),
and [Google Ads conversion example](../examples/googleads-conversion/README.md).
The [v0.5 Matomo + Google Ads lifecycle example](../examples/matomo-googleads/README.md)
demonstrates managed-container greenfield bootstrap, cross-provider
conversion-tag references, import, and destroy.

v0.6.0 introduced the Meta provider, website Pixel/Dataset and Custom
Conversion configuration, and paused-by-default ODAX `meta.campaign`
management, typed ad sets and creatives, and paused-by-default `meta.ad`
serving relationships. See the
[Meta provider reference](../providers/meta/README.md). The
[v0.7 Meta website conversion campaign example](../examples/meta-website-campaign/README.md)
runs that complete graph through validate, plan, apply, import, and destroy
while every serving resource stays paused.

Provider credentials and connection settings can be stored locally in an
optional [`.agoraform.env`](local-configuration.md) file instead of being
exported manually for each shell session. Credentials remain outside manifests,
plan output, and local state. The CLI remains provider-neutral.

Changelog: [CHANGELOG.md](../CHANGELOG.md).

## Local development

See [CONTRIBUTING.md](../CONTRIBUTING.md) for build, test, and pull request
workflow.
