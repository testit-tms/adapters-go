package syncstorage

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

const releasesAPIURL = "https://api.github.com/repos/testit-tms/sync-storage-public/releases?per_page=100"

type ghRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// resolveLatest returns newest tag on the floor's major.minor + channel; floor itself on failure.
func resolveLatest(floorConstraint string) string {
	floor, err := parseVersionConstraint(floorConstraint)
	if err != nil {
		return floorConstraint
	}
	tags, err := fetchReleaseTags()
	if err != nil {
		return floor.normalizedTag()
	}
	if selected := selectLatest(floor, tags); selected != "" {
		return selected
	}
	return floor.normalizedTag()
}

// selectLatest is pure selection for tests. Empty string if nothing matches.
func selectLatest(floor versionConstraint, tags []string) string {
	var best *versionConstraint
	for _, tag := range tags {
		candidate, err := parseVersionConstraint(tag)
		if err != nil {
			continue
		}
		if !floor.matchesChannel(candidate) || !floor.sameMinorLine(candidate) {
			continue
		}
		if compareSemver(candidate, floor) < 0 {
			continue
		}
		if best == nil || compareSemver(candidate, *best) > 0 {
			c := candidate
			best = &c
		}
	}
	if best == nil {
		return ""
	}
	return best.normalizedTag()
}

func fetchReleaseTags() ([]string, error) {
	req, err := http.NewRequest(http.MethodGet, releasesAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "testit-go-adapter")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else if token := os.Getenv("GH_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub releases API HTTP %d", resp.StatusCode)
	}
	var payload []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	tags := make([]string, 0, len(payload))
	for _, n := range payload {
		if n.Draft || n.Prerelease || n.TagName == "" {
			continue
		}
		tags = append(tags, n.TagName)
	}
	return tags, nil
}
