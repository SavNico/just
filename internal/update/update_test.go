package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func archive(t *testing.T, windows bool, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if windows {
		z := zip.NewWriter(&b)
		for _, name := range names {
			w, err := z.Create(name)
			must(err)
			_, err = io.WriteString(w, "new")
			must(err)
		}
		must(z.Close())
	} else {
		g := gzip.NewWriter(&b)
		w := tar.NewWriter(g)
		for _, name := range names {
			body := "new"
			switch name {
			case "symlink", "metadata symlink":
				target := "just"
				if name == "metadata symlink" {
					target = "._just"
				}
				must(w.WriteHeader(&tar.Header{Name: target, Typeflag: tar.TypeSymlink, Linkname: "elsewhere"}))
				continue
			case "._just":
				body = strings.Repeat("m", 163) // AppleDouble sidecar in v0.1.7.
			case "large metadata":
				name, body = "._just", strings.Repeat("m", 4097)
			}
			must(w.WriteHeader(&tar.Header{Name: name, Size: int64(len(body))}))
			_, err := io.WriteString(w, body)
			must(err)
		}
		must(w.Close())
		must(g.Close())
	}
	return b.Bytes()
}

func TestUpdate(t *testing.T) {
	const latest = "https://api.github.com/repos/SavNico/just/releases/latest"
	const cdn = "https://release-assets.githubusercontent.com/github-production-release-asset/123"
	for _, tt := range []struct {
		name, platform, cpu, suffix string
	}{
		{"Linux x64", "linux", "amd64", "Linux_Amd64.tar.gz"},
		{"Linux ARM", "linux", "arm64", "Linux_Arm64.tar.gz"},
		{"Mac x64", "darwin", "amd64", "Darwin_Amd64.tar.gz"},
		{"Mac ARM", "darwin", "arm64", "Darwin_Arm64.tar.gz"},
		{"Windows x64", "windows", "amd64", "Windows_Amd64.zip"},
		{"Windows ARM", "windows", "arm64", "Windows_Arm64.zip"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			windows := tt.platform == "windows"
			binary := "just"
			if windows {
				binary += ".exe"
			}
			good := archive(t, windows, binary)
			name := "just_v0.10.0_" + tt.suffix
			url := "https://github.com/SavNico/just/releases/download/v0.10.0/" + name
			type scenario struct {
				name, current string
				data          []byte
				requests      int
				result, want  string
			}
			cases := []scenario{
				{"install", "0.9.9", good, 3, "v0.10.0", "new"},
				{"check", "0.9.9", good, 1, "v0.10.0", "old"},
				{"same", "0.10.0", good, 1, "", "old"},
				{"ahead", "1.0.0", good, 1, "", "old"},
				{"locked", "0.9.9", good, 3, "", "old"},
				{"wrong digest", "0.9.9", good, 3, "", "old"},
				{"oversized download", "0.9.9", good, 3, "", "old"},
				{"duplicate binary", "0.9.9", archive(t, windows, binary, binary), 3, "", "old"},
				{"traversal", "0.9.9", archive(t, windows, "../"+binary), 3, "", "old"},
				{"corrupt", "0.9.9", good[:len(good)-5], 3, "", "old"},
			}
			if !windows {
				cases = append(cases,
					scenario{"AppleDouble", "0.9.9", archive(t, false, "._just", "just"), 3, "v0.10.0", "new"},
					scenario{"duplicate metadata", "0.9.9", archive(t, false, "._just", "._just", "just"), 3, "", "old"},
					scenario{"trailing metadata", "0.9.9", archive(t, false, "just", "._just"), 3, "", "old"},
					scenario{"large metadata", "0.9.9", archive(t, false, "large metadata", "just"), 3, "", "old"},
					scenario{"metadata symlink", "0.9.9", archive(t, false, "metadata symlink", "just"), 3, "", "old"},
					scenario{"unrelated file", "0.9.9", archive(t, false, "._other", "just"), 3, "", "old"},
					scenario{"unsafe path", "0.9.9", archive(t, false, "../._just", "just"), 3, "", "old"},
					scenario{"metadata only", "0.9.9", archive(t, false, "._just"), 3, "", "old"},
				)
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					sum := sha256.Sum256(tc.data)
					if tc.name == "wrong digest" {
						sum[0] ^= 1
					}
					asset := fmt.Sprintf(`{"name":%q,"browser_download_url":%q,"digest":"sha256:%x"}`, name, url, sum)
					metadata := `{"tag_name":"v0.10.0","assets":[{"name":"unrelated"},` + asset + `]}`
					calls := 0
					s := service{platform: tt.platform, cpu: tt.cpu, rename: os.Rename}
					s.transport = transport(func(r *http.Request) (*http.Response, error) {
						calls++
						if _, ok := r.Context().Deadline(); !ok {
							t.Error("unbounded request")
						}
						switch r.URL.String() {
						case latest:
							return response(200, metadata, ""), nil
						case url:
							return response(302, "", cdn), nil
						case cdn:
							resp := response(200, string(tc.data), "")
							if tc.name == "oversized download" {
								resp.ContentLength = 33 << 20
							}
							return resp, nil
						}
						t.Fatalf("unexpected URL %s", r.URL)
						return nil, nil
					})
					if tc.name == "locked" {
						s.rename = func(from, to string) error {
							if filepath.Dir(from) != filepath.Dir(to) {
								t.Error("not staged beside executable")
							}
							return errors.New("locked")
						}
					}
					fail := tc.requests == 3 && tc.want == "old"
					checkRun(t, s, tc.current, tc.name != "check", tc.want, tc.result, fail)
					if calls != tc.requests {
						t.Fatalf("got %d HTTP requests, want %d", calls, tc.requests)
					}
				})
			}
		})
	}
}

func response(status int, body, location string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestRejectUpdate(t *testing.T) {
	data := archive(t, false, "symlink")
	asset := fmt.Sprintf(`{"name":"just_v1.0.0_Linux_Amd64.tar.gz","browser_download_url":"https://github.com/SavNico/just/releases/download/v1.0.0/just_v1.0.0_Linux_Amd64.tar.gz","digest":"sha256:%x"}`, sha256.Sum256(data))
	meta := `{"tag_name":"v1.0.0","assets":[` + asset + `]}`
	for _, tt := range []struct {
		name, before, after, redirect string
		requests                      int
	}{
		{"HTTP error", "", "", "", 1},
		{"bad JSON", "{", "", "", 1},
		{"oversized metadata", "{", strings.Repeat(" ", 2<<20) + "{", "", 1},
		{"draft", "{", `{"draft":true,`, "", 1},
		{"prerelease", "{", `{"prerelease":true,`, "", 1},
		{"unstable tag", "v1.0.0", "v1.0.0-beta", "", 1},
		{"leading zero", "v1.0.0", "v01.0.0", "", 1},
		{"missing component", "v1.0.0", "v1.0", "", 1},
		{"wrong architecture", "Amd64", "Arm64", "", 1},
		{"duplicate", asset, asset + "," + asset, "", 1},
		{"missing digest", "digest", "absent", "", 1},
		{"malformed digest", "sha256:", "sha1:", "", 1},
		{"wrong repo", "SavNico", "fake", "", 1},
		{"insecure URL", "https:", "http:", "", 1},
		{"foreign redirect", "", "", "https://release-assets.githubusercontent.com.example.com/", 2},
		{"insecure redirect", "", "", "http://release-assets.githubusercontent.com/", 2},
		{"metadata redirect", "", "", "https://objects.githubusercontent.com/", 1},
		{"symlink", "", "", "", 2},
		{"unsupported OS", "", "", "", 0},
		{"unsupported CPU", "", "", "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := service{platform: "linux", cpu: "amd64", rename: os.Rename}
			if tt.name == "unsupported OS" {
				s.platform = "plan9"
			}
			if tt.name == "unsupported CPU" {
				s.cpu = "386"
			}
			calls := 0
			s.transport = transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls > tt.requests {
					t.Fatalf("unexpected URL %s", r.URL)
				}
				if tt.name == "HTTP error" {
					return response(403, meta, ""), nil
				}
				if calls == tt.requests && tt.redirect != "" {
					return response(302, "", tt.redirect), nil
				}
				if calls == 1 {
					return response(200, strings.ReplaceAll(meta, tt.before, tt.after), ""), nil
				}
				return response(200, string(data), ""), nil
			})
			checkRun(t, s, "0.1.7", true, "old", "", true)
			if calls != tt.requests {
				t.Errorf("got %d requests, want %d", calls, tt.requests)
			}
		})
	}
}

func checkRun(t *testing.T, s service, current string, install bool, want, result string, fail bool) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "custom")
	if err := os.WriteFile(path, []byte("old"), 0750); err != nil {
		t.Fatal(err)
	}
	// Snapshot the file ID through an open handle before replacement on Windows.
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	orig, err := f.Stat()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	link, count := path, 1
	if runtime.GOOS != "windows" {
		link, count = filepath.Join(dir, "via-link"), 2
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
	}
	s.executable = func() (string, error) {
		if !install {
			t.Fatal("check touched executable")
		}
		return link, nil
	}
	got, err := s.run(current, install)
	if (err != nil) != fail || got != result {
		t.Errorf("got %q, %v; want %q, fail=%t", got, err, result, fail)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode() != orig.Mode() || os.SameFile(orig, info) != (want == "old") {
		t.Errorf("unexpected executable: %v, %v", info, err)
	}
	if b, err := os.ReadFile(link); err != nil || string(b) != want {
		t.Errorf("got %q, %v; want %q", b, err, want)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != count {
		t.Errorf("unexpected files: %v, %v", files, err)
	}
}
