package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/dziblo-music/agoraform/internal/provider"
	"github.com/dziblo-music/agoraform/internal/resource"
	"github.com/dziblo-music/agoraform/providers/meta/client"
)

const (
	adCreativeFields        = "id,account_id,name,status,object_story_spec,url_tags"
	adCreativeStatusDeleted = "DELETED"
	creativeModeImage       = "image"
	creativeModeVideo       = "video"
	// thumbnailFingerprintPrefix marks the identity Fingerprint that records
	// the explicit thumbnail image hash a video creative was created with. An
	// empty Fingerprint means Meta's generated thumbnail (including legacy and
	// imported creatives). Meta's read-back of video thumbnails is never used.
	thumbnailFingerprintPrefix = "thumbnail:"
)

var (
	supportedAdCreativeAttrs = map[string]struct{}{
		AttrName: {}, AttrPageID: {}, AttrInstagramUserID: {}, AttrDestinationURL: {},
		AttrPrimaryText: {}, AttrHeadline: {}, AttrDescription: {}, AttrCallToAction: {},
		AttrImageHash: {}, AttrImageRef: {}, AttrVideoID: {}, AttrVideoRef: {}, AttrURLTags: {},
		AttrThumbnailRef: {}, AttrThumbnailHash: {},
	}
	computedAdCreativeAttrs = map[string]struct{}{
		"id": {}, "adCreativeId": {}, "account_id": {}, "accountId": {}, "status": {},
		"effective_object_story_id": {}, "effectiveObjectStoryId": {},
		"thumbnail_url": {}, "thumbnailUrl": {},
	}
	adCreativeCallToActions = map[string]struct{}{
		"GET_STARTED": {}, "LEARN_MORE": {}, "SIGN_UP": {},
	}
	// metaGeneratedCreativeSuffix is the name suffix Meta appends after create:
	// YYYY-MM-DD-<32 hex characters>.
	metaGeneratedCreativeSuffix = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-([0-9a-fA-F]{32})$`)
)

type adCreative struct {
	ID              string          `json:"id"`
	AccountID       string          `json:"account_id"`
	Name            string          `json:"name"`
	Status          string          `json:"status"`
	ObjectStorySpec json.RawMessage `json:"object_story_spec"`
	URLTags         string          `json:"url_tags"`
}

type normalizedAdCreative struct {
	Name                string
	PageID              string
	InstagramUserID     string
	HasInstagramUserID  bool
	DestinationURL      string
	PrimaryText         string
	Headline            string
	Description         string
	HasDescription      bool
	CallToAction        string
	ImageHash           string
	ManagedImage        resource.Ref // set when image: {$ref: meta.image.*} is declared
	HasManagedImage     bool         // true when image: ref is used instead of imageHash:
	VideoID             string
	ThumbnailURL        string       // create-time Meta-generated thumbnail; not configuration/state
	ManagedVideo        resource.Ref // set when video: {$ref: meta.video.*} is declared
	HasManagedVideo     bool         // true when video: ref is used instead of videoId:
	ThumbnailHash       string       // explicit video thumbnail image hash, once resolved
	ManagedThumbnail    resource.Ref // set when thumbnail: {$ref: meta.image.*} is declared
	HasManagedThumbnail bool         // true when thumbnail: ref is used instead of thumbnailImageHash:
	HasThumbnail        bool         // true when either explicit thumbnail form is declared
	Mode                string
	URLTags             string
	HasURLTags          bool
}

func (p *Provider) validateAdCreative(res resource.Resource) error {
	if err := p.requireAdAccount(); err != nil {
		return fmt.Errorf("resource %s: %w", res.Address, err)
	}
	attrs := res.Attributes
	if attrs == nil {
		attrs = resource.Attributes{}
	}
	for key := range attrs {
		if _, ok := supportedAdCreativeAttrs[key]; ok {
			continue
		}
		if _, computed := computedAdCreativeAttrs[key]; computed {
			return fmt.Errorf("resource %s: %s is computed and cannot be set in configuration", res.Address, key)
		}
		return fmt.Errorf("resource %s: unsupported attribute %q; meta.ad_creative supports %s", res.Address, key, joinSorted(keys(supportedAdCreativeAttrs)))
	}
	if _, err := normalizeAdCreative(res); err != nil {
		return err
	}
	if _, _, err := boundIdentity(res); err != nil {
		return err
	}
	return nil
}

func (p *Provider) readAdCreative(ctx context.Context, res resource.Resource) (resource.RemoteResource, error) {
	if err := p.validateAdCreative(res); err != nil {
		return resource.RemoteResource{}, err
	}
	id, bound, err := boundIdentity(res)
	if err != nil {
		return resource.RemoteResource{}, err
	}
	if !bound {
		return resource.RemoteResource{}, fmt.Errorf("meta: read %s: %w", res.Address, provider.ErrNotFound)
	}
	live, err := p.readAdCreativeByID(ctx, res.Address, id)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: read %s: %w", res.Address, err)
	}
	return withThumbnailFingerprint(live, res.Identity.Fingerprint), nil
}

func (p *Provider) createAdCreative(ctx context.Context, res resource.Resource) (resource.RemoteResource, error) {
	if err := p.validateAdCreative(res); err != nil {
		return resource.RemoteResource{}, err
	}
	if _, bound, err := boundIdentity(res); err != nil {
		return resource.RemoteResource{}, err
	} else if bound {
		return resource.RemoteResource{}, fmt.Errorf("meta: create %s: resource already has persisted identity %q", res.Address, res.Identity.ID)
	}
	normalized, _ := normalizeAdCreative(res)
	if normalized.Mode == creativeModeVideo && !normalized.HasThumbnail {
		thumbnailURL, err := p.videoThumbnailURL(ctx, normalized.VideoID)
		if err != nil {
			return resource.RemoteResource{}, fmt.Errorf("meta: create %s: resolve video thumbnail: %w", res.Address, err)
		}
		normalized.ThumbnailURL = thumbnailURL
	}
	form, err := adCreativeForm(normalized)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: create %s: %w", res.Address, err)
	}
	c, err := p.Client()
	if err != nil {
		return resource.RemoteResource{}, err
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := c.Post(ctx, c.AdAccountID()+"/adcreatives", form, &created); err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: create %s: %w", res.Address, err)
	}
	id, err := normalizeObjectID(created.ID)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: create %s: API returned an invalid id: %w", res.Address, err)
	}
	fingerprint := creativeThumbnailFingerprint(normalized)
	live, err := p.readAdCreativeByID(ctx, res.Address, id)
	if err != nil {
		// Meta accepted the creative. Return its identity, with the thumbnail
		// it was created with, so apply saves it and a retry reads this
		// creative instead of creating a second one.
		accepted := resource.RemoteResource{
			Address:  res.Address,
			Identity: resource.Identity{ID: id, Fingerprint: fingerprint},
			Computed: resource.Attributes{},
		}
		return accepted, fmt.Errorf("meta: create %s succeeded but refreshing ad creative %q failed: %w", res.Address, id, err)
	}
	return withThumbnailFingerprint(live, fingerprint), nil
}

func (p *Provider) updateAdCreative(ctx context.Context, desired resource.Resource, actual resource.RemoteResource) (resource.RemoteResource, error) {
	if err := p.validateAdCreative(desired); err != nil {
		return resource.RemoteResource{}, err
	}
	if actual.Identity.IsZero() {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s: missing remote identity", desired.Address)
	}
	if id, bound, err := boundIdentity(desired); err != nil {
		return resource.RemoteResource{}, err
	} else if bound && id != actual.Identity.ID {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s: persisted identity %q does not match planned remote identity %q", desired.Address, id, actual.Identity.ID)
	}
	want, err := normalizeAdCreative(desired)
	if err != nil {
		return resource.RemoteResource{}, err
	}
	got, err := normalizeAdCreative(resource.Resource{Address: desired.Address, Attributes: actual.Attributes})
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s: live ad creative is invalid: %w", desired.Address, err)
	}
	fingerprint := boundThumbnailFingerprint(desired.Identity, actual.Identity)
	if err := applyThumbnailState(desired.Address, &got, fingerprint); err != nil {
		return resource.RemoteResource{}, err
	}
	if err := validateAdCreativeTransition(desired.Address, want, got); err != nil {
		return resource.RemoteResource{}, err
	}
	if want.Name == got.Name {
		live, err := p.readAdCreativeByID(ctx, desired.Address, actual.Identity.ID)
		if err != nil {
			return resource.RemoteResource{}, err
		}
		return withThumbnailFingerprint(live, fingerprint), nil
	}
	c, err := p.Client()
	if err != nil {
		return resource.RemoteResource{}, err
	}
	var result map[string]any
	if err := c.Post(ctx, actual.Identity.ID, url.Values{"name": {want.Name}}, &result); err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s: %w", desired.Address, err)
	}
	if success, ok := result["success"].(bool); ok && !success {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s: API did not report success", desired.Address)
	}
	live, err := p.readAdCreativeByID(ctx, desired.Address, actual.Identity.ID)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: update %s succeeded but refreshing ad creative %q failed: %w", desired.Address, actual.Identity.ID, err)
	}
	return withThumbnailFingerprint(live, fingerprint), nil
}

func (p *Provider) importAdCreative(ctx context.Context, addr resource.Address, rawID string) (resource.RemoteResource, error) {
	id, err := p.canonicalCustomConversionImportID(addr, rawID)
	if err != nil {
		return resource.RemoteResource{}, err
	}
	if err := p.requireConfig(); err != nil {
		return resource.RemoteResource{}, fmt.Errorf("meta: import %s: %w", addr, err)
	}
	live, err := p.readAdCreativeByID(ctx, addr, id)
	if err != nil {
		if errors.Is(err, provider.ErrNotFound) {
			return resource.RemoteResource{}, fmt.Errorf("meta: import %s: remote ad creative %q was not found: %w", addr, id, err)
		}
		return resource.RemoteResource{}, fmt.Errorf("meta: import %s: %w", addr, err)
	}
	return live, nil
}

func (p *Provider) normalizeAdCreativeComparable(desired resource.Resource, live *resource.RemoteResource) (resource.Attributes, resource.Attributes, error) {
	want, err := normalizeAdCreative(desired)
	if err != nil {
		return nil, nil, fmt.Errorf("resource %s: %w", desired.Address, err)
	}
	// When the creative uses a managed image ref, resolve the image hash for
	// plan-time comparison. The meta.image resource is read before its
	// dependents (dependency-graph ordering), so lookupImageHash returns the
	// hash that was read or created during this session.
	if want.HasManagedImage && want.ImageHash == "" {
		if hash := p.lookupImageHash(want.ManagedImage.Address); hash != "" {
			want.ImageHash = hash
		}
	}
	if want.HasManagedVideo && want.VideoID == "" {
		if id := p.lookupVideoID(want.ManagedVideo.Address); id != "" {
			want.VideoID = id
		}
	}
	if want.HasManagedThumbnail && want.ThumbnailHash == "" {
		if hash := p.lookupImageHash(want.ManagedThumbnail.Address); hash != "" {
			want.ThumbnailHash = hash
		}
	}
	wantAttrs := adCreativeAttributes(want)
	if live == nil {
		return wantAttrs, nil, nil
	}
	if id, bound, err := boundIdentity(desired); err != nil {
		return nil, nil, err
	} else if bound && (live.Identity.IsZero() || live.Identity.ID != id) {
		return nil, nil, fmt.Errorf("resource %s: persisted identity %q does not match remote identity %q", desired.Address, id, live.Identity.ID)
	}
	got, err := normalizeAdCreative(resource.Resource{Address: desired.Address, Attributes: live.Attributes})
	if err != nil {
		return nil, nil, fmt.Errorf("resource %s: live ad creative is invalid: %w", desired.Address, err)
	}
	if err := applyThumbnailState(desired.Address, &got, boundThumbnailFingerprint(desired.Identity, live.Identity)); err != nil {
		return nil, nil, err
	}
	if err := validateAdCreativeTransition(desired.Address, want, got); err != nil {
		return nil, nil, err
	}
	// Normalize the comparable views so that a managed image ref and an
	// explicit imageHash with the same hash produce no diff.
	wantAttrs = adCreativeComparableAttributes(want)
	gotAttrs := adCreativeComparableAttributes(got)
	// Meta appends a generated suffix to the stored creative name. Keep the
	// remote name for reads and imports, but compare it as the configured name
	// so plan does not propose a perpetual rename.
	if equivalentMetaCreativeName(want.Name, got.Name) {
		gotAttrs[AttrName] = want.Name
	}
	return wantAttrs, gotAttrs, nil
}

func (p *Provider) readAdCreativeByID(ctx context.Context, addr resource.Address, id string) (resource.RemoteResource, error) {
	c, err := p.Client()
	if err != nil {
		return resource.RemoteResource{}, err
	}
	var item adCreative
	if err := c.Get(ctx, id, url.Values{"fields": {adCreativeFields}}, &item); err != nil {
		if client.IsNotFound(err) {
			return resource.RemoteResource{}, provider.ErrNotFound
		}
		return resource.RemoteResource{}, err
	}
	if strings.EqualFold(strings.TrimSpace(item.Status), adCreativeStatusDeleted) {
		return resource.RemoteResource{}, provider.ErrNotFound
	}
	live, err := p.remoteAdCreative(addr, item)
	if err != nil {
		return resource.RemoteResource{}, err
	}
	return p.rememberLive(live), nil
}

func (p *Provider) remoteAdCreative(addr resource.Address, item adCreative) (resource.RemoteResource, error) {
	id, err := normalizeObjectID(item.ID)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative id is invalid: %w", err)
	}
	if err := p.ensureAdCreativeAccount(item.AccountID); err != nil {
		return resource.RemoteResource{}, err
	}
	story, err := decodeJSONObject(item.ObjectStorySpec)
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s has invalid object_story_spec: %w", id, err)
	}
	pageID, ok := objectIDFromAny(story["page_id"])
	if !ok {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s object_story_spec is missing page_id", id)
	}
	attrs := resource.Attributes{AttrName: strings.TrimSpace(item.Name), AttrPageID: pageID}
	if raw, exists := story["instagram_user_id"]; exists {
		instagramID, valid := objectIDFromAny(raw)
		if !valid {
			return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s has invalid instagram_user_id", id)
		}
		attrs[AttrInstagramUserID] = instagramID
	}
	linkData, hasLink := stringMap(story["link_data"])
	videoData, hasVideo := stringMap(story["video_data"])
	if hasLink == hasVideo {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s must contain exactly one supported link_data or video_data object", id)
	}
	data := linkData
	if hasVideo {
		data = videoData
	}
	message, err := nonEmptyRemoteString(data["message"])
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s has invalid primary text: %w", id, err)
	}
	attrs[AttrPrimaryText] = message
	if hasLink {
		attrs[AttrHeadline], err = nonEmptyRemoteString(data["name"])
		if err == nil {
			attrs[AttrDestinationURL], err = nonEmptyRemoteString(data["link"])
		}
		if err == nil {
			attrs[AttrImageHash], err = nonEmptyRemoteString(data["image_hash"])
		}
		if description, set := optionalRemoteString(data["description"]); set {
			attrs[AttrDescription] = description
		}
	} else {
		attrs[AttrHeadline], err = nonEmptyRemoteString(data["title"])
		if err == nil {
			attrs[AttrVideoID], err = nonEmptyRemoteString(data["video_id"])
		}
		if description, set := optionalRemoteString(data["link_description"]); set {
			attrs[AttrDescription] = description
		}
	}
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s cannot be represented: %w", id, err)
	}
	cta, ctaURL, err := remoteCallToAction(data["call_to_action"])
	if err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s has invalid call_to_action: %w", id, err)
	}
	if hasVideo {
		attrs[AttrDestinationURL] = ctaURL
	} else if attrs[AttrDestinationURL] != ctaURL {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s has conflicting link and call_to_action destination URLs", id)
	}
	attrs[AttrCallToAction] = cta
	if tags := strings.TrimSpace(item.URLTags); tags != "" {
		attrs[AttrURLTags] = tags
	}
	res := resource.Resource{Address: addr, Attributes: attrs}
	if _, err := normalizeAdCreative(res); err != nil {
		return resource.RemoteResource{}, fmt.Errorf("remote ad creative %s cannot be represented: %w", id, err)
	}
	return resource.RemoteResource{
		Address: addr, Identity: resource.Identity{ID: id}, Attributes: attrs,
		Computed: resource.Attributes{OutputAdCreativeID: id},
	}, nil
}

func normalizeAdCreative(res resource.Resource) (normalizedAdCreative, error) {
	name, err := requiredString(res, AttrName)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	pageID, err := requiredObjectID(res, AttrPageID)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	instagramID, hasInstagram, err := optionalObjectID(res, AttrInstagramUserID)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	destination, err := requiredString(res, AttrDestinationURL)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	if err := validateDestinationURL(destination); err != nil {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: attribute %q %w", res.Address, AttrDestinationURL, err)
	}
	primary, err := requiredString(res, AttrPrimaryText)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	headline, err := requiredString(res, AttrHeadline)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	description, hasDescription, err := optionalNonEmptyString(res, AttrDescription)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	cta, err := requiredString(res, AttrCallToAction)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	cta = strings.ToUpper(cta)
	if _, ok := adCreativeCallToActions[cta]; !ok {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: attribute %q must be one of %s (START_TRIAL is a conversion event type, not a v26.0 creative CTA)", res.Address, AttrCallToAction, joinSorted(keys(adCreativeCallToActions)))
	}
	imageHash, hasImage, err := optionalNonEmptyString(res, AttrImageHash)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	imageRefRaw, hasImageRefKey := res.Attributes[AttrImageRef]
	var managedImage resource.Ref
	hasManagedImage := false
	if hasImageRefKey {
		if hasImage {
			return normalizedAdCreative{}, fmt.Errorf("resource %s: attributes %q and %q are mutually exclusive; use one or the other", res.Address, AttrImageHash, AttrImageRef)
		}
		managedImage, err = requiredTypedRef(res, AttrImageRef, TypeImage)
		if err != nil {
			return normalizedAdCreative{}, err
		}
		hasManagedImage = true
		if resolved, ok := resource.AsResolved(imageRefRaw); ok {
			if hash, e := coerceString(resolved.Outputs[OutputImageHash]); e == nil && strings.TrimSpace(hash) != "" {
				imageHash = strings.TrimSpace(hash)
				hasImage = true
			}
		}
	}
	videoID, hasVideo, err := optionalObjectID(res, AttrVideoID)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	videoRefRaw, hasVideoRefKey := res.Attributes[AttrVideoRef]
	var managedVideo resource.Ref
	hasManagedVideo := false
	if hasVideoRefKey {
		if hasVideo {
			return normalizedAdCreative{}, fmt.Errorf("resource %s: attributes %q and %q are mutually exclusive; use one or the other", res.Address, AttrVideoID, AttrVideoRef)
		}
		managedVideo, err = requiredTypedRef(res, AttrVideoRef, TypeVideo)
		if err != nil {
			return normalizedAdCreative{}, err
		}
		hasManagedVideo = true
		if resolved, ok := resource.AsResolved(videoRefRaw); ok {
			if id, e := coerceString(resolved.Outputs[OutputVideoID]); e == nil && strings.TrimSpace(id) != "" {
				videoID, err = normalizeObjectID(id)
				if err != nil {
					return normalizedAdCreative{}, fmt.Errorf("resource %s: resolved %s output is not a numeric Meta video id", res.Address, OutputVideoID)
				}
				hasVideo = true
			}
		}
	}
	thumbnailHash, hasThumbnailHash, err := optionalNonEmptyString(res, AttrThumbnailHash)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	thumbnailRefRaw, hasThumbnailRefKey := res.Attributes[AttrThumbnailRef]
	var managedThumbnail resource.Ref
	if hasThumbnailRefKey {
		if hasThumbnailHash {
			return normalizedAdCreative{}, fmt.Errorf("resource %s: attributes %q and %q are mutually exclusive; use one or the other", res.Address, AttrThumbnailHash, AttrThumbnailRef)
		}
		managedThumbnail, err = requiredTypedRef(res, AttrThumbnailRef, TypeImage)
		if err != nil {
			return normalizedAdCreative{}, err
		}
		if resolved, ok := resource.AsResolved(thumbnailRefRaw); ok {
			if hash, e := coerceString(resolved.Outputs[OutputImageHash]); e == nil && strings.TrimSpace(hash) != "" {
				thumbnailHash = strings.TrimSpace(hash)
			}
		}
	}
	hasThumbnail := hasThumbnailHash || hasThumbnailRefKey
	if thumbnailHash != "" && strings.IndexFunc(thumbnailHash, unicode.IsSpace) >= 0 {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: attribute %q must be one external Meta image hash without whitespace", res.Address, AttrThumbnailHash)
	}
	hasAnyImage := hasImage || hasManagedImage
	hasAnyVideo := hasVideo || hasManagedVideo
	if hasThumbnail && !hasAnyVideo {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: attributes %q and %q are only supported on video creatives", res.Address, AttrThumbnailRef, AttrThumbnailHash)
	}
	if hasAnyImage && hasAnyVideo {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: image and video sources cannot both be set; exactly one media source is required", res.Address)
	}
	if !hasAnyImage && !hasAnyVideo {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: exactly one of %q, %q, %q, or %q is required", res.Address, AttrImageHash, AttrImageRef, AttrVideoID, AttrVideoRef)
	}
	if hasImage && strings.IndexFunc(imageHash, unicode.IsSpace) >= 0 {
		return normalizedAdCreative{}, fmt.Errorf("resource %s: attribute %q must be one external Meta image hash without whitespace", res.Address, AttrImageHash)
	}
	tags, hasTags, err := optionalNonEmptyString(res, AttrURLTags)
	if err != nil {
		return normalizedAdCreative{}, err
	}
	if hasTags {
		if err := validateURLTags(tags); err != nil {
			return normalizedAdCreative{}, fmt.Errorf("resource %s: attribute %q %w", res.Address, AttrURLTags, err)
		}
	}
	mode := creativeModeImage
	if hasAnyVideo {
		mode = creativeModeVideo
	}
	return normalizedAdCreative{
		Name: name, PageID: pageID, InstagramUserID: instagramID, HasInstagramUserID: hasInstagram,
		DestinationURL: destination, PrimaryText: primary, Headline: headline,
		Description: description, HasDescription: hasDescription, CallToAction: cta,
		ImageHash: imageHash, ManagedImage: managedImage, HasManagedImage: hasManagedImage,
		VideoID: videoID, ManagedVideo: managedVideo, HasManagedVideo: hasManagedVideo,
		ThumbnailHash: thumbnailHash, ManagedThumbnail: managedThumbnail,
		HasManagedThumbnail: hasThumbnailRefKey, HasThumbnail: hasThumbnail,
		Mode: mode, URLTags: tags, HasURLTags: hasTags,
	}, nil
}

func adCreativeAttributes(c normalizedAdCreative) resource.Attributes {
	out := resource.Attributes{
		AttrName: c.Name, AttrPageID: c.PageID, AttrDestinationURL: c.DestinationURL,
		AttrPrimaryText: c.PrimaryText, AttrHeadline: c.Headline, AttrCallToAction: c.CallToAction,
	}
	if c.HasInstagramUserID {
		out[AttrInstagramUserID] = c.InstagramUserID
	}
	if c.HasDescription {
		out[AttrDescription] = c.Description
	}
	if c.Mode == creativeModeImage {
		if c.HasManagedImage {
			out[AttrImageRef] = c.ManagedImage
		} else {
			out[AttrImageHash] = c.ImageHash
		}
	} else {
		if c.HasManagedVideo {
			out[AttrVideoRef] = c.ManagedVideo
		} else {
			out[AttrVideoID] = c.VideoID
		}
		if c.HasManagedThumbnail {
			out[AttrThumbnailRef] = c.ManagedThumbnail
		} else if c.HasThumbnail {
			out[AttrThumbnailHash] = c.ThumbnailHash
		}
	}
	if c.HasURLTags {
		out[AttrURLTags] = c.URLTags
	}
	return out
}

// adCreativeComparableAttributes returns a normalized attribute map suitable
// for plan diffing. Unlike adCreativeAttributes (which preserves managed image
// refs for plan output), this always uses AttrImageHash so a managed-image
// creative and an explicit-imageHash creative with the same hash compare equal.
func adCreativeComparableAttributes(c normalizedAdCreative) resource.Attributes {
	out := resource.Attributes{
		AttrName: c.Name, AttrPageID: c.PageID, AttrDestinationURL: c.DestinationURL,
		AttrPrimaryText: c.PrimaryText, AttrHeadline: c.Headline, AttrCallToAction: c.CallToAction,
	}
	if c.HasInstagramUserID {
		out[AttrInstagramUserID] = c.InstagramUserID
	}
	if c.HasDescription {
		out[AttrDescription] = c.Description
	}
	if c.Mode == creativeModeImage {
		out[AttrImageHash] = c.ImageHash // always use imageHash key for comparison
	} else {
		out[AttrVideoID] = c.VideoID
		if c.HasThumbnail {
			out[AttrThumbnailHash] = c.ThumbnailHash // ref and literal compare by hash
		}
	}
	if c.HasURLTags {
		out[AttrURLTags] = c.URLTags
	}
	return out
}

// equivalentMetaCreativeName reports whether remote is the configured creative
// name or that name plus Meta's provider-generated suffix.
func equivalentMetaCreativeName(desired, remote string) bool {
	if desired == remote {
		return true
	}
	prefix := desired + " "
	if !strings.HasPrefix(remote, prefix) {
		return false
	}
	suffix := strings.TrimPrefix(remote, prefix)
	return isMetaGeneratedCreativeSuffix(suffix)
}

// isMetaGeneratedCreativeSuffix reports whether suffix is exactly
// YYYY-MM-DD-<32 hex characters> and the date is a real calendar day.
func isMetaGeneratedCreativeSuffix(suffix string) bool {
	match := metaGeneratedCreativeSuffix.FindStringSubmatch(suffix)
	if match == nil {
		return false
	}
	_, err := time.Parse("2006-01-02", match[1])
	return err == nil
}

func adCreativeForm(c normalizedAdCreative) (url.Values, error) {
	if c.Mode == creativeModeImage && c.ImageHash == "" {
		return nil, fmt.Errorf("image hash is not available; ensure the meta.image resource was applied before this ad creative")
	}
	if c.Mode == creativeModeVideo && c.VideoID == "" {
		return nil, fmt.Errorf("video id is not available; ensure the meta.video resource finished processing before this ad creative")
	}
	if c.HasThumbnail && c.ThumbnailHash == "" {
		return nil, fmt.Errorf("thumbnail image hash is not available; ensure the meta.image resource was applied before this ad creative")
	}
	cta := map[string]any{"type": c.CallToAction, "value": map[string]any{"link": c.DestinationURL}}
	story := map[string]any{"page_id": c.PageID}
	if c.HasInstagramUserID {
		story["instagram_user_id"] = c.InstagramUserID
	}
	if c.Mode == creativeModeImage {
		data := map[string]any{"link": c.DestinationURL, "message": c.PrimaryText, "name": c.Headline, "image_hash": c.ImageHash, "call_to_action": cta}
		if c.HasDescription {
			data["description"] = c.Description
		}
		story["link_data"] = data
	} else {
		data := map[string]any{"video_id": c.VideoID, "message": c.PrimaryText, "title": c.Headline, "call_to_action": cta}
		switch {
		case c.HasThumbnail:
			data["image_hash"] = c.ThumbnailHash
		case c.ThumbnailURL != "":
			data["image_url"] = c.ThumbnailURL
		default:
			return nil, fmt.Errorf("video thumbnail is not available")
		}
		if c.HasDescription {
			data["link_description"] = c.Description
		}
		story["video_data"] = data
	}
	raw, err := json.Marshal(story)
	if err != nil {
		return nil, err
	}
	form := url.Values{"name": {c.Name}, "object_story_spec": {string(raw)}}
	if c.HasURLTags {
		form.Set("url_tags", c.URLTags)
	}
	return form, nil
}

func (p *Provider) videoThumbnailURL(ctx context.Context, videoID string) (string, error) {
	if strings.TrimSpace(videoID) == "" {
		return "", fmt.Errorf("video id is not available; ensure the meta.video resource finished processing before this ad creative")
	}
	c, err := p.Client()
	if err != nil {
		return "", err
	}
	var response struct {
		Thumbnails struct {
			Data []struct {
				URI         string `json:"uri"`
				IsPreferred bool   `json:"is_preferred"`
			} `json:"data"`
		} `json:"thumbnails"`
	}
	if err := c.Get(ctx, videoID, url.Values{"fields": {"thumbnails"}}, &response); err != nil {
		return "", err
	}
	var fallback string
	for _, thumbnail := range response.Thumbnails.Data {
		uri := strings.TrimSpace(thumbnail.URI)
		if uri == "" {
			continue
		}
		if err := validateDestinationURL(uri); err != nil {
			continue
		}
		if thumbnail.IsPreferred {
			return uri, nil
		}
		if fallback == "" {
			fallback = uri
		}
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", fmt.Errorf("Meta returned no usable thumbnail for video %s", videoID)
}

func validateAdCreativeTransition(addr resource.Address, want, got normalizedAdCreative) error {
	wantContent := want
	gotContent := got
	wantContent.Name = ""
	gotContent.Name = ""
	// Normalize for comparison: both sides use ImageHash so a managed-image
	// creative and an explicit-imageHash creative with the same hash are equal.
	wantContent.HasManagedImage = false
	wantContent.ManagedImage = resource.Ref{}
	gotContent.HasManagedImage = false
	gotContent.ManagedImage = resource.Ref{}
	wantContent.HasManagedVideo = false
	wantContent.ManagedVideo = resource.Ref{}
	gotContent.HasManagedVideo = false
	gotContent.ManagedVideo = resource.Ref{}
	// The thumbnail is compared by resolved hash only; clear every thumbnail
	// field so the structural comparison covers the rest of the content.
	sameThumb := sameThumbnail(want, got)
	for _, c := range []*normalizedAdCreative{&wantContent, &gotContent} {
		c.ThumbnailHash = ""
		c.ManagedThumbnail = resource.Ref{}
		c.HasManagedThumbnail = false
		c.HasThumbnail = false
		c.ThumbnailURL = ""
	}
	if sameThumb && reflect.DeepEqual(wantContent, gotContent) {
		return nil
	}
	return fmt.Errorf("resource %s: ad creative content is immutable after create; declare a new logical meta.ad_creative resource and repoint the ad instead of replacing it implicitly", addr)
}

// sameThumbnail reports whether two creatives use the same thumbnail. Both
// using Meta's generated thumbnail are equal; explicit thumbnails are equal
// only when their resolved image hashes match, so a meta.image ref and an
// equal literal thumbnailImageHash compare equal.
func sameThumbnail(want, got normalizedAdCreative) bool {
	if want.HasThumbnail != got.HasThumbnail {
		return false
	}
	if !want.HasThumbnail {
		return true
	}
	return want.ThumbnailHash != "" && want.ThumbnailHash == got.ThumbnailHash
}

// creativeThumbnailFingerprint is the identity Fingerprint recorded for a
// creative created from c: thumbnail:<hash> for an explicit thumbnail, empty
// for Meta's generated thumbnail.
func creativeThumbnailFingerprint(c normalizedAdCreative) string {
	if !c.HasThumbnail || c.ThumbnailHash == "" {
		return ""
	}
	return thumbnailFingerprintPrefix + c.ThumbnailHash
}

// creativeThumbnailState returns the explicit thumbnail hash recorded in a
// creative identity Fingerprint. ok is false when the creative uses Meta's
// generated thumbnail (an empty Fingerprint: generated, legacy or imported).
func creativeThumbnailState(addr resource.Address, fingerprint string) (hash string, ok bool, err error) {
	fingerprint = strings.TrimSpace(fingerprint)
	if fingerprint == "" {
		return "", false, nil
	}
	hash, found := strings.CutPrefix(fingerprint, thumbnailFingerprintPrefix)
	hash = strings.TrimSpace(hash)
	if !found || hash == "" || strings.IndexFunc(hash, unicode.IsSpace) >= 0 {
		return "", false, fmt.Errorf("resource %s: persisted ad creative fingerprint %q is not a recognized thumbnail record", addr, fingerprint)
	}
	return hash, true, nil
}

// applyThumbnailState sets the thumbnail of a creative normalized from Meta's
// read-back from the Fingerprint recorded in Agoraform state.
func applyThumbnailState(addr resource.Address, got *normalizedAdCreative, fingerprint string) error {
	hash, ok, err := creativeThumbnailState(addr, fingerprint)
	if err != nil {
		return err
	}
	got.ThumbnailHash = hash
	got.HasThumbnail = ok
	got.ManagedThumbnail = resource.Ref{}
	got.HasManagedThumbnail = false
	return nil
}

// boundThumbnailFingerprint prefers the Fingerprint persisted for the desired
// resource and falls back to the one carried by the live resource.
func boundThumbnailFingerprint(desired, live resource.Identity) string {
	if !desired.IsZero() {
		return desired.Fingerprint
	}
	return live.Fingerprint
}

// withThumbnailFingerprint attaches the recorded thumbnail Fingerprint to a
// creative read from Meta so every persisted result keeps it.
func withThumbnailFingerprint(live resource.RemoteResource, fingerprint string) resource.RemoteResource {
	live.Identity.Fingerprint = strings.TrimSpace(fingerprint)
	return live
}

func (p *Provider) ensureAdCreativeAccount(accountID string) error {
	got := strings.TrimPrefix(strings.TrimSpace(accountID), "act_")
	want := strings.TrimPrefix(strings.TrimSpace(p.cfg.AdAccountID), "act_")
	if got == "" {
		return fmt.Errorf("remote ad creative is missing account_id")
	}
	if got != want {
		return fmt.Errorf("remote ad creative belongs to ad account act_%s, not configured account act_%s", got, want)
	}
	return nil
}

func requiredObjectID(res resource.Resource, key string) (string, error) {
	raw, err := requiredString(res, key)
	if err != nil {
		return "", err
	}
	id, err := normalizeObjectID(raw)
	if err != nil {
		return "", fmt.Errorf("resource %s: attribute %q must be a numeric Meta object identifier", res.Address, key)
	}
	return id, nil
}

func optionalObjectID(res resource.Resource, key string) (string, bool, error) {
	raw, set, err := optionalNonEmptyString(res, key)
	if err != nil || !set {
		return "", set, err
	}
	id, err := normalizeObjectID(raw)
	if err != nil {
		return "", true, fmt.Errorf("resource %s: attribute %q must be a numeric Meta object identifier", res.Address, key)
	}
	return id, true, nil
}

func optionalNonEmptyString(res resource.Resource, key string) (string, bool, error) {
	v, ok := res.Attributes[key]
	if !ok {
		return "", false, nil
	}
	s, err := coerceString(v)
	if err != nil || strings.TrimSpace(s) == "" {
		return "", true, fmt.Errorf("resource %s: attribute %q must be a non-empty string", res.Address, key)
	}
	return strings.TrimSpace(s), true, nil
}

func validateDestinationURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("must be an absolute http or https URL without credentials")
	}
	return nil
}

func validateURLTags(raw string) error {
	if strings.HasPrefix(raw, "?") || strings.HasPrefix(raw, "#") || strings.ContainsAny(raw, "\r\n") {
		return fmt.Errorf("must be a query parameter string without a leading '?' or fragment")
	}
	for _, pair := range strings.Split(raw, "&") {
		key, _, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return fmt.Errorf("must contain key=value query parameters separated by '&'")
		}
	}
	return nil
}

func nonEmptyRemoteString(v any) (string, error) {
	s, err := coerceString(v)
	if err != nil || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("expected a non-empty string")
	}
	return strings.TrimSpace(s), nil
}

func optionalRemoteString(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	s, err := coerceString(v)
	if err != nil || strings.TrimSpace(s) == "" {
		return "", false
	}
	return strings.TrimSpace(s), true
}

func remoteCallToAction(v any) (string, string, error) {
	cta, ok := stringMap(v)
	if !ok {
		return "", "", fmt.Errorf("expected an object")
	}
	typ, err := nonEmptyRemoteString(cta["type"])
	if err != nil {
		return "", "", err
	}
	value, ok := stringMap(cta["value"])
	if !ok {
		return "", "", fmt.Errorf("value must be an object")
	}
	link, err := nonEmptyRemoteString(value["link"])
	if err != nil {
		return "", "", fmt.Errorf("value.link %w", err)
	}
	return strings.ToUpper(typ), link, nil
}
