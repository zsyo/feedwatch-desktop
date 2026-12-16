package config

import "testing"

func TestEffectiveReleaseScope(t *testing.T) {
	cases := []struct {
		name string
		repo RepoConfig
		want string
	}{
		{"github default", RepoConfig{Type: "github"}, ReleaseScopeStable},
		{"github explicit", RepoConfig{Type: "github", ReleaseScope: ReleaseScopePrerelease}, ReleaseScopePrerelease},
		{"atom legacy stable", RepoConfig{Type: "atom", Filter: FilterConfig{StableOnly: true}}, ReleaseScopeStable},
		{"atom legacy all", RepoConfig{Type: "atom"}, ReleaseScopeAll},
		{"atom explicit", RepoConfig{Type: "atom", ReleaseScope: ReleaseScopePrerelease}, ReleaseScopePrerelease},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.repo.EffectiveReleaseScope(); got != tc.want {
				t.Errorf("EffectiveReleaseScope() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInvalidReleaseScopeRejected(t *testing.T) {
	c := Default()
	c.Repos = []RepoConfig{{Name: "x", Type: "atom", URL: "https://example.com/feed.atom", ReleaseScope: "invalid"}}
	if err := c.Validate(); err == nil {
		t.Fatal("Validate should reject an unknown release scope")
	}
}
