package meta_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dziblo-music/agoraform/internal/apply"
	"github.com/dziblo-music/agoraform/internal/plan"
	"github.com/dziblo-music/agoraform/internal/provider"
	"github.com/dziblo-music/agoraform/internal/resource"
	"github.com/dziblo-music/agoraform/internal/state"
	"github.com/dziblo-music/agoraform/providers/meta"
	"github.com/dziblo-music/agoraform/providers/meta/client"
)

const (
	testThumbnailHash  = "fedcba9876543210fedcba9876543210"
	otherThumbnailHash = "00112233445566778899aabbccddeeff"
	immutableCreative  = "declare a new logical meta.ad_creative"
)

func thumbnailFingerprint(hash string) string { return "thumbnail:" + hash }

func videoCreativeWithThumbnailHash(hash string) resource.Attributes {
	attrs := standardVideoCreativeAttrs()
	attrs[meta.AttrThumbnailHash] = hash
	return attrs
}

// seedVideoCreative stores a video creative whose video_data carries whatever
// thumbnail fields Meta chooses to echo; reads must not depend on them.
func seedVideoCreative(srv *graphServer, thumbnail graphObject) {
	videoData := graphObject{
		"video_id": testVideoID, "message": "Start your trial today.",
		"title": "Try Sync Warehouse", "link_description": "Organize your sync catalog.",
		"call_to_action": graphObject{"type": "LEARN_MORE", "value": graphObject{"link": "https://example.com/trial"}},
	}
	for k, v := range thumbnail {
		videoData[k] = v
	}
	srv.seedCreative(testCreativeID, graphObject{"object_story_spec": graphObject{
		"page_id": testPageID, "instagram_user_id": testInstagramID, "video_data": videoData,
	}})
}

func storyVideoData(t *testing.T, srv *graphServer) map[string]any {
	t.Helper()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	story, ok := srv.creatives[testCreativeID]["object_story_spec"].(graphObject)
	if !ok {
		t.Fatalf("creative %s has no stored object_story_spec", testCreativeID)
	}
	data, ok := story["video_data"].(map[string]any)
	if !ok {
		t.Fatalf("creative story has no video_data: %#v", story)
	}
	return data
}

func boundCreativeState(t *testing.T, fingerprint string) (*state.Store, resource.Address) {
	t.Helper()
	st, err := state.Load(filepath.Join(t.TempDir(), "agoraform.state.json"))
	if err != nil {
		t.Fatal(err)
	}
	addr := creativeAddress(t, "video")
	if err := st.Bind(addr, resource.Identity{ID: testCreativeID, Fingerprint: fingerprint}); err != nil {
		t.Fatal(err)
	}
	return st, addr
}

func planResources(p *meta.Provider, st *state.Store, resources ...resource.Resource) (*plan.Plan, error) {
	return plan.BuildWithState(context.Background(), resources, func(resource.Address) (provider.Reader, error) { return p, nil }, st)
}

func TestValidateAdCreativeThumbnailRejectsInvalidConfiguration(t *testing.T) {
	t.Parallel()
	p := meta.New(meta.Config{AccessToken: testToken, AdAccountID: testAccountID})
	tests := []struct {
		name, contains string
		attrs          func() resource.Attributes
	}{
		{"thumbnail hash on image creative", "only supported on video", func() resource.Attributes {
			a := standardImageCreativeAttrs()
			a[meta.AttrThumbnailHash] = testThumbnailHash
			return a
		}},
		{"thumbnail ref on image creative", "only supported on video", func() resource.Attributes {
			a := standardImageCreativeAttrs()
			a[meta.AttrThumbnailRef] = resource.Ref{Address: imageAddress(t, "thumb")}
			return a
		}},
		{"both thumbnail forms", "mutually exclusive", func() resource.Attributes {
			a := videoCreativeWithThumbnailHash(testThumbnailHash)
			a[meta.AttrThumbnailRef] = resource.Ref{Address: imageAddress(t, "thumb")}
			return a
		}},
		{"thumbnail ref to video", "meta.image", func() resource.Attributes {
			a := standardVideoCreativeAttrs()
			a[meta.AttrThumbnailRef] = resource.Ref{Address: videoAddress(t, "demo")}
			return a
		}},
		{"thumbnail literal file path", "without whitespace", func() resource.Attributes {
			return videoCreativeWithThumbnailHash("assets/thumb nail.jpg")
		}},
		{"thumbnail scalar instead of ref", "$ref", func() resource.Attributes {
			a := standardVideoCreativeAttrs()
			a[meta.AttrThumbnailRef] = "thumb.jpg"
			return a
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.Validate(context.Background(), creativeResource(t, "bad", tc.attrs()))
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("error=%v, want %q", err, tc.contains)
			}
		})
	}
}

func TestValidateVideoCreativeAcceptsThumbnailForms(t *testing.T) {
	t.Parallel()
	p := meta.New(meta.Config{AccessToken: testToken, AdAccountID: testAccountID})
	withRef := standardVideoCreativeAttrs()
	withRef[meta.AttrThumbnailRef] = resource.Ref{Address: imageAddress(t, "thumb")}
	for _, attrs := range []resource.Attributes{withRef, videoCreativeWithThumbnailHash(testThumbnailHash)} {
		res := creativeResource(t, "video", attrs)
		if err := p.Validate(context.Background(), res); err != nil {
			t.Fatal(err)
		}
		want, _, err := p.NormalizeComparable(res, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, hasRef := want[meta.AttrThumbnailRef]
		_, hasHash := want[meta.AttrThumbnailHash]
		if hasRef == hasHash {
			t.Fatalf("plan display should show exactly one thumbnail form: %#v", want)
		}
	}
}

func TestCreateVideoCreativeWithThumbnailPostsImageHash(t *testing.T) {
	t.Parallel()
	resolvedRef := standardVideoCreativeAttrs()
	resolvedRef[meta.AttrThumbnailRef] = resource.Resolved{
		Address:  imageAddress(t, "thumb"),
		Identity: resource.Identity{ID: testThumbnailHash},
		Outputs:  resource.Attributes{meta.OutputImageHash: testThumbnailHash},
	}
	for name, attrs := range map[string]resource.Attributes{
		"literal hash": videoCreativeWithThumbnailHash(testThumbnailHash),
		"resolved ref": resolvedRef,
	} {
		t.Run(name, func(t *testing.T) {
			srv := newGraphServer(t)
			httpSrv := srv.start()
			defer httpSrv.Close()
			p := testProvider(t, httpSrv)
			created, err := p.Create(context.Background(), creativeResource(t, "video", attrs))
			if err != nil {
				t.Fatal(err)
			}
			if created.Identity.Fingerprint != thumbnailFingerprint(testThumbnailHash) {
				t.Fatalf("fingerprint=%q, want recorded thumbnail", created.Identity.Fingerprint)
			}
			data := storyVideoData(t, srv)
			if data["image_hash"] != testThumbnailHash {
				t.Fatalf("video_data.image_hash=%v, want %s", data["image_hash"], testThumbnailHash)
			}
			if _, ok := data["image_url"]; ok {
				t.Fatalf("video_data unexpectedly has image_url: %#v", data)
			}
			if got := srv.requestCount("GET", "/"+testVideoID); got != 0 {
				t.Fatalf("thumbnail GETs=%d, want none when a thumbnail is configured", got)
			}
		})
	}
}

func TestCreateVideoCreativeWithoutThumbnailUsesGeneratedThumbnail(t *testing.T) {
	t.Parallel()
	srv := newGraphServer(t)
	httpSrv := srv.start()
	defer httpSrv.Close()
	p := testProvider(t, httpSrv)
	created, err := p.Create(context.Background(), creativeResource(t, "video", standardVideoCreativeAttrs()))
	if err != nil {
		t.Fatal(err)
	}
	if created.Identity.Fingerprint != "" {
		t.Fatalf("fingerprint=%q, want none for the generated thumbnail", created.Identity.Fingerprint)
	}
	data := storyVideoData(t, srv)
	if data["image_url"] != "https://example.com/video-thumbnail.jpg" {
		t.Fatalf("video_data.image_url=%v, want preferred generated thumbnail", data["image_url"])
	}
	if _, ok := data["image_hash"]; ok {
		t.Fatalf("video_data unexpectedly has image_hash: %#v", data)
	}
}

func TestCreateVideoCreativeRejectsUnresolvedThumbnailRef(t *testing.T) {
	t.Parallel()
	srv := newGraphServer(t)
	httpSrv := srv.start()
	defer httpSrv.Close()
	p := testProvider(t, httpSrv)
	attrs := standardVideoCreativeAttrs()
	attrs[meta.AttrThumbnailRef] = resource.Ref{Address: imageAddress(t, "thumb")}
	_, err := p.Create(context.Background(), creativeResource(t, "video", attrs))
	if err == nil || !strings.Contains(err.Error(), "thumbnail image hash is not available") {
		t.Fatalf("error=%v", err)
	}
	if posts, _ := srv.mutationCounts(); posts != 0 {
		t.Fatalf("posts=%d, want none", posts)
	}
}

func TestVideoCreativeThumbnailPlanUsesStateNotReadBack(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		fingerprint string
		attrs       resource.Attributes
		echoed      graphObject // thumbnail fields Meta returns on read
		wantErr     bool
		wantAction  plan.Action
	}{
		{"legacy creative without thumbnail", "", standardVideoCreativeAttrs(), graphObject{"image_url": "https://example.com/video-thumbnail.jpg"}, false, plan.ActionUnchanged},
		{"generated thumbnail, Meta echoes a hash", "", standardVideoCreativeAttrs(), graphObject{"image_hash": otherThumbnailHash}, false, plan.ActionUnchanged},
		{"recorded thumbnail, Meta echoes nothing", thumbnailFingerprint(testThumbnailHash), videoCreativeWithThumbnailHash(testThumbnailHash), nil, false, plan.ActionUnchanged},
		{"recorded thumbnail, Meta echoes a URL", thumbnailFingerprint(testThumbnailHash), videoCreativeWithThumbnailHash(testThumbnailHash), graphObject{"image_url": "https://scontent.example.com/t.jpg"}, false, plan.ActionUnchanged},
		{"recorded thumbnail, rename", thumbnailFingerprint(testThumbnailHash), func() resource.Attributes {
			a := videoCreativeWithThumbnailHash(testThumbnailHash)
			a[meta.AttrName] = "Renamed Creative"
			return a
		}(), nil, false, plan.ActionUpdate},
		{"remove literal thumbnail", thumbnailFingerprint(testThumbnailHash), standardVideoCreativeAttrs(), graphObject{"image_hash": testThumbnailHash}, true, ""},
		{"add thumbnail to generated creative", "", videoCreativeWithThumbnailHash(testThumbnailHash), graphObject{"image_hash": testThumbnailHash}, true, ""},
		{"change thumbnail hash", thumbnailFingerprint(testThumbnailHash), videoCreativeWithThumbnailHash(otherThumbnailHash), nil, true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newGraphServer(t)
			seedVideoCreative(srv, tc.echoed)
			httpSrv := srv.start()
			defer httpSrv.Close()
			p := testProvider(t, httpSrv)
			st, addr := boundCreativeState(t, tc.fingerprint)
			got, err := planResources(p, st, resource.Resource{Address: addr, Attributes: tc.attrs})
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), immutableCreative) {
					t.Fatalf("error=%v, want immutable-content error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Changes) != 1 || got.Changes[0].Action != tc.wantAction {
				t.Fatalf("plan=%#v, want %s", got.Changes, tc.wantAction)
			}
			if got.Changes[0].Identity.Fingerprint != tc.fingerprint {
				t.Fatalf("planned identity=%+v, want fingerprint %q", got.Changes[0].Identity, tc.fingerprint)
			}
			if posts, deletes := srv.mutationCounts(); posts != 0 || deletes != 0 {
				t.Fatalf("plan mutated posts=%d deletes=%d", posts, deletes)
			}
		})
	}
}

func TestUpdateVideoCreativeThumbnailTransitions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		fingerprint string
		attrs       resource.Attributes
		wantErr     bool
	}{
		{"rename keeps recorded thumbnail", thumbnailFingerprint(testThumbnailHash), func() resource.Attributes {
			a := videoCreativeWithThumbnailHash(testThumbnailHash)
			a[meta.AttrName] = "Renamed Creative"
			return a
		}(), false},
		{"remove thumbnail", thumbnailFingerprint(testThumbnailHash), standardVideoCreativeAttrs(), true},
		{"add thumbnail", "", videoCreativeWithThumbnailHash(testThumbnailHash), true},
		{"change thumbnail", thumbnailFingerprint(testThumbnailHash), videoCreativeWithThumbnailHash(otherThumbnailHash), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newGraphServer(t)
			seedVideoCreative(srv, nil)
			httpSrv := srv.start()
			defer httpSrv.Close()
			p := testProvider(t, httpSrv)
			desired := creativeResource(t, "video", tc.attrs)
			desired.Identity = resource.Identity{ID: testCreativeID, Fingerprint: tc.fingerprint}
			actual, err := p.Read(context.Background(), desired)
			if err != nil {
				t.Fatal(err)
			}
			if actual.Identity.Fingerprint != tc.fingerprint {
				t.Fatalf("read identity=%+v, want fingerprint %q", actual.Identity, tc.fingerprint)
			}
			updated, err := p.Update(context.Background(), desired, actual)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), immutableCreative) {
					t.Fatalf("error=%v, want immutable-content error", err)
				}
				if posts, _ := srv.mutationCounts(); posts != 0 {
					t.Fatalf("posts=%d, want none", posts)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if updated.Identity.Fingerprint != tc.fingerprint || updated.Attributes[meta.AttrName] != "Renamed Creative" {
				t.Fatalf("updated=%+v", updated)
			}
		})
	}
}

func TestApplyVideoCreativeWithManagedThumbnailLifecycle(t *testing.T) {
	t.Parallel()
	srv := newGraphServer(t)
	httpSrv := srv.start()
	defer httpSrv.Close()
	p := testProvider(t, httpSrv)
	statePath := filepath.Join(t.TempDir(), "agoraform.state.json")
	st, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(resource.Address) (provider.Provider, error) { return p, nil }
	reader := func(resource.Address) (provider.Reader, error) { return p, nil }
	image := imageResource(t, "thumb")
	creativeAttrs := standardVideoCreativeAttrs()
	creativeAttrs[meta.AttrThumbnailRef] = resource.Ref{Address: image.Address}
	creative := creativeResource(t, "video", creativeAttrs)

	// Creative first in the manifest: dependency ordering must still upload
	// the thumbnail image before creating the creative.
	if _, err := apply.Run(context.Background(), []resource.Resource{creative, image}, lookup, st, io.Discard); err != nil {
		t.Fatal(err)
	}
	var imagePost, creativePost = -1, -1
	for i, req := range srv.recordedRequests() {
		switch req {
		case "POST /" + client.Version + "/act_" + testAccountID + "/adimages":
			imagePost = i
		case "POST /" + client.Version + "/act_" + testAccountID + "/adcreatives":
			creativePost = i
		}
	}
	if imagePost < 0 || creativePost < 0 || imagePost > creativePost {
		t.Fatalf("image POST at %d, creative POST at %d; want image first", imagePost, creativePost)
	}
	if got := storyVideoData(t, srv)["image_hash"]; got != testImageHash {
		t.Fatalf("video_data.image_hash=%v, want uploaded %s", got, testImageHash)
	}
	if got := srv.requestCount("GET", "/"+testVideoID); got != 0 {
		t.Fatalf("thumbnail GETs=%d, want none", got)
	}
	assertPersistedFingerprint(t, statePath, creative.Address, thumbnailFingerprint(testImageHash))

	// Reload state from disk: a re-plan is a no-op.
	assertNoOpPlan(t, statePath, reader, creative, image)

	// A literal hash equal to the managed image's hash is also a no-op.
	literal := creativeResource(t, "video", videoCreativeWithThumbnailHash(testImageHash))
	assertNoOpPlan(t, statePath, reader, literal, image)

	// Removing the managed thumbnail fails plan.
	st, err = state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.BuildWithState(context.Background(), []resource.Resource{creativeResource(t, "video", standardVideoCreativeAttrs()), image}, reader, st); err == nil || !strings.Contains(err.Error(), immutableCreative) {
		t.Fatalf("remove managed thumbnail error=%v", err)
	}

	// A name-only change applies and keeps the recorded thumbnail.
	renamedAttrs := resource.Attributes{}
	for k, v := range creativeAttrs {
		renamedAttrs[k] = v
	}
	renamedAttrs[meta.AttrName] = "Renamed Creative"
	renamed := creativeResource(t, "video", renamedAttrs)
	result, err := apply.Run(context.Background(), []resource.Resource{renamed, image}, lookup, st, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if result.Updated != 1 || result.Created != 0 {
		t.Fatalf("rename result=%+v", result)
	}
	assertPersistedFingerprint(t, statePath, creative.Address, thumbnailFingerprint(testImageHash))
	assertNoOpPlan(t, statePath, reader, renamed, image)
}

func TestApplyVideoCreativeReadBackFailureSavesThumbnailIdentity(t *testing.T) {
	t.Parallel()
	srv := newGraphServer(t)
	srv.creativeReadFailures = 1
	httpSrv := srv.start()
	defer httpSrv.Close()
	p := testProvider(t, httpSrv)
	statePath := filepath.Join(t.TempDir(), "agoraform.state.json")
	st, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(resource.Address) (provider.Provider, error) { return p, nil }
	creative := creativeResource(t, "video", videoCreativeWithThumbnailHash(testThumbnailHash))

	_, err = apply.Run(context.Background(), []resource.Resource{creative}, lookup, st, io.Discard)
	var partial *apply.PartialApplyError
	if !errors.As(err, &partial) || partial.RemoteIdentity.ID != testCreativeID {
		t.Fatalf("error=%v, want partial apply with saved creative id", err)
	}
	assertPersistedFingerprint(t, statePath, creative.Address, thumbnailFingerprint(testThumbnailHash))

	st, err = state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apply.Run(context.Background(), []resource.Resource{creative}, lookup, st, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := srv.requestCount("POST", "/adcreatives"); got != 1 {
		t.Fatalf("creative POSTs=%d, want exactly one", got)
	}
	assertPersistedFingerprint(t, statePath, creative.Address, thumbnailFingerprint(testThumbnailHash))
}

func assertPersistedFingerprint(t *testing.T, path string, addr resource.Address, want string) {
	t.Helper()
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	id, ok, err := st.Identity(addr)
	if err != nil || !ok || id.ID != testCreativeID || id.Fingerprint != want {
		t.Fatalf("persisted identity=(%+v,%v,%v), want %s with fingerprint %q", id, ok, err, testCreativeID, want)
	}
}

func assertNoOpPlan(t *testing.T, path string, reader plan.Lookup, resources ...resource.Resource) {
	t.Helper()
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := plan.BuildWithState(context.Background(), resources, reader, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range got.Changes {
		if change.Action != plan.ActionUnchanged {
			t.Fatalf("change %s action=%s, want unchanged: %#v", change.Address, change.Action, change)
		}
	}
}
