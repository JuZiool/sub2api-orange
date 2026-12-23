//go:build unit

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Orange 特有：更新检查 / 版本回退必须以 Orange 仓库为准，而不是官方上游仓库。
type orangeRepoRecordingClient struct {
	updateServiceGitHubClientStub
	latestRepos []string
	recentRepos []string
}

func (c *orangeRepoRecordingClient) FetchLatestRelease(_ context.Context, repo string) (*GitHubRelease, error) {
	c.latestRepos = append(c.latestRepos, repo)
	return &GitHubRelease{TagName: "v0.2.24-7", Name: "Sub2API Orange 0.2.24-7", HTMLURL: "https://github.com/JuZiool/sub2api-orange/releases/tag/v0.2.24-7"}, nil
}

func (c *orangeRepoRecordingClient) FetchRecentReleases(_ context.Context, repo string, _ int) ([]*GitHubRelease, error) {
	c.recentRepos = append(c.recentRepos, repo)
	return []*GitHubRelease{{
		TagName:     "v0.2.24-5",
		Name:        "Sub2API Orange 0.2.24-5",
		PublishedAt: "2026-11-22T13:58:24Z",
		HTMLURL:     "https://github.com/JuZiool/sub2api-orange/releases/tag/v0.2.24-5",
	}}, nil
}

func TestUpdateServiceUsesOrangeRepository(t *testing.T) {
	client := &orangeRepoRecordingClient{}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.2.24-6", "release")

	info, err := svc.CheckUpdate(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, []string{"JuZiool/sub2api-orange"}, client.latestRepos)
	require.True(t, info.HasUpdate)
	require.Equal(t, "0.2.24-7", info.LatestVersion)
	require.Equal(t, "https://github.com/JuZiool/sub2api-orange/releases/tag/v0.2.24-7", info.ReleaseInfo.HTMLURL)

	versions, err := svc.ListRollbackVersions(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"JuZiool/sub2api-orange"}, client.recentRepos)
	require.Equal(t, []RollbackVersion{{
		Version:     "0.2.24-5",
		PublishedAt: "2026-11-22T13:58:24Z",
		HTMLURL:     "https://github.com/JuZiool/sub2api-orange/releases/tag/v0.2.24-5",
	}}, versions)
}

func TestCompareVersionsHandlesOrangeRevisionSuffix(t *testing.T) {
	tests := []struct {
		current string
		latest  string
		want    int
	}{
		{"0.2.24-6", "0.2.24-7", -1},
		{"0.2.24-7", "0.2.24-7", 0},
		{"0.2.24-7", "0.2.24-6", 1},
		// 同一上游版本没有后缀视为第 0 次发布，带后缀的 Orange 版本更新。
		{"0.2.24-6", "0.2.24", 1},
		{"0.2.24", "0.2.24-1", -1},
		{"0.2.23-9", "0.2.24-1", -1},
		{"0.2.24", "0.2.24", 0},
		{"v0.2.24-6", "v0.2.24-7", -1},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, compareVersions(tc.current, tc.latest), "%s vs %s", tc.current, tc.latest)
	}
}

type updateServiceChecksumClientStub struct {
	updateServiceGitHubClientStub
	checksumData []byte
	checksumErr  error
}

func (s *updateServiceChecksumClientStub) FetchChecksumFile(context.Context, string) ([]byte, error) {
	return s.checksumData, s.checksumErr
}

func writeChecksumTestArchive(t *testing.T) (string, string) {
	t.Helper()
	content := []byte("fake archive content")
	path := filepath.Join(t.TempDir(), "sub2api_0.2.9_linux_amd64.tar.gz")
	require.NoError(t, os.WriteFile(path, content, 0o600))
	sum := sha256.Sum256(content)
	return path, hex.EncodeToString(sum[:])
}

func TestUpdateServiceVerifyChecksumRejectsUnlistedAsset(t *testing.T) {
	path, _ := writeChecksumTestArchive(t)
	client := &updateServiceChecksumClientStub{checksumData: []byte("deadbeef  other_file.tar.gz\n")}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.1.0", "release")

	err := svc.verifyChecksum(context.Background(), path, "https://github.com/x/checksums.txt")

	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum not found")
}

func TestUpdateServiceVerifyChecksumRejectsMismatch(t *testing.T) {
	path, _ := writeChecksumTestArchive(t)
	client := &updateServiceChecksumClientStub{checksumData: []byte("deadbeef  " + filepath.Base(path) + "\n")}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.1.0", "release")

	err := svc.verifyChecksum(context.Background(), path, "https://github.com/x/checksums.txt")

	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum mismatch")
}

func TestUpdateServiceVerifyChecksumRejectsFetchError(t *testing.T) {
	path, _ := writeChecksumTestArchive(t)
	client := &updateServiceChecksumClientStub{checksumErr: errors.New("network down")}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.1.0", "release")

	err := svc.verifyChecksum(context.Background(), path, "https://github.com/x/checksums.txt")

	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to download checksums")
}

func TestUpdateServiceVerifyChecksumAcceptsMatch(t *testing.T) {
	path, hash := writeChecksumTestArchive(t)
	client := &updateServiceChecksumClientStub{checksumData: []byte(hash + "  " + filepath.Base(path) + "\n")}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.1.0", "release")

	err := svc.verifyChecksum(context.Background(), path, "https://github.com/x/checksums.txt")

	require.NoError(t, err)
}
