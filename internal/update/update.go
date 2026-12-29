package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type service struct {
	platform, cpu string
	transport     http.RoundTripper
	executable    func() (string, error)
	rename        func(string, string) error
}

// Run returns the newer release tag, or an empty string if already up to date.
func Run(current string, install bool) (string, error) {
	s := service{runtime.GOOS, runtime.GOARCH, http.DefaultTransport, os.Executable, os.Rename}
	return s.run(current, install)
}

const latestURL = "https://api.github.com/repos/SavNico/just/releases/latest"

type release struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []asset
}

type asset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Digest string
}

func (s service) run(current string, install bool) (string, error) {
	platform := map[string]string{"linux": "Linux", "darwin": "Darwin", "windows": "Windows"}[s.platform]
	cpu := map[string]string{"amd64": "Amd64", "arm64": "Arm64"}[s.cpu]
	if platform == "" || cpu == "" {
		return "", fmt.Errorf("unsupported update platform: %s/%s", s.platform, s.cpu)
	}
	local, err := version(current)
	if err != nil {
		return "", err
	}
	data, err := s.get(latestURL, 1<<20)
	if err != nil {
		return "", fmt.Errorf("checking GitHub releases: %w", err)
	}
	var r release
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("invalid GitHub release: %w", err)
	}
	if r.Draft || r.Prerelease {
		return "", errors.New("expected a stable GitHub release")
	}
	remote, err := version(r.Tag)
	if err != nil || slices.Compare(remote[:], local[:]) <= 0 {
		return "", err
	}
	ext := "tar.gz"
	if s.platform == "windows" {
		ext = "zip"
	}
	name := fmt.Sprintf("just_%s_%s_%s.%s", r.Tag, platform, cpu, ext)
	var matches []asset
	for _, a := range r.Assets {
		if a.Name == name {
			matches = append(matches, a)
		}
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected exactly one release asset named %s", name)
	}
	a := matches[0]
	if a.URL != "https://github.com/SavNico/just/releases/download/"+r.Tag+"/"+name {
		return "", errors.New("unexpected GitHub release asset URL")
	}
	hexDigest, ok := strings.CutPrefix(a.Digest, "sha256:")
	digest, err := hex.DecodeString(hexDigest)
	if !ok || err != nil || len(digest) != sha256.Size {
		return "", errors.New("missing or invalid GitHub SHA-256 digest")
	}
	if !install {
		return r.Tag, nil
	}
	data, err = s.get(a.URL, 32<<20)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", name, err)
	}
	sum := sha256.Sum256(data)
	if !bytes.Equal(sum[:], digest) {
		return "", errors.New("release archive SHA-256 mismatch")
	}
	if err := s.replace(data); err != nil {
		return "", fmt.Errorf("cannot update just: %w; close just and install the official release manually", err)
	}
	return r.Tag, nil
}

func version(tag string) ([3]uint64, error) {
	var v [3]uint64
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	invalid := errors.New("expected a stable major.minor.patch version")
	if len(parts) != len(v) {
		return v, invalid
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return v, invalid
		}
		v[i] = n
	}
	return v, nil
}

func (s service) get(url string, limit int64) ([]byte, error) {
	client := http.Client{
		Transport: s.transport,
		Timeout:   45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			u := req.URL
			if url != latestURL && len(via) <= 3 && u.Scheme == "https" && u.User == nil {
				switch u.Host {
				case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
					return nil
				}
			}
			return errors.New("unexpected GitHub redirect")
		},
	}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	tooLarge := errors.New("GitHub response exceeds size limit")
	if resp.ContentLength > limit {
		return nil, tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, tooLarge
	}
	return data, err
}
