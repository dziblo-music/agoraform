# Releasing Agoraform

Agoraform versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).

| Place | Form | Example |
| --- | --- | --- |
| SemVer identifier | `MAJOR.MINOR.PATCH` with optional pre-release/build metadata | `0.7.0`, `0.7.0-rc.1` |
| Git tag | `v` + SemVer identifier (Go module convention) | `v0.7.0` |
| `agoraform --version` | SemVer identifier, no `v` prefix | `0.7.0` |
| Untagged local/CI builds | pre-release of `0.0.0` | `0.0.0-dev` |

Until 1.0.0, a MINOR bump in the `0.x` series may include breaking CLI or
manifest changes. Those changes must still be intentional and documented in
[CHANGELOG.md](../CHANGELOG.md).

Do not hard-code release numbers in Go source. Release builds inject the
version with `-ldflags`.

## Release toolchain

The release process pins the build and release toolchain:

- Go 1.26.7
- GoReleaser 2.17.1
- GitHub Actions referenced by immutable full commit SHAs, with reviewed action
  versions recorded in comments

Updating one of these pins is a reviewed repository change, not an implicit
part of cutting a release.

## v0.7.0 release scope

The [paid acquisition campaign](../examples/paid-acquisition/README.md)
is the acceptance example for [#112](https://github.com/dziblo-music/agoraform/issues/112)
and [#113](https://github.com/dziblo-music/agoraform/issues/113). It combines
Matomo tracking and publication, Google Search and Instagram delivery.
See the [upgrade guide](v0.7.md) for external Meta media compatibility,
managed image migration and operational limits.

## Platform matrix

- Linux amd64, arm64
- macOS amd64, arm64
- Windows amd64

Windows arm64 is omitted. Archives are `.tar.gz` except Windows (`.zip`). Each
release includes `checksums.txt`.

## Before tagging v0.7.0

Start from an up-to-date `main` after the release-preparation pull request is
merged and required CI is green.

1. Confirm [CHANGELOG.md](../CHANGELOG.md) contains the dated `0.7.0` release
   notes and no release-blocking work remains open.
2. Update local `main` and confirm the intended tag commit is clean and on
   `main`:

   ```bash
   git switch main
   git pull --ff-only
   git status --short
   ```

   `git status --short` must be empty.
3. Run the local release checks with Go 1.26.7 or newer:

   ```bash
   go version
   gofmt -l .
   go test ./...
   go vet ./...
   go build -o agoraform ./cmd/agoraform
   ./agoraform --version
   ```

   `gofmt -l .` must print nothing. An untagged local build is expected to
   print `0.0.0-dev`; tag-version injection is verified by the release workflow.
4. Run the release configuration checks from a clean checkout.

   ```bash
   goreleaser check
   goreleaser release --snapshot --clean
   ```

   Verify all five checksums and archive contents as described below.
   Snapshot versions derive from the latest tag. Check the candidate
   version independently without creating a tag.

   ```bash
   go build -ldflags "-X github.com/dziblo-music/agoraform/internal/cli.Version=0.7.0" -o agoraform ./cmd/agoraform
   test "$(./agoraform --version)" = "0.7.0"
   ```

5. Complete the [example verification](#v070-example-verification) below.
   Check the base and both variants offline. Require separate authorization
   for isolated provider checks and record their results privately.
   Pending provider evidence blocks tagging even when CI passes.
6. Obtain explicit release approval for the verified commit.

## Tagging v0.7.0

Create an annotated tag on the verified `main` commit and push only the tag:

```bash
git tag -a v0.7.0 -m "Agoraform 0.7.0"
git push origin v0.7.0
```

The release workflow listens for `v*`, validates strict SemVer 2.0 syntax,
checks that the tagged commit is reachable from `main`, repeats formatting,
tests, Windows state-test compilation, vet, and version-injection checks, and
then runs pinned GoReleaser 2.17.1.

A successful run creates a **draft** GitHub release. Do not publish the draft
until the manual verification below succeeds. A release binary built from
tag `v0.7.0` must report exactly `0.7.0`.

## Manual verification of the draft release

Use a clean machine or environment that does not rely on a binary from the git
worktree. Apply the provider gate below to every remote check.
Use isolated, separately authorized test targets for all three providers.
Keep adapted manifests and state outside the checkout.

### 1. Verify the artifact and version

1. Download the archive for your OS/architecture plus `checksums.txt` from the
   draft GitHub release.
2. Verify the archive SHA-256 checksum before extracting it.
3. Extract the archive and place `agoraform` (`agoraform.exe` on Windows) on
   `PATH`.
4. Run:

   ```bash
   agoraform --version
   ```

   It must print exactly `0.7.0`, not `v0.7.0` and not `0.0.0-dev`.
5. Compare each archive with the explicit list in [GoReleaser](../.goreleaser.yaml)
   and the executable for that platform. Reject unexpected files. Compare
   `docs/v0.7.md` and all tracked non-Go files under `examples/` byte for
   byte with the tagged checkout. Include the Meta and multi-file examples,
   paid acquisition manifests, both variant files, READMEs and all sample
   media. Run source-based tests from the checkout, since the archives
   omit Go test sources and the copy tool.

### 2. Verify Matomo greenfield lifecycle

Start from a clean working directory with no existing `agoraform.state.json`
and no `MATOMO_CONTAINER_ID`. Copy the shipped managed-container example:

```bash
cp examples/matomo-googleads/agoraform.yaml ./agoraform.yaml
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Verify all of the following against the dedicated non-production Matomo site:

- Agoraform creates a Tag Manager container without a pre-existing
  `MATOMO_CONTAINER_ID`;
- it creates and manages a Matomo Configuration variable;
- it creates the dependent Data Layer variable, trigger, and Google Ads
  conversion tag;
- publication is visible in the plan and executes only when the converged
  draft differs from `live`;
- the post-apply plan reports `No changes.` with exit code `0`;
- repeating unchanged apply does not create a duplicate container version;
- no Matomo token or Google Ads secret appears in terminal output.

Then import equivalent existing resources from a separate clean working
directory with no state binding. Import the Google Ads conversion action
before the Matomo conversion tag. The unchanged imported graph must produce
no mutations and a zero-change plan.

Destroy the managed graph:

```bash
agoraform destroy
```

Confirm children are deleted in reverse dependency order, the managed
container is deleted, and an externally selected container is never part of
this run. Re-copy the [external-container variant](../examples/matomo-googleads/README.md#external-container-variant)
and confirm destroy removes children but protects the container selected by
`MATOMO_CONTAINER_ID`.

### 3. Verify Google Ads lifecycle

Against the same non-production Google Ads setup, confirm that existing
v0.3/v0.4 create/update/no-op/import behavior remains intact. The v0.4 Search
example remains the Search-campaign check:

```bash
cp examples/googleads-search/agoraform.yaml ./agoraform.yaml
agoraform validate
agoraform plan
agoraform apply
agoraform plan
```

Then destroy that graph and verify:

- each supported resource has explicit destroy/remove/provider-owned
  semantics in the destroy plan;
- removable resources reach Google Ads `status=REMOVED`;
- customer and campaign conversion goals receive no delete mutation, remain
  in state, and cause a non-zero destroy result after supported teardown;
- reverse dependency ordering is respected (ads/keywords before ad group,
  campaign criteria before campaign, campaign before budget);
- destroy never enables serving or spend;
- paused, hidden, and enabled objects are removed; already-`REMOVED` objects
  converge idempotently.

Existing Search serving objects must remain `PAUSED` until `status` is
changed on purpose.

### 4. Verify cross-provider conversion tracking

Use the shipped v0.5 example to prove the Matomo + Google Ads workflow:

- `googleads.conversion_action` exposes the documented non-secret
  `conversionId` and `conversionLabel` outputs;
- the Matomo Google Ads conversion tag consumes those outputs through
  `{ $ref, output }`;
- the dependency graph spans providers deterministically (conversion action
  before the Matomo tag);
- apply converges to a zero-change plan;
- import/adoption reconstructs `{ $ref, output }` only on a unique
  bound-output match;
- teardown follows each provider's lifecycle semantics, including the
  provider-owned customer conversion goal remnant.

### 5. Verify destroy/state recovery

Manually exercise at least one partial-destroy failure (for example, revoke
credentials or interrupt after some resources have already reached a terminal
remote state) and verify:

- already-completed resources are removed from state only after a confirmed
  terminal or already-absent result;
- failed and unattempted resources remain in state;
- retry resumes safely from the remaining bindings;
- already-absent/removed resources converge idempotently;
- unsupported and provider-owned identities are not dropped from state.

Removing a resource from the copied manifest and running `plan` or `apply`
must not destroy that remote object. Destroy still requires the resource to
be present in both the manifest and local state.

### 6. Verify the three-provider campaign

Repeat the [provider gate](#provider-gate-pending-separate-authorization)
with the verified binary in an approved isolated environment. Follow the
[example lifecycle](../examples/paid-acquisition/README.md#provider-lifecycle-requires-separate-authorization)
for import order, retained resources and recovery. Confirm the second
plan is empty, unchanged apply creates no duplicates and import leaves
remote objects unchanged. Keep every serving resource paused.

### 7. Publication decision

Keep the draft unpublished until artifact checks and all applicable
lifecycle checks pass, including the three-provider gate and partial
failure recovery. Obtain explicit publication approval. A green snapshot
alone does not establish release readiness.

## Release config checks in CI

Every pull request and push to `main` runs:

```text
gofmt check
go test ./...
Windows state-test compile
go vet ./...
goreleaser check
goreleaser release --snapshot --clean
```

CI verifies SHA-256 checksums and compares the upgrade guide and tracked
non-Go examples with each snapshot archive. Example tests validate provider
schemas and exercise the paid acquisition graph with blocked transports.
They cannot prove live behavior.

## v0.7.0 example verification

The [paid acquisition example](../examples/paid-acquisition/README.md)
has an offline gate and a separate provider gate. A clean offline result
does not establish account eligibility, isolation or convergence.

### Offline copy and comparison

Use a clean checkout at the reviewed commit. Set `VALUES` and `COPY` to
absolute, private paths outside the checkout on the same volume. Use an
existing private parent directory and a new destination for each case.
Set `VARIANT` to `base`, `googleads-images` or `meta-external`.

The values file is one YAML mapping. Synthetic example for the base and
Google image cases follows.

```yaml
matomoUrl: https://analytics.example.test/metrics/
siteId: 9
pageId: '4'
instagramUserId: '5'
```

Only the external Meta case also requires `audienceId` (decimal string)
and `imageHash` (32 hexadecimal characters). No credentials belong in this
file. The Matomo URL must be HTTPS without user info, query or fragment.
It sets the managed configuration variable alongside its numeric site ID.
Google customer and Meta ad account selection are runtime-only. The
provider blocks reject those settings. Keep runtime settings out of the
copy and inject them only for separately authorized provider operations.

From the repository root, run these offline checks for each case.

```sh
go run ./internal/tools/verifyexample -values "$VALUES" -dir "$COPY" -variant "$VARIANT"
go run ./internal/tools/verifyexample -values "$VALUES" -dir "$COPY" -variant "$VARIANT" -check
go test ./examples -count=1 -run '^TestPaidAcquisitionGraph$' -args -paid-dir "$COPY" -paid-variant "$VARIANT"
```

Stop on any failure. The tool reads the committed files at HEAD, swaps
one provider file for a variant, substitutes only the named fields and
prints a redacted field diff. Match the reported commit to the reviewed
one. The comparison rejects any other manifest or media change and
unexpected files. It ignores the regular local state file created by
apply. Start without state and never share state between cases. The graph
test uses a mock registry with blocked HTTP transports. Standalone
`agoraform validate` connects to providers.

### Provider gate (pending separate authorization)

Require founder approval and API evidence for every isolated target before
writes. Verify Google `customer.test_account`, no Meta funding source,
the linked test Page and Instagram identity, ownership of any external
audience and media, and the isolated Matomo endpoint and site matching the
managed configuration. Stop on uncertainty. Never add funding or enable
delivery to complete a check.

Recheck the exact copy and identities before each apply. Review plan
statuses and abort on any serving change other than PAUSED. Apply builds
a fresh plan. Read every serving object back after each apply. Compare the
external audience before and after apply and destroy. Keep raw evidence,
identifiers, paths, state and settings private. Record sanitized results
only after review.

| Required observation | Result |
| --- | --- |
| Matomo publishes and converges | Pending |
| Google Search remains paused and converges | Pending |
| Google image, logo and business name attach where eligible | Pending |
| Meta uploads, creatives and paused ads succeed | Pending |
| External image and audience exclusion round-trip without audience changes | Pending |
| Attribution and cross-provider conversion outputs resolve | Pending |
| Re-plan shows zero changes and second apply duplicates nothing | Pending |
| All serving objects remain PAUSED throughout | Pending |
| Import reconstructs references without remote writes | Pending |
| Partial failure recovery succeeds without duplicate objects | Pending |
| Destroy preserves provider-owned and external objects | Pending |

Record unsupported Google assets only with confirmed ineligibility and a
sanitized reason. A missing mandatory Meta check blocks release pending
a recorded founder decision. Funding, unintended activation, audience
mutation or an unauthorized diff fails verification.
