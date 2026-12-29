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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeTarGz(t *testing.T, entries []struct {
	name string
	body []byte
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0755,
			Size:     int64(len(e.body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseSemver(t *testing.T) {
	v, err := parseSemver("v1.2.3")
	if err != nil || v != [3]uint64{1, 2, 3} {
		t.Fatalf("unexpected semver parse: %v %v", v, err)
	}
	for _, bad := range []string{"1.2", "v1.2.3-rc1", "v01.2.3", "abc"} {
		if _, err := parseSemver(bad); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestExtractReleaseBinary(t *testing.T) {
	// Standard tarball
	tarData := makeTarGz(t, []struct {
		name string
		body []byte
	}{
		{name: "just", body: []byte("new-binary")},
	})
	var out bytes.Buffer
	if err := extractReleaseBinary(&out, tarData, false); err != nil || out.String() != "new-binary" {
		t.Fatalf("tarball extract failed: out=%q err=%v", out.String(), err)
	}

	// Tarball with single leading AppleDouble ._just sidecar (as in v0.1.7 macOS release)
	appleTar := makeTarGz(t, []struct {
		name string
		body []byte
	}{
		{name: "._just", body: []byte("mac-meta")},
		{name: "just", body: []byte("mac-binary")},
	})
	out.Reset()
	if err := extractReleaseBinary(&out, appleTar, false); err != nil || out.String() != "mac-binary" {
		t.Fatalf("AppleDouble tarball extract failed: out=%q err=%v", out.String(), err)
	}

	// Tarball with unexpected extra member must fail
	extraTar := makeTarGz(t, []struct {
		name string
		body []byte
	}{
		{name: "just", body: []byte("bin")},
		{name: "evil", body: []byte("bad")},
	})
	out.Reset()
	if err := extractReleaseBinary(&out, extraTar, false); err == nil {
		t.Fatal("expected error for unexpected extra tar member")
	}

	// Windows zip
	zipData := makeZip(t, "just.exe", []byte("win-binary"))
	out.Reset()
	if err := extractReleaseBinary(&out, zipData, true); err != nil || out.String() != "win-binary" {
		t.Fatalf("zip extract failed: out=%q err=%v", out.String(), err)
	}

	// Zip with wrong name must fail
	badZip := makeZip(t, "other.exe", []byte("bad"))
	out.Reset()
	if err := extractReleaseBinary(&out, badZip, true); err == nil {
		t.Fatal("expected error for wrong zip member")
	}
}

func TestUpdateCheckInstallAndDigestMismatch(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "just")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0755); err != nil {
		t.Fatal(err)
	}

	archive := makeTarGz(t, []struct {
		name string
		body []byte
	}{{name: "just", body: []byte("new-binary")}})
	sum := sha256.Sum256(archive)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	assetName := "just_v0.2.0_Linux_Amd64.tar.gz"
	assetURL := "https://github.com/SavNico/just/releases/download/v0.2.0/" + assetName

	newService := func(d string, archiveBytes []byte) updateService {
		return updateService{
			platform:   "linux",
			cpu:        "amd64",
			executable: func() (string, error) { return exePath, nil },
			rename:     os.Rename,
			remove:     os.Remove,
			transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case latestReleaseURL:
					rel := githubRelease{
						Tag:    "v0.2.0",
						Assets: []githubAsset{{Name: assetName, URL: assetURL, Digest: d}},
					}
					b, _ := json.Marshal(rel)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(b))}, nil
				case assetURL:
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(archiveBytes))}, nil
				default:
					return nil, errors.New("unexpected url: " + req.URL.String())
				}
			}),
		}
	}

	svc := newService(digest, archive)
	// Already up to date
	if tag, err := svc.run("0.2.0", false); err != nil || tag != "" {
		t.Fatalf("expected up to date, got tag=%q err=%v", tag, err)
	}
	// Check available
	if tag, err := svc.run("0.1.7", false); err != nil || tag != "v0.2.0" {
		t.Fatalf("expected v0.2.0, got tag=%q err=%v", tag, err)
	}
	// Digest mismatch must fail without replacing binary
	badSvc := newService("sha256:"+strings.Repeat("0", 64), archive)
	if _, err := badSvc.run("0.1.7", true); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
	got, _ := os.ReadFile(exePath)
	if string(got) != "old-binary" {
		t.Fatalf("expected original binary intact, got %q", got)
	}
	// Valid install replaces binary
	if tag, err := svc.run("0.1.7", true); err != nil || tag != "v0.2.0" {
		t.Fatalf("install failed: tag=%q err=%v", tag, err)
	}
	got, _ = os.ReadFile(exePath)
	if string(got) != "new-binary" {
		t.Fatalf("expected new-binary, got %q", got)
	}
}

func TestUpdateWindowsMoveAsideAndRollback(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "just.exe")
	if err := os.WriteFile(exePath, []byte("old-win"), 0755); err != nil {
		t.Fatal(err)
	}
	zipData := makeZip(t, "just.exe", []byte("new-win"))

	// Rollback when second rename fails
	calls := 0
	svc := updateService{
		platform:   "windows",
		cpu:        "amd64",
		executable: func() (string, error) { return exePath, nil },
		remove:     os.Remove,
		rename: func(oldP, newP string) error {
			calls++
			if calls == 2 {
				return errors.New("simulated rename failure")
			}
			return os.Rename(oldP, newP)
		},
	}
	if err := svc.replaceBinary(zipData); err == nil {
		t.Fatal("expected error when second rename fails")
	}
	got, err := os.ReadFile(exePath)
	if err != nil || string(got) != "old-win" {
		t.Fatalf("expected rollback to restore old-win, got %q err=%v", got, err)
	}

	// Successful Windows swap moves running exe to .old and installs new one
	svc.rename = os.Rename
	if err := svc.replaceBinary(zipData); err != nil {
		t.Fatalf("windows replaceBinary failed: %v", err)
	}
	got, _ = os.ReadFile(exePath)
	if string(got) != "new-win" {
		t.Fatalf("expected new-win, got %q", got)
	}
	oldBytes, err := os.ReadFile(exePath + ".old")
	if err != nil || string(oldBytes) != "old-win" {
		t.Fatalf("expected .old backup with old-win, got %q err=%v", oldBytes, err)
	}
}
