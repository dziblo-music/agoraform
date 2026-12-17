package meta_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dziblo-music/agoraform/internal/resource"
	"github.com/dziblo-music/agoraform/providers/meta"
	"github.com/dziblo-music/agoraform/providers/meta/client"
)

const (
	testToken             = "EAAB-secret-conversion-token"
	testAccountID         = "123456789012345"
	testPixelID           = "111222333444555"
	testConvID            = "998877665544332"
	testCampaignID        = "777888999000111"
	testAdSetID           = "222333444555666"
	testCreativeID        = "333444555666777"
	testAdID              = "444555666777888"
	testAudienceIncludeID = "555666777888999"
	testAudienceExcludeID = "111000222333444"
	testInterestID        = "6003139266461"
)

type graphObject map[string]any

type audienceFailure struct {
	status int
	body   string
}

type graphServer struct {
	t *testing.T

	mu                      sync.Mutex
	currency                string
	pixels                  map[string]graphObject
	accountPixels           map[string]bool
	convs                   map[string]graphObject
	campaigns               map[string]graphObject
	adSets                  map[string]graphObject
	creatives               map[string]graphObject
	ads                     map[string]graphObject
	images                  map[string]graphObject // keyed by Meta image hash
	videos                  map[string]graphObject // keyed by Meta video id
	audiences               map[string]graphObject
	audienceFailures        map[string]audienceFailure
	interests               map[string]graphObject
	searchAuthFailure       bool
	searchPermissionFailure bool
	posts                   int
	deletes                 int
	requests                []string
	adSetCreateFailure      bool
	creativeCreateFailure   bool
	adCreateFailure         bool
	adRefreshFailures       int
	creativeReadFailures    int
	imageUploadFailure      bool
	videoUploadFailure      bool
	videoProcessingPolls    int
	videoStatusError        bool
	// staleCreativeReads is how many reads after a creative DELETE still
	// return the pre-delete object, as Meta sometimes does.
	staleCreativeReads int
	pendingCreativeDel map[string]bool
}

func newGraphServer(t *testing.T) *graphServer {
	t.Helper()
	return &graphServer{
		t:                t,
		currency:         "USD",
		pixels:           map[string]graphObject{},
		accountPixels:    map[string]bool{},
		convs:            map[string]graphObject{},
		campaigns:        map[string]graphObject{},
		adSets:           map[string]graphObject{},
		creatives:        map[string]graphObject{},
		ads:              map[string]graphObject{},
		images:           map[string]graphObject{},
		videos:           map[string]graphObject{},
		audiences:        map[string]graphObject{},
		audienceFailures: map[string]audienceFailure{},
		interests:        map[string]graphObject{},
	}
}

func (s *graphServer) seedAd(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id": id, "account_id": testAccountID, "adset_id": testAdSetID,
		"name": "Instagram Trial Ad", "status": "PAUSED", "configured_status": "PAUSED",
		"effective_status": "ADSET_PAUSED", "creative": graphObject{"id": testCreativeID},
	}
	for k, v := range fields {
		item[k] = v
	}
	s.ads[id] = item
}

func (s *graphServer) seedCreative(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id": id, "account_id": testAccountID, "name": "Instagram Creative", "status": "ACTIVE",
		"object_story_spec": graphObject{
			"page_id":           "123123123123123",
			"instagram_user_id": "456456456456456",
			"link_data": graphObject{
				"link": "https://example.com/trial", "message": "Start your trial today.",
				"name": "Try Sync Warehouse", "description": "Organize your sync catalog.",
				"image_hash":     "0123456789abcdef0123456789abcdef",
				"call_to_action": graphObject{"type": "LEARN_MORE", "value": graphObject{"link": "https://example.com/trial"}},
			},
		},
		"url_tags": "utm_source=meta&utm_campaign={{campaign.name}}&utm_content={{ad.name}}",
	}
	for k, v := range fields {
		item[k] = v
	}
	s.creatives[id] = item
}

func (s *graphServer) seedAdSet(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id": id, "account_id": testAccountID, "campaign_id": testCampaignID,
		"name": "Instagram", "status": "PAUSED", "configured_status": "PAUSED", "effective_status": "PAUSED",
		"billing_event": "IMPRESSIONS", "optimization_goal": "OFFSITE_CONVERSIONS",
		"bid_strategy": "LOWEST_COST_WITHOUT_CAP", "destination_type": "WEBSITE",
		"promoted_object": graphObject{"pixel_id": testPixelID, "custom_conversion_id": testConvID},
		"targeting":       graphObject{"geo_locations": graphObject{"countries": []string{"US"}}, "age_min": 18, "age_max": 65},
	}
	for k, v := range fields {
		item[k] = v
	}
	s.adSets[id] = item
}

func (s *graphServer) seedCampaign(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id": id, "account_id": testAccountID, "status": "PAUSED",
		"configured_status": "PAUSED", "effective_status": "PAUSED",
		"buying_type": "AUCTION", "special_ad_categories": []string{},
		"is_adset_budget_sharing_enabled": false,
	}
	for k, v := range fields {
		item[k] = v
	}
	s.campaigns[id] = item
}

func (s *graphServer) seedPixel(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pixels[id] = graphObject{"id": id, "name": name, "is_unavailable": false}
	s.accountPixels[id] = true
}

func (s *graphServer) seedForeignPixel(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pixels[id] = graphObject{"id": id, "name": name, "is_unavailable": false}
}

func (s *graphServer) seedConversion(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id":          id,
		"account_id":  testAccountID,
		"is_archived": false,
	}
	for k, v := range fields {
		item[k] = v
	}
	s.convs[id] = item
}

func (s *graphServer) seedAudience(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{"id": id, "account_id": testAccountID, "name": "Audience " + id, "subtype": "CUSTOM"}
	for k, v := range fields {
		item[k] = v
	}
	s.audiences[id] = item
}

func (s *graphServer) seedAudienceFailure(id string, status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audienceFailures[id] = audienceFailure{status: status, body: body}
}

func (s *graphServer) seedImage(hash string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{"hash": hash, "url": "https://example.com/image.jpg", "width": 1200, "height": 628, "name": "hero.jpg", "status": "ACTIVE"}
	for k, v := range fields {
		item[k] = v
	}
	s.images[hash] = item
}

func (s *graphServer) seedVideo(id string, fields graphObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := graphObject{
		"id": id, "title": "product-demo.mp4",
		"status": graphObject{"video_status": "ready", "processing_progress": 100, "processing_phase": graphObject{"status": "complete"}},
	}
	for k, v := range fields {
		item[k] = v
	}
	s.videos[id] = item
}

func (s *graphServer) seedInterest(id, name string, valid bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.interests[id] = graphObject{"id": id, "name": name, "valid": valid}
}

func (s *graphServer) audience(id string) graphObject {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.audiences[id]
}

func (s *graphServer) start() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(s.serve))
}

func (s *graphServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
		s.t.Errorf("Authorization = %q", got)
	}
	if strings.Contains(r.URL.RawQuery, "access_token") || strings.Contains(r.URL.RawQuery, testToken) {
		s.t.Errorf("token leaked in query %q", r.URL.RawQuery)
	}
	if !strings.HasPrefix(r.URL.Path, "/"+client.Version+"/") {
		http.NotFound(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/"+client.Version+"/")
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodGet && path == "me/permissions":
		s.writeList(w, []graphObject{{"permission": "ads_management", "status": "granted"}})
	case r.Method == http.MethodGet && path == "act_"+testAccountID:
		writeJSON(w, graphObject{"id": testAccountID, "account_status": 1, "currency": s.currency})
	case r.Method == http.MethodGet && path == "search":
		if s.searchAuthFailure {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"invalid token `+testToken+`","type":"OAuthException","code":190}}`)
			return
		}
		if s.searchPermissionFailure {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"message":"permission denied","code":200}}`)
			return
		}
		if r.URL.Query().Get("type") != "adinterestvalid" {
			http.Error(w, "unsupported search type", http.StatusBadRequest)
			return
		}
		var ids []string
		if raw := r.URL.Query().Get("interest_fbid_list"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &ids); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		data := make([]graphObject, 0, len(ids))
		for _, id := range ids {
			if interest, ok := s.interests[id]; ok {
				data = append(data, interest)
				continue
			}
			data = append(data, graphObject{"id": id, "valid": false})
		}
		s.writeList(w, data)
	case r.Method == http.MethodGet && path == "act_"+testAccountID+"/adspixels":
		s.writeList(w, s.accountPixelValues())
	case r.Method == http.MethodGet && path == "act_"+testAccountID+"/customconversions":
		s.writeList(w, mapsValues(s.convs))
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/customconversions":
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		id := testConvID
		item := graphObject{
			"id":                id,
			"account_id":        testAccountID,
			"name":              r.Form.Get("name"),
			"custom_event_type": r.Form.Get("custom_event_type"),
			"rule":              r.Form.Get("rule"),
			"pixel":             graphObject{"id": r.Form.Get("event_source_id")},
			"event_source_type": "pixel",
			"is_archived":       false,
		}
		if value := r.Form.Get("default_conversion_value"); value != "" {
			item["default_conversion_value"] = json.Number(value)
		}
		s.convs[id] = item
		_, _ = io.WriteString(w, `{"id":"`+id+`"}`)
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/campaigns":
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var categories []string
		if err := json.Unmarshal([]byte(r.Form.Get("special_ad_categories")), &categories); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := graphObject{
			"id": testCampaignID, "account_id": testAccountID, "name": r.Form.Get("name"),
			"objective": r.Form.Get("objective"), "status": r.Form.Get("status"),
			"configured_status": r.Form.Get("status"), "effective_status": r.Form.Get("status"),
			"buying_type": r.Form.Get("buying_type"), "special_ad_categories": categories,
		}
		if value := r.Form.Get("daily_budget"); value != "" {
			item["daily_budget"] = value
		}
		if value := r.Form.Get("lifetime_budget"); value != "" {
			item["lifetime_budget"] = value
		}
		if value := r.Form.Get("bid_strategy"); value != "" {
			item["bid_strategy"] = value
		}
		_, sharingSet := r.Form["is_adset_budget_sharing_enabled"]
		hasCampaignBudget := r.Form.Get("daily_budget") != "" || r.Form.Get("lifetime_budget") != ""
		if sharingSet == hasCampaignBudget {
			http.Error(w, "is_adset_budget_sharing_enabled must be explicit only for ad-set budgets", http.StatusBadRequest)
			return
		}
		if sharingSet {
			item["is_adset_budget_sharing_enabled"] = r.Form.Get("is_adset_budget_sharing_enabled") == "true"
		}
		s.campaigns[testCampaignID] = item
		_, _ = io.WriteString(w, `{"id":"`+testCampaignID+`"}`)
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/adsets":
		s.posts++
		if s.adSetCreateFailure {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary ad set failure","code":1,"is_transient":true}}`)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var promoted, targeting graphObject
		if err := json.Unmarshal([]byte(r.Form.Get("promoted_object")), &promoted); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal([]byte(r.Form.Get("targeting")), &targeting); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := graphObject{"id": testAdSetID, "account_id": testAccountID, "campaign_id": r.Form.Get("campaign_id"), "name": r.Form.Get("name"), "status": r.Form.Get("status"), "configured_status": r.Form.Get("status"), "effective_status": r.Form.Get("status"), "billing_event": r.Form.Get("billing_event"), "optimization_goal": r.Form.Get("optimization_goal"), "bid_strategy": r.Form.Get("bid_strategy"), "destination_type": r.Form.Get("destination_type"), "promoted_object": promoted, "targeting": targeting}
		for _, key := range []string{"daily_budget", "lifetime_budget", "start_time", "end_time", "bid_amount"} {
			if value := r.Form.Get(key); value != "" {
				item[key] = value
			}
		}
		s.adSets[testAdSetID] = item
		_, _ = io.WriteString(w, `{"id":"`+testAdSetID+`"}`)
	case r.Method == http.MethodGet && path == "act_"+testAccountID+"/adimages":
		var hashes []string
		if raw := r.URL.Query().Get("hashes"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &hashes); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		items := make([]graphObject, 0, len(s.images))
		if len(hashes) == 0 {
			items = mapsValues(s.images)
		} else {
			for _, hash := range hashes {
				if item := s.images[hash]; item != nil {
					items = append(items, item)
				}
			}
		}
		s.writeList(w, items)
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/adimages":
		s.posts++
		if s.imageUploadFailure {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary image upload failure","code":1,"is_transient":true}}`)
			return
		}
		hash := testImageHash
		if len(s.images) > 0 {
			// Use a variant hash when images already exist to avoid collision.
			hash = "aabbccdd11223344aabbccdd11223344"
		}
		filename := "test.jpg"
		if err := r.ParseMultipartForm(32 << 20); err == nil {
			if _, hdr, err := r.FormFile("filename"); err == nil && hdr != nil && hdr.Filename != "" {
				filename = hdr.Filename
			}
		}
		s.images[hash] = graphObject{"hash": hash, "url": "https://example.com/image.jpg", "width": 1200, "height": 628, "name": filename, "status": "ACTIVE"}
		writeJSON(w, map[string]any{"images": map[string]any{filename: graphObject{"hash": hash, "url": "https://example.com/image.jpg", "width": 1200, "height": 628}}})
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/advideos":
		s.posts++
		if s.videoUploadFailure {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary video upload failure","code":1,"is_transient":true}}`)
			return
		}
		s.videos[testVideoID] = graphObject{"id": testVideoID, "title": "product-demo.mp4", "status": graphObject{"video_status": "ready", "processing_progress": 100, "processing_phase": graphObject{"status": "complete"}}}
		_, _ = io.WriteString(w, `{"id":"`+testVideoID+`"}`)
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/adcreatives":
		s.posts++
		if s.creativeCreateFailure {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary creative failure","code":1,"is_transient":true}}`)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var story graphObject
		if err := json.Unmarshal([]byte(r.Form.Get("object_story_spec")), &story); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.creatives[testCreativeID] = graphObject{
			"id": testCreativeID, "account_id": testAccountID, "name": r.Form.Get("name"),
			"status": "ACTIVE", "object_story_spec": story, "url_tags": r.Form.Get("url_tags"),
		}
		_, _ = io.WriteString(w, `{"id":"`+testCreativeID+`"}`)
	case r.Method == http.MethodPost && path == "act_"+testAccountID+"/ads":
		s.posts++
		if s.adCreateFailure {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary ad failure","code":1,"is_transient":true}}`)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var creative graphObject
		if err := json.Unmarshal([]byte(r.Form.Get("creative")), &creative); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.ads[testAdID] = graphObject{
			"id": testAdID, "account_id": testAccountID, "adset_id": r.Form.Get("adset_id"),
			"name": r.Form.Get("name"), "status": r.Form.Get("status"),
			"configured_status": r.Form.Get("status"), "effective_status": r.Form.Get("status"),
			"creative": graphObject{"id": creative["creative_id"]},
		}
		_, _ = io.WriteString(w, `{"id":"`+testAdID+`"}`)
	case r.Method == http.MethodGet && s.pixels[path] != nil:
		if strings.Contains(r.URL.Query().Get("fields"), "code") {
			s.t.Errorf("pixel read requested secret-bearing code field")
		}
		writeJSON(w, s.pixels[path])
	case r.Method == http.MethodGet && s.convs[path] != nil:
		writeJSON(w, s.convs[path])
	case r.Method == http.MethodGet && s.campaigns[path] != nil:
		writeJSON(w, s.campaigns[path])
	case r.Method == http.MethodGet && s.adSets[path] != nil:
		writeJSON(w, s.adSets[path])
	case r.Method == http.MethodGet && path == testVideoID && r.URL.Query().Get("fields") == "thumbnails":
		writeJSON(w, graphObject{"thumbnails": graphObject{"data": []graphObject{
			{"uri": "https://example.com/video-thumbnail.jpg", "is_preferred": true},
		}}})
	case r.Method == http.MethodGet && s.videos[path] != nil:
		if s.videoStatusError {
			writeJSON(w, graphObject{
				"id": path, "title": "product-demo.mp4",
				"status": graphObject{"video_status": "error", "processing_progress": 0},
			})
			return
		}
		if s.videoProcessingPolls > 0 {
			s.videoProcessingPolls--
			writeJSON(w, graphObject{
				"id": path, "title": "product-demo.mp4",
				"status": graphObject{"video_status": "processing", "processing_progress": 40, "processing_phase": graphObject{"status": "active"}},
			})
			return
		}
		writeJSON(w, s.videos[path])
	case r.Method == http.MethodGet && s.creatives[path] != nil:
		if s.creativeReadFailures > 0 {
			s.creativeReadFailures--
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary creative read failure","code":1,"is_transient":true}}`)
			return
		}
		if s.pendingCreativeDel[path] {
			if s.staleCreativeReads > 0 {
				s.staleCreativeReads--
			} else {
				s.creatives[path]["status"] = "DELETED"
				delete(s.pendingCreativeDel, path)
			}
		}
		writeJSON(w, s.creatives[path])
	case r.Method == http.MethodGet && s.ads[path] != nil:
		if s.adRefreshFailures > 0 {
			s.adRefreshFailures--
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"temporary ad refresh failure","code":1,"is_transient":true}}`)
			return
		}
		writeJSON(w, s.ads[path])
	case r.Method == http.MethodGet && s.audienceFailures[path].status != 0:
		failure := s.audienceFailures[path]
		w.WriteHeader(failure.status)
		_, _ = io.WriteString(w, failure.body)
	case r.Method == http.MethodGet && s.audiences[path] != nil:
		if fields := r.URL.Query().Get("fields"); fields != "id,name,subtype" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"unsupported custom audience fields","code":100}}`)
			return
		}
		writeJSON(w, s.audiences[path])
	case r.Method == http.MethodPost && s.convs[path] != nil:
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := s.convs[path]
		if name := r.Form.Get("name"); name != "" {
			item["name"] = name
		}
		if value := r.Form.Get("default_conversion_value"); value != "" {
			item["default_conversion_value"] = value
		}
		s.convs[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && s.campaigns[path] != nil:
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := s.campaigns[path]
		for formKey, itemKey := range map[string]string{"name": "name", "status": "status", "daily_budget": "daily_budget", "lifetime_budget": "lifetime_budget", "bid_strategy": "bid_strategy"} {
			if value := r.Form.Get(formKey); value != "" {
				item[itemKey] = value
				if formKey == "status" {
					item["configured_status"] = value
					item["effective_status"] = value
				}
			}
		}
		if value := r.Form.Get("special_ad_categories"); value != "" {
			var categories []string
			if err := json.Unmarshal([]byte(value), &categories); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			item["special_ad_categories"] = categories
		}
		if values, ok := r.Form["is_adset_budget_sharing_enabled"]; ok && len(values) > 0 {
			item["is_adset_budget_sharing_enabled"] = values[0] == "true"
		}
		s.campaigns[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && s.adSets[path] != nil:
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := s.adSets[path]
		for _, key := range []string{"name", "status", "daily_budget", "lifetime_budget", "end_time", "bid_strategy", "bid_amount"} {
			if value := r.Form.Get(key); value != "" {
				item[key] = value
				if key == "status" {
					item["configured_status"] = value
					item["effective_status"] = value
				}
			}
		}
		if value := r.Form.Get("targeting"); value != "" {
			var targeting graphObject
			if err := json.Unmarshal([]byte(value), &targeting); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			item["targeting"] = targeting
		}
		s.adSets[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && s.creatives[path] != nil:
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := s.creatives[path]
		if name := r.Form.Get("name"); name != "" {
			item["name"] = name
		}
		s.creatives[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && s.ads[path] != nil:
		s.posts++
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item := s.ads[path]
		for _, key := range []string{"name", "status"} {
			if value := r.Form.Get(key); value != "" {
				item[key] = value
				if key == "status" {
					item["configured_status"] = value
					item["effective_status"] = value
				}
			}
		}
		if value := r.Form.Get("creative"); value != "" {
			var creative graphObject
			if err := json.Unmarshal([]byte(value), &creative); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			item["creative"] = graphObject{"id": creative["creative_id"]}
		}
		s.ads[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.convs[path] != nil:
		s.deletes++
		item := s.convs[path]
		item["is_archived"] = true
		s.convs[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.campaigns[path] != nil:
		s.deletes++
		item := s.campaigns[path]
		item["status"] = "DELETED"
		item["configured_status"] = "DELETED"
		item["effective_status"] = "DELETED"
		s.campaigns[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.adSets[path] != nil:
		s.deletes++
		item := s.adSets[path]
		item["status"] = "DELETED"
		item["configured_status"] = "DELETED"
		item["effective_status"] = "DELETED"
		s.adSets[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.creatives[path] != nil:
		s.deletes++
		if s.staleCreativeReads > 0 {
			if s.pendingCreativeDel == nil {
				s.pendingCreativeDel = map[string]bool{}
			}
			s.pendingCreativeDel[path] = true
			_, _ = io.WriteString(w, `{"success":true}`)
			return
		}
		item := s.creatives[path]
		item["status"] = "DELETED"
		s.creatives[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.videos[path] != nil:
		s.deletes++
		delete(s.videos, path)
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodDelete && s.ads[path] != nil:
		s.deletes++
		item := s.ads[path]
		item["status"] = "DELETED"
		item["configured_status"] = "DELETED"
		item["effective_status"] = "DELETED"
		s.ads[path] = item
		_, _ = io.WriteString(w, `{"success":true}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"Unsupported get request","code":803}}`)
	}
}

func (s *graphServer) accountPixelValues() []graphObject {
	out := make([]graphObject, 0, len(s.accountPixels))
	for id := range s.accountPixels {
		if item := s.pixels[id]; item != nil {
			out = append(out, item)
		}
	}
	return out
}

func (s *graphServer) writeList(w http.ResponseWriter, items []graphObject) {
	writeJSON(w, map[string]any{"data": items})
}

// campaignField and adSetField expose the stored provider-native value so
// tests can assert the exact minimum-denomination amount Meta received.
func (s *graphServer) campaignField(id, field string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.campaigns[id][field]
}

// setAdSetTargetingField changes one targeting key of a seeded ad set, as if
// it had been edited outside Agoraform.
func (s *graphServer) setAdSetTargetingField(id, key string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.adSets[id]["targeting"].(graphObject)[key] = value
}

func (s *graphServer) adSetField(id, field string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adSets[id][field]
}

// requestCount reports how many requests ended with suffix, such as the ad
// account node read used for the account currency.
func (s *graphServer) requestCount(method, suffix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, entry := range s.requests {
		if strings.HasPrefix(entry, method+" ") && strings.HasSuffix(entry, suffix) {
			count++
		}
	}
	return count
}

func (s *graphServer) mutationCounts() (posts, deletes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.posts, s.deletes
}

func (s *graphServer) recordedRequests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.requests))
	copy(out, s.requests)
	return out
}

func mapsValues(in map[string]graphObject) []graphObject {
	out := make([]graphObject, 0, len(in))
	for _, item := range in {
		out = append(out, item)
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

func testProvider(t *testing.T, server *httptest.Server) *meta.Provider {
	t.Helper()
	return meta.NewWithHTTPClient(meta.Config{
		AccessToken:   testToken,
		AdAccountID:   testAccountID,
		BaseURL:       server.URL,
		Timeout:       time.Second,
		UploadTimeout: time.Second,
	}, server.Client())
}

func imageAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.image." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func videoAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.video." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func imageResource(t *testing.T, name string) resource.Resource {
	t.Helper()
	return imageResourceFrom(t, name, localJPEG(t, name+".jpg", 64, 64))
}

func pixelAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.pixel." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func conversionAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.custom_conversion." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func campaignAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.campaign." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func campaignResource(t *testing.T, name string, attrs resource.Attributes) resource.Resource {
	t.Helper()
	return resource.Resource{Address: campaignAddress(t, name), Attributes: attrs}
}

func adSetAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.ad_set." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func adSetResource(t *testing.T, name string, attrs resource.Attributes) resource.Resource {
	t.Helper()
	return resource.Resource{Address: adSetAddress(t, name), Attributes: attrs}
}

func creativeAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.ad_creative." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func creativeResource(t *testing.T, name string, attrs resource.Attributes) resource.Resource {
	t.Helper()
	return resource.Resource{Address: creativeAddress(t, name), Attributes: attrs}
}

func adAddress(t *testing.T, name string) resource.Address {
	t.Helper()
	addr, err := resource.ParseAddress("meta.ad." + name)
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func adResource(t *testing.T, name string, attrs resource.Attributes) resource.Resource {
	t.Helper()
	return resource.Resource{Address: adAddress(t, name), Attributes: attrs}
}

func standardCampaignAttrs() resource.Attributes {
	return resource.Attributes{
		meta.AttrName: "Acquisition", meta.AttrObjective: "OUTCOME_SALES",
		meta.AttrSpecialAdCategories: []any{},
	}
}

func pixelResource(t *testing.T, name string) resource.Resource {
	t.Helper()
	return resource.Resource{
		Address:    pixelAddress(t, name),
		Attributes: resource.Attributes{meta.AttrName: "Website"},
	}
}

func conversionResource(t *testing.T, name string, attrs resource.Attributes) resource.Resource {
	t.Helper()
	if attrs == nil {
		attrs = resource.Attributes{}
	}
	return resource.Resource{Address: conversionAddress(t, name), Attributes: attrs}
}

func websiteRule() map[string]any {
	return map[string]any{
		"and": []any{
			map[string]any{"event": map[string]any{"eq": "StartTrial"}},
		},
	}
}

func websiteConversionAttrs(t *testing.T) resource.Attributes {
	t.Helper()
	return resource.Attributes{
		meta.AttrName:      "Trial Started",
		meta.AttrEventType: "START_TRIAL",
		meta.AttrRule:      websiteRule(),
		meta.AttrPixel:     resource.Ref{Address: pixelAddress(t, "website")},
	}
}

type staticCatalog map[string]resource.Address

func (c staticCatalog) AddressByRemoteID(providerName, resourceType, remoteID string) (resource.Address, bool, error) {
	addr, ok := c[providerName+"/"+resourceType+"/"+remoteID]
	return addr, ok, nil
}
