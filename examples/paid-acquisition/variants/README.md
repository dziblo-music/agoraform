# Optional substitutions

Start with a fresh copy of the entire paid-acquisition folder for each case.
Keep the original filename at the destination and validate the parent folder.
The files depend on sibling resources and cannot stand alone.

- Replace `googleads.agoraform.yaml` with `variants/googleads-images.agoraform.yaml`
  to attach an ad image, business logo and business name where eligible.
- Replace `meta.agoraform.yaml` with `variants/meta-external.agoraform.yaml`
  to exclude an existing Custom Audience by placeholder ID and use an
  external image hash on the trial creative. Membership and external
  media remain outside the managed graph.
