# A 30-day trial acquisition campaign

One conversion objective connects Search and Instagram to trial starts.
The April 2030 example uses a daily Search budget of 50 and an Instagram
lifetime budget of 300 in the respective account currencies. All serving
resources start explicitly PAUSED. Matomo publication targets the site's
live container environment, so even a paused campaign can change tracking.

## Check locally

From the repository root, run the following with Go dependencies installed.

```sh
go test ./examples -run 'TestManifestsRemainValid|TestPaid' -count=1
```

These tests use fake provider settings and assemble the base and both
[variants](variants/README.md) in isolation. They check references, local
assets, placements and explicit pauses without contacting ad platforms.
The CLI tests stub connection checks and block HTTP requests. A standalone
CLI invocation checks provider connectivity and belongs in the authorized
lifecycle below.
Never use fixture identities for provider operations. See the
[guarded copy workflow](../../docs/release.md#v070-example-verification)
for offline checks against substituted inputs.

The two 1200-square PNGs and four-second silent H.264 MP4 in `assets/`
are generated CC0 placeholders. Replace them with finished, rights-cleared
media for a separately reviewed deployment. Agoraform uploads files and
wires creatives. It does no editing, resizing, transcoding or copywriting.

## Event contract

Install the container and Google tag separately. Push an opaque, stable
internal `userId` to Matomo's data layer before authenticated tracking.
Never send names or emails. Push an `event` for each completed milestone.

| Event | Meaning |
| --- | --- |
| signupStarted | Registration began |
| trialStarted | Trial provisioned. Include a unique, non-sensitive trialId for Google conversion deduplication |
| activated | First project completed |
| subscriptionStarted | First paid subscription began |

The initial page and History API changes have native pageview triggers.
Avoid sending duplicate route events. The application separately supplies
Meta's StartTrial event via its own Pixel or CAPI integration. Agoraform
configures measurement, goals, tags and publication. It does not install
application code or deliver events.

## Provider lifecycle (requires separate authorization)

Keep each adapted project, local configuration and state outside Git.
Use isolated test accounts incapable of delivery. Check account ownership,
budgets, dates, test Page and Instagram linkage, site and destination before
any provider operations. Never use production for verification.

1. From that private directory, run `agoraform validate .` then
   `agoraform plan .`. Review targeting, attribution, account-wide goal
   settings and every status. Stop on any unexpected or unpaused change.
2. With approval, run `agoraform apply .`. It recomputes the plan.
   Verify PAUSED directly on both platforms and check Matomo publication.
3. Require zero changes from `agoraform plan .`. A second unchanged apply
   should create no objects, uploads or publications. These are release
   checks awaiting verification.

For [adoption](../../docs/import.md), import the Google conversion action
before both goal settings and the Matomo conversion tag. Import the budget
before the campaign, then criteria, groups, keywords and ads. Bind assets
before campaign links. Import the Matomo container before variables and
triggers, User ID before configuration, then tags. Site goals are independent.
Check that the conversion ID and label resolve uniquely to the action's
outputs. For Meta, bind pixel before conversion, campaign and conversion
before ad set, media before creatives, then ads. Verify reconstructed refs
and local file mappings before accepting a plan. Imports preserve statuses.

After partial failure preserve state, compare remote objects to bindings,
adopt any successful but unbound creates, correct the cause and re-plan
before retrying. Review [destroy](../../docs/destroy.md) before running
`agoraform destroy .`. Reverse dependency teardown includes the managed
container and video. Google conversion goals, Meta pixel and uploaded
images remain provider-owned. External audiences, external media, Page
and Instagram identities stay untouched. Check retained bindings and
partial failures even after a nonzero exit. Removing YAML does no cleanup.

## Serving is a separate decision

Only for an independently approved launch, review dates, currency, limits,
copy, targeting, placements, keywords, tracking and eligibility. Change
Google campaign, ad groups, positive keywords and responsive search ads
to `status: ENABLED` and Meta campaign, ad set and ads to `status: ACTIVE`.
Review the new plan before applying. Never make these edits in verification.

Account setup, billing, OAuth, Page and Instagram administration, audience
membership and sync remain external. Operators handle monitoring, search
term review, reporting, budget changes, creative analysis and optimization.
