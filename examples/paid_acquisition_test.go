package examples_test

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/dziblo-music/agoraform/internal/cli"
	"github.com/dziblo-music/agoraform/internal/graph"
	"github.com/dziblo-music/agoraform/internal/manifest"
	"github.com/dziblo-music/agoraform/internal/provider"
	"github.com/dziblo-music/agoraform/providers/googleads"
	"github.com/dziblo-music/agoraform/providers/matomo"
	"github.com/dziblo-music/agoraform/providers/meta"
)

// Replace only the network probes. Keep the real CLI, output schemas,
// configuration, resource validators and cross-resource checks.
type offlineGoogle struct{ *googleads.Provider }
type offlineMeta struct{ *meta.Provider }
type offlineMatomo struct{ *matomo.Provider }

func (offlineGoogle) CheckConnection(context.Context) error { return nil }
func (offlineMeta) CheckConnection(context.Context) error   { return nil }
func (offlineMatomo) CheckConnection(context.Context) error { return nil }

type blockedHTTP struct{ t *testing.T }

func (b blockedHTTP) RoundTrip(*http.Request) (*http.Response, error) {
	b.t.Error("unexpected HTTP request during offline validation")
	return nil, errors.New("HTTP blocked")
}

func validatePaidExample(t *testing.T, m *manifest.Manifest, _ string) {
	reg := provider.NewRegistry()
	client := &http.Client{Transport: blockedHTTP{t}}
	for _, p := range []provider.Provider{
		offlineGoogle{googleads.NewWithHTTPClient(googleads.Config{CustomerID: "1234567890"}, client)},
		offlineMeta{meta.NewWithHTTPClient(meta.Config{AdAccountID: "act_123456789012345"}, client)},
		offlineMatomo{matomo.NewWithHTTPClient(matomo.Config{BaseURL: "https://matomo.example.com", SiteID: "1", TokenAuth: "dummy"}, client)},
	} {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}

	streams := cli.IOStreams{In: strings.NewReader(""), Out: io.Discard, ErrOut: io.Discard}
	if cli.ExecuteWithRegistry(streams, []string{"validate", m.BaseDir}, reg) != cli.ExitOK {
		t.Fatal("offline CLI validation failed")
	}
}

func forPaidExamples(t *testing.T, check func(*testing.T, *manifest.Manifest, string)) {
	for _, variant := range []string{"base", "googleads-images", "meta-external"} {
		t.Run("paid-acquisition/"+variant, func(t *testing.T) {
			dir := "paid-acquisition"
			if variant != "base" {
				tmp := t.TempDir()
				if err := os.CopyFS(tmp, os.DirFS(dir)); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(filepath.Join(dir, "variants", variant+".agoraform.yaml"))
				if err != nil {
					t.Fatal(err)
				}
				provider, _, _ := strings.Cut(variant, "-")
				if err := os.WriteFile(filepath.Join(tmp, provider+".agoraform.yaml"), data, 0600); err != nil {
					t.Fatal(err)
				}
				dir = tmp
			}
			m, err := manifest.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			check(t, m, variant)
		})
	}
}

var paidDir = flag.String("paid-dir", "", "also validate this guarded private directory")
var paidVariant = flag.String("paid-variant", "base", "variant for the private directory")

func TestPaidAcquisitionGraph(t *testing.T) {
	forPaidExamples(t, func(t *testing.T, m *manifest.Manifest, variant string) { checkPaidGraph(t, m, variant, false) })
	if *paidDir != "" {
		t.Run("guarded-copy", func(t *testing.T) {
			m, err := manifest.Load(*paidDir)
			if err != nil {
				t.Fatal("cannot load private copy")
			}
			validatePaidExample(t, m, *paidVariant)
			checkPaidGraph(t, m, *paidVariant, true)
		})
	}
}

func checkPaidGraph(t *testing.T, m *manifest.Manifest, variant string, private bool) {
	if _, err := graph.Build(m.Resources); err != nil {
		t.Fatal(err)
	}
	assertMatomoPublication(t, m)
	if filepath.Clean(m.Assets.Root) != "assets" {
		t.Fatal("expected local assets root")
	}
	byType := resourcesByProviderType(m.Resources)
	for kind, count := range map[string]int{
		"matomo.container": 1, "matomo.goal": 2, "matomo.variable": 3, "matomo.trigger": 6, "matomo.tag": 7,
		"googleads.conversion_action": 1, "googleads.customer_conversion_goal": 1, "googleads.campaign_conversion_goal": 1,
		"googleads.campaign_budget": 1, "googleads.campaign": 1, "googleads.campaign_language": 1, "googleads.campaign_location": 1,
		"googleads.campaign_negative_keyword": 3, "googleads.ad_group": 3, "googleads.keyword": 6, "googleads.responsive_search_ad": 3,
		"meta.pixel": 1, "meta.custom_conversion": 1, "meta.campaign": 1, "meta.ad_set": 1, "meta.image": 2, "meta.video": 1, "meta.ad": 4, "meta.ad_creative": 4,
	} {
		if len(byType[kind]) != count {
			t.Fatalf("want %d %s", count, kind)
		}
	}
	for _, kind := range []string{"googleads.campaign", "googleads.ad_group", "googleads.keyword", "googleads.responsive_search_ad", "meta.campaign", "meta.ad_set", "meta.ad"} {
		for _, r := range byType[kind] {
			requireStatus(t, r, "PAUSED")
		}
	}
	attr := func(addr, key string, want any) {
		t.Helper()
		if !reflect.DeepEqual(resourceByAddress(t, m.Resources, addr).Attributes[key], want) {
			t.Errorf("%s unexpected or missing %s", addr, key)
		}
	}
	edge := func(addr, key, target string) {
		t.Helper()
		if requireRef(t, resourceByAddress(t, m.Resources, addr), key) != target {
			t.Errorf("%s %s must reference %s", addr, key, target)
		}
	}
	media := func(addr, file string) {
		t.Helper()
		a := resourceByAddress(t, m.Resources, addr).LocalAsset
		if a == nil || a.Path != file || a.Size <= 0 {
			t.Fatalf("%s expected managed %s", addr, file)
		}
	}
	edge("matomo.variable.config", "userId", "matomo.variable.user_id")
	attr("matomo.variable.user_id", "key", "userId")
	for name, event := range map[string]string{"initial": "pageView", "route": "historyChange", "signup_started": "signupStarted", "trial_started": "trialStarted", "activated": "activated", "subscription_started": "subscriptionStarted"} {
		tag, trigger := "matomo.tag."+name, "matomo.trigger."+name
		edge(tag, "trigger", trigger)
		edge(tag, "matomoConfiguration", "matomo.variable.config")
		if name == "initial" || name == "route" {
			attr(trigger, "type", event)
			attr(tag, "trackingType", "pageview")
		} else {
			attr(trigger, "event", event)
			attr(tag, "eventAction", event)
		}
		if name == "trial_started" || name == "subscription_started" {
			attr("matomo.goal."+name, "pattern", event)
		}
	}
	const action = "googleads.conversion_action.trial_started"
	const conversion = "matomo.tag.google_ads_trial_started"
	for _, output := range []string{"conversionId", "conversionLabel"} {
		requireOutputRef(t, resourceByAddress(t, m.Resources, conversion), output, action, output)
	}
	edge(conversion, "trigger", "matomo.trigger.trial_started")
	edge(conversion, "conversionTransactionId", "matomo.variable.trial_id")
	attr(action, "category", "SIGNUP")
	for _, kind := range []string{"googleads.customer_conversion_goal", "googleads.campaign_conversion_goal"} {
		edge(byType[kind][0].Address.String(), "conversionAction", action)
	}
	const campaign = "googleads.campaign.search_acquisition"
	edge(campaign, "budget", "googleads.campaign_budget.search_acquisition")
	attr(campaign, "network", map[string]any{"googleSearch": true, "searchNetwork": false, "partnerSearchNetwork": false, "contentNetwork": false})
	attr(campaign, "finalUrlSuffix", "utm_source=google&utm_medium=cpc&utm_campaign={campaignid}&utm_content={creative}")
	for _, kind := range []string{"googleads.campaign_location", "googleads.campaign_language", "googleads.campaign_negative_keyword", "googleads.campaign_conversion_goal", "googleads.ad_group", "googleads.campaign_asset"} {
		for _, r := range byType[kind] {
			edge(r.Address.String(), "campaign", campaign)
		}
	}
	for _, g := range byType["googleads.ad_group"] {
		edge("googleads.responsive_search_ad."+g.Address.Name, "adGroup", g.Address.String())
		for _, match := range []string{"exact", "phrase"} {
			kw := "googleads.keyword." + g.Address.Name + "_" + match
			edge(kw, "adGroup", g.Address.String())
			attr(kw, "matchType", strings.ToUpper(match))
		}
	}
	fields := map[string]int{"SITELINK": 4, "CALLOUT": 4}
	if variant == "googleads-images" {
		fields["AD_IMAGE"] = 1
		fields["BUSINESS_LOGO"] = 1
		fields["BUSINESS_NAME"] = 1
		media("googleads.asset.plan", "plan.png")
		media("googleads.asset.team", "team.png")
	}
	for _, link := range byType["googleads.campaign_asset"] {
		asset := "googleads.asset." + link.Address.Name
		edge(link.Address.String(), "asset", asset)
		field, _ := link.Attributes["fieldType"].(string)
		fields[field]--
		kind := field
		switch field {
		case "AD_IMAGE", "BUSINESS_LOGO":
			kind = "IMAGE"
		case "BUSINESS_NAME":
			kind = "TEXT"
		}
		attr(asset, "type", kind)
	}
	for field, remaining := range fields {
		if remaining != 0 {
			t.Errorf("unexpected link count for %s", field)
		}
	}
	const set = "meta.ad_set.instagram_trial"
	edge(set, "campaign", "meta.campaign.website_acquisition")
	edge(set, "pixel", "meta.pixel.website")
	edge(set, "customConversion", "meta.custom_conversion.trial_started")
	edge("meta.custom_conversion.trial_started", "pixel", "meta.pixel.website")
	attr(set, "optimizationGoal", "OFFSITE_CONVERSIONS")
	attr(set, "startTime", "2030-04-01T00:00:00Z")
	attr(set, "endTime", "2030-05-01T00:00:00Z")
	target := map[string]any{"countries": []any{"US"}, "publisherPlatforms": []any{"INSTAGRAM"}, "instagramPositions": []any{"FEED", "STORIES", "REELS"}}
	// The guard compares substituted values to the private inputs. Check
	// public placeholders only in the committed examples.

	if variant == "meta-external" && private {
		targeting, _ := resourceByAddress(t, m.Resources, set).Attributes["targeting"].(map[string]any)
		audiences, _ := targeting["excludedCustomAudiences"].([]any)
		if len(audiences) != 1 {
			t.Fatal("missing audience exclusion")
		}
		audience, _ := audiences[0].(map[string]any)
		id, _ := audience["id"].(string)
		if id == "" {
			t.Fatal("missing audience ID")
		}
		target["excludedCustomAudiences"] = []any{map[string]any{"id": id}}
	} else if variant == "meta-external" {
		target["excludedCustomAudiences"] = []any{map[string]any{"id": "3"}}
	}
	attr(set, "targeting", target)
	media("meta.image.plan", "plan.png")
	media("meta.image.team", "team.png")
	media("meta.video.demo", "demo.mp4")
	for _, name := range []string{"plan", "team", "demo", "trial"} {
		ad, creative := "meta.ad."+name, "meta.ad_creative."+name
		edge(ad, "adSet", set)
		edge(ad, "creative", creative)
		if !private {
			attr(creative, "pageId", "1")
			attr(creative, "instagramUserId", "2")
		}
		attr(creative, "urlTags", "utm_source=meta&utm_medium=paid_social&utm_campaign={{campaign.name}}&utm_content={{ad.name}}")
		switch {
		case name == "demo":
			edge(creative, "video", "meta.video.demo")
			edge(creative, "thumbnail", "meta.image.team")
		case name == "trial" && variant == "meta-external":
			if !private {
				attr(creative, "imageHash", strings.Repeat("a", 32))
			} else if resourceByAddress(t, m.Resources, creative).Attributes["imageHash"] == nil {
				t.Fatal("missing external image")
			}
		case name == "trial":
			edge(creative, "image", "meta.image.plan")
		default:
			edge(creative, "image", "meta.image."+name)
		}
	}
}

func TestPaidExamplePlaceholders(t *testing.T) {
	suspicious := regexp.MustCompile("(?i)[0-9]{6,}|token|password|secret|api[_-]?key|act_[0-9]|@")
	err := filepath.WalkDir("paid-acquisition", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if suspicious.Match(data) {
			t.Errorf("check placeholders in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
