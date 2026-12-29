package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const latestReleaseURL = "https://api.github.com/repos/SavNico/just/releases/latest"

type updateService struct {
	platform, cpu string
	transport     http.RoundTripper
	executable    func() (string, error)
	rename        func(string, string) error
	remove        func(string) error
}

func defaultUpdateService() updateService {
	return updateService{
		platform:   runtime.GOOS,
		cpu:        runtime.GOARCH,
		transport:  http.DefaultTransport,
		executable: os.Executable,
		rename:     os.Rename,
		remove:     os.Remove,
	}
}

// checkUpdate returns the newer release tag, or empty string if up to date.
func checkUpdate(current string) (string, error) {
	return defaultUpdateService().run(current, false)
}

// applyUpdate downloads, verifies, and installs a newer official release.
func applyUpdate(current string) (string, error) {
	return defaultUpdateService().run(current, true)
}

// cleanupOldExecutable removes the previous binary left behind after a
// Windows self-update once the old process has exited.
func cleanupOldExecutable() {
	if runtime.GOOS != "windows" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	_ = os.Remove(exe + ".old")
}

type githubRelease struct {
	Tag        string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

func (s updateService) run(current string, install bool) (string, error) {
	platform := map[string]string{"linux": "Linux", "darwin": "Darwin", "windows": "Windows"}[s.platform]
	cpu := map[string]string{"amd64": "Amd64", "arm64": "Arm64"}[s.cpu]
	if platform == "" || cpu == "" {
		return "", fmt.Errorf("unsupported update platform: %s/%s", s.platform, s.cpu)
	}
	local, err := parseSemver(current)
	if err != nil {
		return "", err
	}
	data, err := s.get(latestReleaseURL, 1<<20)
	if err != nil {
		return "", fmt.Errorf("checking GitHub releases: %w", err)
	}
	var r githubRelease
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("invalid GitHub release: %w", err)
	}
	if r.Draft || r.Prerelease {
		return "", errors.New("expected a stable GitHub release")
	}
	remote, err := parseSemver(r.Tag)
	if err != nil || slices.Compare(remote[:], local[:]) <= 0 {
		return "", err
	}
	ext := "tar.gz"
	if s.platform == "windows" {
		ext = "zip"
	}
	name := fmt.Sprintf("just_%s_%s_%s.%s", r.Tag, platform, cpu, ext)
	var matches []githubAsset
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
	if err := s.replaceBinary(data); err != nil {
		return "", fmt.Errorf("cannot update just: %w", err)
	}
	return r.Tag, nil
}

func parseSemver(tag string) ([3]uint64, error) {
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

func (s updateService) get(url string, limit int64) ([]byte, error) {
	client := http.Client{
		Transport: s.transport,
		Timeout:   45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			u := req.URL
			if url != latestReleaseURL && len(via) <= 3 && u.Scheme == "https" && u.User == nil {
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

func (s updateService) replaceBinary(data []byte) error {
	path, err := s.executable()
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !original.Mode().IsRegular() {
		return errors.New("executable is not a regular file")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".just-update-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) && s.platform != "windows" {
			return fmt.Errorf("%w (directory not writable; run 'sudo just --update' or install manually)", err)
		}
		return err
	}
	staged := f.Name()
	defer os.Remove(staged)
	if err = extractReleaseBinary(f, data, s.platform == "windows"); err == nil {
		err = f.Chmod(original.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if now, err := os.Lstat(path); err != nil || !os.SameFile(original, now) {
		return errors.New("executable changed while updating")
	}
	if s.platform == "windows" {
		// Windows allows renaming a running .exe in the same directory even
		// though it forbids overwriting it directly.
		oldPath := path + ".old"
		if s.remove != nil {
			_ = s.remove(oldPath)
		}
		if err := s.rename(path, oldPath); err != nil {
			return fmt.Errorf("moving running executable aside: %w", err)
		}
		if err := s.rename(staged, path); err != nil {
			_ = s.rename(oldPath, path)
			return fmt.Errorf("installing new executable: %w", err)
		}
		return nil
	}
	if err := s.rename(staged, path); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("%w (directory not writable; run 'sudo just --update' or install manually)", err)
		}
		return err
	}
	return nil
}

// Official archives contain one root-level binary. Never use member paths or
// permissions on disk. Bound the entire decompressed tar, including padding.
func extractReleaseBinary(dst io.Writer, data []byte, windows bool) error {
	const limit = 64 << 20
	src := bytes.NewReader(data)
	if windows {
		z, err := zip.NewReader(src, src.Size())
		if err != nil {
			return err
		}
		if len(z.File) != 1 || z.File[0].Name != "just.exe" || !z.File[0].Mode().IsRegular() {
			return errors.New("expected one regular just.exe in zip")
		}
		file := z.File[0]
		if file.UncompressedSize64 == 0 || file.UncompressedSize64 > limit {
			return errors.New("invalid just.exe size")
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		// Read through EOF so archive/zip checks the declared size and CRC.
		_, err = io.Copy(dst, r)
		return err
	}
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer gz.Close()
	gz.Multistream(false)
	bounded := &io.LimitedReader{R: gz, N: limit + 1}
	tr := tar.NewReader(bounded)
	h, err := tr.Next()
	// The v0.1.7 macOS tarballs include a 163-byte AppleDouble sidecar. Next
	// discards its contents; accept it only once, before the executable.
	if err == nil && h.Name == "._just" && h.Typeflag == tar.TypeReg && h.Size > 0 && h.Size <= 4<<10 {
		h, err = tr.Next()
	}
	if err != nil || h.Name != "just" || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > limit {
		return errors.New("expected one regular just in tarball")
	}
	if _, err := io.Copy(dst, tr); err != nil {
		return err
	}
	if _, err := tr.Next(); err != io.EOF {
		return errors.New("unexpected additional tar member or corrupt tarball")
	}
	// tar EOF can precede the gzip trailer. Force checksum verification.
	if _, err := io.Copy(io.Discard, bounded); err != nil {
		return err
	}
	if bounded.N == 0 || src.Len() != 0 {
		return errors.New("oversized or concatenated tarball")
	}
	return nil
}
