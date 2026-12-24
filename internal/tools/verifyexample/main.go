// Command verifyexample prepares or checks a private, offline verification copy.
// It never loads provider settings or invokes a provider operation.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dziblo-music/agoraform/internal/graph"
	"github.com/dziblo-music/agoraform/internal/manifest"
	"gopkg.in/yaml.v3"
)

func main() {
	// Suppress flag and parser diagnostics that could echo private input.
	flag.CommandLine = flag.NewFlagSet("verifyexample", flag.ContinueOnError)
	flag.CommandLine.SetOutput(io.Discard)
	dir := flag.String("dir", "", "private destination")
	input := flag.String("values", "", "private substitutions")
	variant := flag.String("variant", "base", "example variant")
	check := flag.Bool("check", false, "check an existing copy")
	if flag.CommandLine.Parse(os.Args[1:]) != nil || flag.NArg() != 0 || !outside(*dir) || !outside(*input) {
		fmt.Fprintln(os.Stderr, "Run from repository root with -dir and -values outside the checkout, optional -variant and -check.")
		os.Exit(2)
	}
	data, err := os.ReadFile(*input)
	if err != nil {
		fail("Cannot read substitutions.")
	}
	rev, err := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		fail("Cannot resolve committed example.")
	}
	head := strings.TrimSpace(string(rev))
	read := func(name string) ([]byte, error) {
		return exec.Command("git", "show", head+":examples/paid-acquisition/"+name).Output()
	}
	files, changes, err := assemble(read, *variant, data)
	if err != nil {
		fail("Invalid substitutions, variant or committed example.")
	}
	if !*check {
		if err := writeCopy(*dir, files); err != nil {
			fail("Cannot create fresh private copy. Discard any partial output.")
		}
	}
	if err := verify(*dir, files); err != nil {
		fail("Verification failed. Do not use this copy.")
	}
	fmt.Println("Verified against", head)
	for _, field := range changes {
		fmt.Println("changed", field, "(redacted)")
	}
}

func fail(message string) { fmt.Fprintln(os.Stderr, message); os.Exit(1) }

func outside(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return false
	}
	if _, err := os.Stat(".git"); err != nil {
		return false
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return false
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	rel, err := filepath.Rel(root, filepath.Join(parent, filepath.Base(path)))
	return err == nil && !filepath.IsLocal(rel)
}

var invalid = errors.New("invalid verification input")

func substitutions(data []byte, external bool) (map[string]string, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if dec.Decode(&doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || dec.Decode(new(yaml.Node)) != io.EOF {
		return nil, invalid
	}
	ids := regexp.MustCompile("^[1-9][0-9]{0,19}$")
	rules := map[string]*regexp.Regexp{
		"pageId":          ids,
		"instagramUserId": ids,
		"siteId":          regexp.MustCompile("^[1-9][0-9]{0,8}$"),
		"matomoUrl":       regexp.MustCompile("^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9_.-]+)*/?$"),
	}
	if external {
		rules["audienceId"] = ids
		rules["imageHash"] = regexp.MustCompile("^[a-fA-F0-9]{32}$")
	}
	values := map[string]string{}
	nodes := doc.Content[0].Content
	for i := 0; i < len(nodes); i += 2 {
		key, val := nodes[i].Value, nodes[i+1]
		rule, ok := rules[key]
		if !ok || nodes[i].Kind != yaml.ScalarNode || values[key] != "" || val.Kind != yaml.ScalarNode || !rule.MatchString(val.Value) {
			return nil, invalid
		}
		values[key] = val.Value
	}
	u, err := url.Parse(values["matomoUrl"])
	if len(values) != len(rules) || err != nil || u.Hostname() == "" || strings.Contains(u.Hostname(), "..") {
		return nil, invalid
	}
	// Allow dotted installation names without accepting relative path segments.
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, invalid
		}
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return nil, invalid
		}
	}
	return values, nil
}

func assemble(read func(string) ([]byte, error), variant string, data []byte) (map[string][]byte, []string, error) {
	values, err := substitutions(data, variant == "meta-external")
	if err != nil {
		return nil, nil, err
	}
	sources := map[string]string{}
	switch variant {
	case "base":
	case "googleads-images":
		sources["googleads.agoraform.yaml"] = "variants/googleads-images.agoraform.yaml"
	case "meta-external":
		sources["meta.agoraform.yaml"] = "variants/meta-external.agoraform.yaml"
	default:
		return nil, nil, invalid
	}
	files := map[string][]byte{}
	var changes []string
	for _, name := range []string{
		"providers.agoraform.yaml", "matomo.agoraform.yaml",
		"googleads.agoraform.yaml", "meta.agoraform.yaml",
		"assets/plan.png", "assets/team.png", "assets/demo.mp4",
	} {
		source := sources[name]
		if source == "" {
			source = name
		}
		b, err := read(source)
		if err != nil {
			return nil, nil, err
		}
		if name == "matomo.agoraform.yaml" || name == "meta.agoraform.yaml" {
			var fields []string
			b, fields, err = patch(b, values)
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, fields...)
		}
		files[name] = b
	}
	sort.Strings(changes)
	return files, changes, nil
}

// Use YAML locations to edit only the approved scalar tokens. Preserve every
// other byte, including comments, ordering, and all serving statuses.
func patch(src []byte, values map[string]string) ([]byte, []string, error) {
	var doc struct {
		Resources []struct {
			Address    string
			Attributes map[string]yaml.Node
		}
	}
	if yaml.Unmarshal(src, &doc) != nil {
		return nil, nil, invalid
	}
	lines := strings.Split(string(src), "\n")
	var changes []string
	for _, r := range doc.Resources {
		fields := map[string]yaml.Node{}
		switch r.Address {
		case "matomo.variable.config":
			fields["siteId"] = r.Attributes["siteId"]
			fields["matomoUrl"] = r.Attributes["matomoUrl"]
		case "meta.ad_creative.plan", "meta.ad_creative.team", "meta.ad_creative.demo", "meta.ad_creative.trial":
			fields["pageId"] = r.Attributes["pageId"]
			fields["instagramUserId"] = r.Attributes["instagramUserId"]
			if r.Address == "meta.ad_creative.trial" && values["imageHash"] != "" {
				fields["imageHash"] = r.Attributes["imageHash"]
			}
		case "meta.ad_set.instagram_trial":
			if values["audienceId"] != "" {
				var target struct {
					Excluded []struct{ ID yaml.Node } `yaml:"excludedCustomAudiences"`
				}
				node := r.Attributes["targeting"]
				if node.Decode(&target) != nil || len(target.Excluded) != 1 {
					return nil, nil, invalid
				}
				fields["audienceId"] = target.Excluded[0].ID
			}
		}
		for key, node := range fields {
			if node.Kind != yaml.ScalarNode || node.Line < 1 || node.Column < 1 || values[key] == "" {
				return nil, nil, invalid
			}
			line := lines[node.Line-1]
			old := node.Value
			if node.Style == yaml.SingleQuotedStyle {
				old = "'" + old + "'"
			}
			if node.Column-1 > len(line) || line[node.Column-1:] != old {
				return nil, nil, invalid
			}
			next := values[key]
			if key != "siteId" {
				next = "'" + next + "'"
			}
			if node.Value != values[key] {
				changes = append(changes, r.Address+"."+key)
				lines[node.Line-1] = line[:node.Column-1] + next
			}
		}
	}
	return []byte(strings.Join(lines, "\n")), changes, nil
}

func writeCopy(dir string, files map[string][]byte) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0700); err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			return err
		}
	}
	return nil
}

func verify(dir string, files map[string][]byte) error {
	seen := 0
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (name == "." || name == "assets") {
			return nil
		}
		// Apply stores identity state alongside the manifest. Never read it.
		if name == "agoraform.state.json" && d.Type().IsRegular() {
			return nil
		}
		expected, ok := files[name]
		if !ok || !d.Type().IsRegular() {
			return invalid
		}
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(got, expected) {
			return invalid
		}
		seen++
		return nil
	})
	if err != nil || seen != len(files) {
		return invalid
	}
	m, err := manifest.Load(dir)
	if err != nil {
		return invalid
	}
	if _, err := graph.Build(m.Resources); err != nil {
		return invalid
	}
	for _, r := range m.Resources {
		switch r.Address.Provider + "." + r.Address.Type {
		case "googleads.campaign", "googleads.ad_group", "googleads.keyword", "googleads.responsive_search_ad", "meta.campaign", "meta.ad_set", "meta.ad":
			if r.Attributes["status"] != "PAUSED" {
				return invalid
			}
		}
	}
	return nil
}
