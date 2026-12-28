package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCheckResolvesMatchingAsset(t *testing.T) {
	const (
		releasesURL  = "https://api.github.com/repos/allisonhere/tidemail/releases/latest"
		downloadURL  = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-linux-x86_64.tar.gz"
		checksumsURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS"
		signatureURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS.sig"
		installerURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh"
	)
	const sums = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  tidemail-linux-x86_64.tar.gz\nbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  install.sh\n"
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releasesURL:
			return responseWithBody(http.StatusOK, `{
				"tag_name":"v1.2.3",
				"body":"Faster updates.\n\nMore detail.",
				"published_at":"2026-03-30T12:00:00Z",
				"assets":[
					{"name":"tidemail-linux-x86_64.tar.gz","browser_download_url":"`+downloadURL+`"},
					{"name":"tidemail-darwin-aarch64.tar.gz","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-darwin-aarch64.tar.gz"},
					{"name":"install.sh","browser_download_url":"`+installerURL+`"},
					{"name":"SHA256SUMS","browser_download_url":"`+checksumsURL+`"},
					{"name":"SHA256SUMS.sig","browser_download_url":"`+signatureURL+`"}
				]
			}`), nil
		case checksumsURL:
			return responseWithBody(http.StatusOK, sums), nil
		case signatureURL:
			return responseWithBody(http.StatusOK, signRelease(testKey, sums, "v1.2.3")), nil
		}
		return responseWithBody(http.StatusNotFound, "not found"), nil
	})}
	updater := &Updater{
		ReleasesURL: releasesURL,
		HTTPClient:  client,
		GOOS:        "linux",
		GOARCH:      "amd64",
	}

	result, err := updater.Check("v1.2.2")
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if !result.Available {
		t.Fatal("expected update to be available")
	}
	if result.Latest.AssetName != "tidemail-linux-x86_64" {
		t.Fatalf("unexpected asset name: %q", result.Latest.AssetName)
	}
	if result.Latest.DownloadURL != downloadURL {
		t.Fatalf("unexpected download URL: %q", result.Latest.DownloadURL)
	}
	if result.Latest.ChecksumsURL != checksumsURL {
		t.Fatalf("unexpected checksums URL: %q", result.Latest.ChecksumsURL)
	}
	if result.Latest.SignatureURL != signatureURL {
		t.Fatalf("unexpected signature URL: %q", result.Latest.SignatureURL)
	}
	if result.Latest.InstallScriptURL != installerURL {
		t.Fatalf("unexpected installer URL: %q", result.Latest.InstallScriptURL)
	}
	if result.Latest.InstallScriptSHA256 != strings.Repeat("b", 64) {
		t.Fatalf("unexpected installer digest: %q", result.Latest.InstallScriptSHA256)
	}
	command := VerifiedManualInstallCommand(result.Latest)
	if !strings.Contains(command, installerURL) || !strings.Contains(command, strings.Repeat("b", 64)) {
		t.Fatalf("verified manual command missing pinned URL/digest: %q", command)
	}
	if strings.Contains(command, "raw.githubusercontent.com") || strings.Contains(command, "/main/") {
		t.Fatalf("verified manual command uses mutable main: %q", command)
	}
	if result.Latest.Summary != "Faster updates." {
		t.Fatalf("unexpected summary: %q", result.Latest.Summary)
	}
	if result.Latest.PublishedAt.IsZero() {
		t.Fatal("expected published time to be populated")
	}
}

// archiveServer returns an HTTP client that serves the archive at the GitHub
// download URL and a SHA256SUMS body at the checksums URL. sums lets a test
// inject a wrong/absent checksum to exercise the fail-closed paths.
func archiveServer(archive []byte, sums string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://github.com/o/r/releases/download/archive.tar.gz":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/gzip"}},
				Body:       io.NopCloser(bytes.NewReader(archive)),
			}, nil
		case testChecksumsURL:
			return responseWithBody(http.StatusOK, sums), nil
		case testSignatureURL:
			return responseWithBody(http.StatusOK, signRelease(testKey, sums, "v1.2.3")), nil
		default:
			return responseWithBody(http.StatusNotFound, "not found"), nil
		}
	})}
}

const (
	testDownloadURL  = "https://github.com/o/r/releases/download/archive.tar.gz"
	testChecksumsURL = "https://github.com/o/r/releases/download/SHA256SUMS"
	testSignatureURL = "https://github.com/o/r/releases/download/SHA256SUMS.sig"
)

func TestDownloadExtractsBinary(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "#!/bin/sh\necho tide\n")
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	updater := &Updater{HTTPClient: archiveServer(archive, sums)}
	asset, err := updater.Download(ReleaseInfo{
		Version:      "v1.2.3",
		AssetName:    "tidemail-linux-x86_64",
		DownloadURL:  testDownloadURL,
		ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
	})
	if err != nil {
		t.Fatalf("Download returned error: %v", err)
	}

	data, err := os.ReadFile(asset.BinaryPath)
	if err != nil {
		t.Fatalf("read extracted binary: %v", err)
	}
	if !strings.Contains(string(data), "echo tide") {
		t.Fatalf("unexpected binary content: %q", string(data))
	}
}

func TestDownloadRejectsChecksumMismatch(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "real")
	// Checksum of different content — must not install.
	sums := sha256Hex([]byte("tampered")) + "  tidemail-linux-x86_64.tar.gz\n"
	updater := &Updater{HTTPClient: archiveServer(archive, sums)}
	_, err := updater.Download(ReleaseInfo{
		Version:      "v1.2.3",
		AssetName:    "tidemail-linux-x86_64",
		DownloadURL:  testDownloadURL,
		ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
	})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got: %v", err)
	}
}

// GitHub redirects downloads between its own hosts. Anywhere else is refused,
// even when the archive there matches the checksums there.
func TestDownloadFollowsOnlyGitHubRedirects(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "real")
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	for _, tc := range []struct {
		name, archiveHost, sumsHost string
		ok                          bool
	}{
		{"GitHub's own host", "https://objects.githubusercontent.com", "https://objects.githubusercontent.com", true},
		{"archive elsewhere", "https://evil.example", "https://github.com", false},
		{"checksums elsewhere", "https://github.com", "https://evil.example", false},
		{"unencrypted", "http://github.com", "https://github.com", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				redirect := func(to string) *http.Response {
					resp := responseWithBody(http.StatusFound, "")
					resp.Header.Set("Location", to)
					resp.Request = req
					return resp
				}
				switch {
				case req.URL.String() == testDownloadURL:
					return redirect(tc.archiveHost + "/final/archive"), nil
				case req.URL.String() == testChecksumsURL:
					return redirect(tc.sumsHost + "/final/sums"), nil
				case req.URL.String() == testSignatureURL:
					return responseWithBody(http.StatusOK, signRelease(testKey, sums, "v1.2.3")), nil
				case req.URL.Path == "/final/archive":
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(archive))}, nil
				}
				return responseWithBody(http.StatusOK, sums), nil
			})}
			_, err := (&Updater{HTTPClient: client}).Download(ReleaseInfo{
				Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
			})
			if tc.ok && err != nil {
				t.Fatalf("Download: %v", err)
			}
			if !tc.ok && (err == nil || !strings.Contains(err.Error(), "untrusted host")) {
				t.Fatalf("Download = %v, want the redirect refused", err)
			}
		})
	}
}

func TestDownloadRejectsMissingChecksumsAsset(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "real")
	updater := &Updater{HTTPClient: archiveServer(archive, "")}
	_, err := updater.Download(ReleaseInfo{
		Version:     "v1.2.3",
		AssetName:   "tidemail-linux-x86_64",
		DownloadURL: testDownloadURL,
		// ChecksumsURL deliberately empty.
	})
	if err == nil || !strings.Contains(err.Error(), "refusing to install unverified") {
		t.Fatalf("expected unverified-update refusal, got: %v", err)
	}
}

func TestDownloadRejectsUntrustedHost(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "real")
	updater := &Updater{HTTPClient: archiveServer(archive, "")}
	_, err := updater.Download(ReleaseInfo{
		Version:      "v1.2.3",
		AssetName:    "tidemail-linux-x86_64",
		DownloadURL:  "https://evil.example.com/payload.tar.gz",
		ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
	})
	if err == nil || !strings.Contains(err.Error(), "untrusted host") {
		t.Fatalf("expected untrusted-host refusal, got: %v", err)
	}
}

func TestIsTrustedAssetHost(t *testing.T) {
	trusted := []string{
		"https://github.com/o/r/releases/download/x.tar.gz",
		"https://objects.githubusercontent.com/abc",
		"https://release-assets.githubusercontent.com/abc",
	}
	for _, u := range trusted {
		if !TrustedAssetHost(u) {
			t.Errorf("expected %q to be trusted", u)
		}
	}
	untrusted := []string{
		"http://github.com/o/r/x.tar.gz", // not https
		"https://github.com.evil.com/x",  // suffix trick
		"https://evilgithub.com/x",       // not github
		"https://raw.githubusercontent.com.evil.com/x",
		"not a url",
		"",
	}
	for _, u := range untrusted {
		if TrustedAssetHost(u) {
			t.Errorf("expected %q to be untrusted", u)
		}
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestInstallReplacesExistingBinary(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "tide")
	if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
		t.Fatalf("write current binary: %v", err)
	}
	newBinary := filepath.Join(dir, "downloaded")
	if err := os.WriteFile(newBinary, []byte("new"), 0o755); err != nil {
		t.Fatalf("write new binary: %v", err)
	}

	updater := New()
	result, err := updater.Install(DownloadedAsset{
		Release:    ReleaseInfo{Version: "v1.2.3"},
		BinaryPath: newBinary,
	}, current)
	if err != nil {
		t.Fatalf("Install returned error: %v", err)
	}
	if !result.Restartable {
		t.Fatal("expected install to be restartable")
	}
	data, err := os.ReadFile(current)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("expected current binary to be replaced, got %q", string(data))
	}
}

func TestInstallReturnsManualCommandWhenTargetDirNotWritable(t *testing.T) {
	dir := t.TempDir()
	protectedDir := filepath.Join(dir, "protected")
	if err := os.Mkdir(protectedDir, 0o755); err != nil {
		t.Fatalf("create protected dir: %v", err)
	}
	if err := os.Chmod(protectedDir, 0o555); err != nil {
		t.Fatalf("chmod protected dir: %v", err)
	}
	defer os.Chmod(protectedDir, 0o755) //nolint:errcheck

	newBinary := filepath.Join(dir, "downloaded")
	if err := os.WriteFile(newBinary, []byte("new"), 0o755); err != nil {
		t.Fatalf("write new binary: %v", err)
	}

	oldHome := userHomeDir
	oldWritable := dirWritable
	defer func() {
		userHomeDir = oldHome
		dirWritable = oldWritable
	}()
	userHomeDir = func() (string, error) { return "", os.ErrNotExist }
	dirWritable = func(string) error { return os.ErrPermission }

	target := filepath.Join(protectedDir, "tide")
	result, err := New().Install(DownloadedAsset{
		Release:    ReleaseInfo{Version: "v1.2.3"},
		BinaryPath: newBinary,
	}, target)
	if err != nil {
		t.Fatalf("Install returned error: %v", err)
	}
	if !result.RequiresManual {
		t.Fatal("expected install to require manual step")
	}
	if !strings.Contains(result.ManualCommand, "sudo install -m 0755") {
		t.Fatalf("unexpected manual command: %q", result.ManualCommand)
	}
}

func TestInstallFallsBackToUserLocalBinWhenCurrentDirNotWritable(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	currentDir := filepath.Join(dir, "system-bin")
	if err := os.MkdirAll(currentDir, 0o755); err != nil {
		t.Fatalf("create current dir: %v", err)
	}
	current := filepath.Join(currentDir, "tidemail")
	if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
		t.Fatalf("write current binary: %v", err)
	}
	newBinary := filepath.Join(dir, "downloaded")
	if err := os.WriteFile(newBinary, []byte("new"), 0o755); err != nil {
		t.Fatalf("write new binary: %v", err)
	}

	oldHome := userHomeDir
	oldWritable := dirWritable
	defer func() {
		userHomeDir = oldHome
		dirWritable = oldWritable
	}()
	userHomeDir = func() (string, error) { return home, nil }
	dirWritable = func(path string) error {
		if path == currentDir {
			return os.ErrPermission
		}
		return ensureDirWritable(path)
	}
	t.Setenv("PATH", currentDir+string(os.PathListSeparator)+filepath.Join(home, ".local", "bin"))

	result, err := New().Install(DownloadedAsset{
		Release:    ReleaseInfo{Version: "v1.2.3"},
		BinaryPath: newBinary,
	}, current)
	if err != nil {
		t.Fatalf("Install returned error: %v", err)
	}

	target := filepath.Join(home, ".local", "bin", "tidemail")
	if result.RequiresManual {
		t.Fatal("expected writable user-local fallback instead of manual install")
	}
	if result.ExecutablePath != target {
		t.Fatalf("ExecutablePath = %q, want %q", result.ExecutablePath, target)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read fallback binary: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("fallback binary = %q, want new", string(data))
	}
	oldData, err := os.ReadFile(current)
	if err != nil {
		t.Fatalf("read original binary: %v", err)
	}
	if string(oldData) != "old" {
		t.Fatalf("original binary changed: %q", string(oldData))
	}
	if result.ShadowedPath != current {
		t.Fatalf("ShadowedPath = %q, want %q", result.ShadowedPath, current)
	}
	if result.ShadowedCommand == "" || !strings.Contains(result.ShadowedCommand, current) {
		t.Fatalf("ShadowedCommand = %q, want command for %q", result.ShadowedCommand, current)
	}
}

func TestInstallTargetCheckDoesNotCreateUserLocalBin(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	currentDir := filepath.Join(dir, "system-bin")
	if err := os.MkdirAll(currentDir, 0o755); err != nil {
		t.Fatalf("create current dir: %v", err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("create home dir: %v", err)
	}

	oldHome := userHomeDir
	oldWritable := dirWritable
	defer func() {
		userHomeDir = oldHome
		dirWritable = oldWritable
	}()
	userHomeDir = func() (string, error) { return home, nil }
	dirWritable = func(path string) error {
		if path == currentDir {
			return os.ErrPermission
		}
		return ensureDirWritable(path)
	}

	target, err := installTarget(filepath.Join(currentDir, "tidemail"), false)
	if err != nil {
		t.Fatalf("installTarget returned error: %v", err)
	}
	want := filepath.Join(home, ".local", "bin", "tidemail")
	if target != want {
		t.Fatalf("target = %q, want %q", target, want)
	}
	if _, err := os.Stat(filepath.Dir(want)); !os.IsNotExist(err) {
		t.Fatalf("expected install target check not to create %s, stat err=%v", filepath.Dir(want), err)
	}
}

func TestIsStableVersion(t *testing.T) {
	if !IsStableVersion("v1.2.3") {
		t.Fatal("expected v1.2.3 to be stable")
	}
	if IsStableVersion("dev") {
		t.Fatal("expected dev to be unstable")
	}
}

func testArchive(t *testing.T, name, content string) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	hdr := &tar.Header{
		Name:    name,
		Mode:    0o755,
		Size:    int64(len(content)),
		ModTime: time.Unix(1710000000, 0),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("write tar header: %v", err)
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		t.Fatalf("write tar content: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buf.Bytes()
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func TestCheckRejectsUnsignedRelease(t *testing.T) {
	const releasesURL = "https://api.github.com/repos/allisonhere/tidemail/releases/latest"
	const sumsURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS"
	const sigURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS.sig"
	const installerURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh"
	const validSums = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  install.sh\n"
	body := `{"tag_name":"v1.2.3","assets":[{"name":"tidemail-linux-x86_64.tar.gz","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-linux-x86_64.tar.gz"},{"name":"install.sh","browser_download_url":"` + installerURL + `"},{"name":"SHA256SUMS","browser_download_url":"` + sumsURL + `"},{"name":"SHA256SUMS.sig","browser_download_url":"` + sigURL + `"}]}`
	for name := range map[string]struct{}{"signed": {}, "bad signature": {}} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case releasesURL:
					return responseWithBody(http.StatusOK, body), nil
				case sumsURL:
					return responseWithBody(http.StatusOK, validSums), nil
				case sigURL:
					if name == "signed" {
						return responseWithBody(http.StatusOK, signRelease(testKey, validSums, "v1.2.3")), nil
					}
					return responseWithBody(http.StatusOK, "not a signature"), nil
				}
				return responseWithBody(http.StatusNotFound, "not found"), nil
			})}
			u := &Updater{ReleasesURL: releasesURL, HTTPClient: client, GOOS: "linux", GOARCH: "amd64"}
			_, err := u.Check("v1.2.2")
			if name == "bad signature" {
				if err == nil || !strings.Contains(err.Error(), "signature") {
					t.Fatalf("Check accepted a bad signature: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Check rejected a signed release: %v", err)
			}
		})
	}
}

func TestCheckRejectsSignedReleaseWithoutValidInstaller(t *testing.T) {
	const releasesURL = "https://api.github.com/repos/allisonhere/tidemail/releases/latest"
	const sumsURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS"
	const sigURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS.sig"
	cases := map[string]struct {
		body string
		sums string
		want string
	}{
		"missing asset": {
			body: `{"tag_name":"v1.2.3","assets":[{"name":"tidemail-linux-x86_64.tar.gz","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-linux-x86_64.tar.gz"},{"name":"SHA256SUMS","browser_download_url":"` + sumsURL + `"},{"name":"SHA256SUMS.sig","browser_download_url":"` + sigURL + `"}]}`,
			sums: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  install.sh\n",
			want: "no valid install.sh asset",
		},
		"missing checksum": {
			body: `{"tag_name":"v1.2.3","assets":[{"name":"tidemail-linux-x86_64.tar.gz","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-linux-x86_64.tar.gz"},{"name":"install.sh","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh"},{"name":"SHA256SUMS","browser_download_url":"` + sumsURL + `"},{"name":"SHA256SUMS.sig","browser_download_url":"` + sigURL + `"}]}`,
			sums: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other\n",
			want: "no valid checksum for install.sh",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case releasesURL:
					return responseWithBody(http.StatusOK, tc.body), nil
				case sumsURL:
					return responseWithBody(http.StatusOK, tc.sums), nil
				case sigURL:
					return responseWithBody(http.StatusOK, signRelease(testKey, tc.sums, "v1.2.3")), nil
				}
				return responseWithBody(http.StatusNotFound, "not found"), nil
			})}
			u := &Updater{ReleasesURL: releasesURL, HTTPClient: client, GOOS: "linux", GOARCH: "amd64"}
			if _, err := u.Check("v1.2.2"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Check error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCheckRejectsReleaseWithoutSignature(t *testing.T) {
	const releasesURL = "https://api.github.com/repos/allisonhere/tidemail/releases/latest"
	const body = `{"tag_name":"v1.2.3","assets":[{"name":"tidemail-linux-x86_64.tar.gz","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/tidemail-linux-x86_64.tar.gz"},{"name":"SHA256SUMS","browser_download_url":"https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS"}]}`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == releasesURL {
			return responseWithBody(http.StatusOK, body), nil
		}
		return responseWithBody(http.StatusNotFound, "not found"), nil
	})}
	u := &Updater{ReleasesURL: releasesURL, HTTPClient: client, GOOS: "linux", GOARCH: "amd64"}
	if _, err := u.Check("v1.2.2"); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Fatalf("Check accepted a release without a signature: %v", err)
	}
}

func TestIsSHA256Hex(t *testing.T) {
	valid := []string{
		strings.Repeat("0", 64),
		strings.Repeat("9", 64),
		strings.Repeat("a", 64),
		strings.Repeat("f", 64),
		strings.Repeat("A", 64),
		strings.Repeat("F", 64),
		strings.Repeat("0aF9", 16),
	}
	for _, v := range valid {
		if !isSHA256Hex(v) {
			t.Errorf("isSHA256Hex(%q) = false, want true", v)
		}
	}
	invalid := []string{
		"",
		strings.Repeat("a", 63),
		strings.Repeat("a", 65),
		strings.Repeat("/", 64),
		strings.Repeat(":", 64),
		strings.Repeat("`", 64),
		strings.Repeat("g", 64),
		strings.Repeat("@", 64),
		strings.Repeat("G", 64),
		strings.Repeat("a", 63) + " ",
	}
	for _, v := range invalid {
		if isSHA256Hex(v) {
			t.Errorf("isSHA256Hex(%q) = true, want false", v)
		}
	}
}

func TestVerifiedManualInstallCommandRejectsInvalidMetadata(t *testing.T) {
	validURL := "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh"
	validDigest := strings.Repeat("a", 64)
	cases := map[string]ReleaseInfo{
		"empty url":                  {Version: "v1.2.3", InstallScriptSHA256: validDigest},
		"empty digest":               {Version: "v1.2.3", InstallScriptURL: validURL},
		"untrusted host":             {Version: "v1.2.3", InstallScriptURL: "https://evil.example/install.sh", InstallScriptSHA256: validDigest},
		"wrong tag on trusted host":  {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/v9.9.9/install.sh", InstallScriptSHA256: validDigest},
		"wrong path on trusted host": {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install-other.sh", InstallScriptSHA256: validDigest},
		"malformed url":              {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/%zz/install.sh", InstallScriptSHA256: validDigest},
		"wrong prefix":               {Version: "v1.2.3", InstallScriptURL: "https://github.com/other/releases/download/v1.2.3/install.sh", InstallScriptSHA256: validDigest},
		"wrong suffix":               {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh.bak", InstallScriptSHA256: validDigest},
		"unsafe quote":               {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/v\"1/install.sh", InstallScriptSHA256: validDigest},
		"unsafe dollar":              {Version: "v1.2.3", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/$v/install.sh", InstallScriptSHA256: validDigest},
		"invalid digest":             {Version: "v1.2.3", InstallScriptURL: validURL, InstallScriptSHA256: "not-a-digest"},
		"unstable version":           {Version: "dev", InstallScriptURL: "https://github.com/allisonhere/tidemail/releases/download/dev/install.sh", InstallScriptSHA256: validDigest},
		"upper/lower digest":         {Version: "v1.2.3", InstallScriptURL: validURL, InstallScriptSHA256: strings.Repeat("A", 64)},
	}
	for name, release := range cases {
		got := VerifiedManualInstallCommand(release)
		if name == "upper/lower digest" {
			if got == "" {
				t.Errorf("%s: valid uppercase digest was rejected", name)
			}
			continue
		}
		if got != "" {
			t.Errorf("%s: VerifiedManualInstallCommand returned %q, want empty", name, got)
		}
	}
}

func TestVerifyReleaseMetadataRejectsUntrustedOrInvalidInstaller(t *testing.T) {
	const sums = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  install.sh\n"
	cases := map[string]struct {
		installURL string
		sums       string
		wantDigest string
		wantErr    string
	}{
		"untrusted installer URL": {
			installURL: "https://evil.example/install.sh",
			sums:       sums,
			wantErr:    "no valid install.sh asset",
		},
		"trusted host wrong path": {
			installURL: "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install-other.sh",
			sums:       sums,
			wantErr:    "no valid install.sh asset",
		},
		"trusted host wrong tag": {
			installURL: "https://github.com/allisonhere/tidemail/releases/download/v9.9.9/install.sh",
			sums:       sums,
			wantErr:    "no valid install.sh asset",
		},
		"invalid installer digest": {
			installURL: "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh",
			sums:       "nothex  install.sh\n",
			wantErr:    "no valid checksum for install.sh",
		},
		"valid installer digest": {
			installURL: "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh",
			sums:       sums,
			wantDigest: strings.Repeat("a", 64),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			const sumsURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS"
			const sigURL = "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/SHA256SUMS.sig"
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case sumsURL:
					return responseWithBody(http.StatusOK, tc.sums), nil
				case sigURL:
					return responseWithBody(http.StatusOK, signRelease(testKey, tc.sums, "v1.2.3")), nil
				}
				return responseWithBody(http.StatusNotFound, "not found"), nil
			})}
			u := &Updater{HTTPClient: client}
			info := ReleaseInfo{
				Version:          "v1.2.3",
				ChecksumsURL:     sumsURL,
				SignatureURL:     sigURL,
				InstallScriptURL: tc.installURL,
			}
			err := u.verifyReleaseMetadata(&info)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("verifyReleaseMetadata error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("verifyReleaseMetadata: %v", err)
			}
			if info.InstallScriptSHA256 != tc.wantDigest {
				t.Fatalf("installer digest = %q, want %q", info.InstallScriptSHA256, tc.wantDigest)
			}
		})
	}
}

func TestManualUpdateCommandUsesOwningPackageManager(t *testing.T) {
	setUpdatesManagedExternally(t, "")
	stubOwnerProbe(t, "pacman", "tidemail-bin\n", nil)
	if got, want := ManualUpdateCommand(), "sudo pacman -Syu tidemail-bin"; got != want {
		t.Fatalf("ManualUpdateCommand() = %q, want %q", got, want)
	}
}

func TestManualUpdateCommandEmptyWithoutPackageOwner(t *testing.T) {
	setUpdatesManagedExternally(t, "")
	stubOwnerProbeWith(t, nil, "", errors.New("no owner"), "", errors.New("not foreign"))
	if got := ManualUpdateCommand(); got != "" {
		t.Fatalf("ManualUpdateCommand() = %q, want empty", got)
	}
}

func TestInstallDestinationWritableNoError(t *testing.T) {
	_, err := InstallDestinationWritable()
	if err != nil {
		t.Fatalf("InstallDestinationWritable: %v", err)
	}
}

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func responseWithBody(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// slowArchiveClient serves the release through a real local HTTP server so the
// client's deadlines apply, sending the archive in chunks with gap between them.
func slowArchiveClient(t *testing.T, timeout time.Duration, archive []byte, sums string, chunks int, gap time.Duration) *http.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS.sig") {
			_, _ = io.WriteString(w, signRelease(testKey, sums, "v1.2.3"))
			return
		}
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS") {
			_, _ = io.WriteString(w, sums)
			return
		}
		size := (len(archive) + chunks - 1) / chunks
		for i := 0; i < len(archive); i += size {
			_, _ = w.Write(archive[i:min(i+size, len(archive))])
			w.(http.Flusher).Flush()
			select {
			case <-time.After(gap):
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Timeout: timeout, Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = "http", target.Host
		return http.DefaultTransport.RoundTrip(req)
	})}
}

// A download slower than the client's request timeout must still finish
// while data keeps arriving.
func TestDownloadOutlastsTheRequestTimeout(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", strings.Repeat("payload ", 4096))
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	updater := &Updater{HTTPClient: slowArchiveClient(t, 100*time.Millisecond, archive, sums, 5, 60*time.Millisecond)}
	if _, err := updater.Download(ReleaseInfo{Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL}); err != nil {
		t.Fatalf("a slow but steady download failed: %v", err)
	}
}

func TestDownloadGivesUpWhenDataStops(t *testing.T) {
	previous := downloadStallTimeout
	downloadStallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { downloadStallTimeout = previous })
	archive := testArchive(t, "tidemail-linux-x86_64", strings.Repeat("payload ", 4096))
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	updater := &Updater{HTTPClient: slowArchiveClient(t, 0, archive, sums, 2, time.Second)}
	_, err := updater.Download(ReleaseInfo{Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL})
	if !errors.Is(err, errDownloadStalled) {
		t.Fatalf("a stalled download must fail as stalled, got %v", err)
	}
}

func stagedDirs(t *testing.T, tmp string) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(tmp, "tide-update-*"))
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

// A failed download leaves no staging directory behind.
func TestDownloadCleansUpWhenItFails(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	missing := testArchive(t, "something-else", "x")
	sums := sha256Hex(missing) + "  tidemail-linux-x86_64.tar.gz\n"
	for name, client := range map[string]*http.Client{
		"checksum mismatch": archiveServer(missing, "deadbeef  tidemail-linux-x86_64.tar.gz\n"),
		"binary missing":    archiveServer(missing, sums),
	} {
		_, err := (&Updater{HTTPClient: client}).Download(ReleaseInfo{Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL})
		if err == nil {
			t.Fatalf("%s: expected an error", name)
		}
		if dirs := stagedDirs(t, tmp); len(dirs) != 0 {
			t.Fatalf("%s left %v behind", name, dirs)
		}
	}
}

// Install removes the staged download once the binary is in place, but keeps
// it when the user must run a manual command that copies from it.
func TestInstallRemovesTheStagedDownload(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	archive := testArchive(t, "tidemail-linux-x86_64", "new")
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	download := func() DownloadedAsset {
		asset, err := (&Updater{HTTPClient: archiveServer(archive, sums)}).Download(ReleaseInfo{Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL})
		if err != nil || asset.TempDir == "" {
			t.Fatalf("download: %v (dir %q)", err, asset.TempDir)
		}
		return asset
	}

	current := filepath.Join(t.TempDir(), "tide")
	if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	asset := download()
	if _, err := New().Install(asset, current); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(asset.TempDir); !os.IsNotExist(err) {
		t.Fatalf("staged download survived a successful install: %v", err)
	}

	oldHome, oldWritable := userHomeDir, dirWritable
	t.Cleanup(func() { userHomeDir, dirWritable = oldHome, oldWritable })
	userHomeDir = func() (string, error) { return "", os.ErrNotExist }
	dirWritable = func(string) error { return os.ErrPermission }
	asset = download()
	result, err := New().Install(asset, current)
	if err != nil || !result.RequiresManual {
		t.Fatalf("expected a manual install: %+v %v", result, err)
	}
	if _, err := os.Stat(asset.BinaryPath); err != nil {
		t.Fatalf("the manual command needs the staged binary: %v", err)
	}
}

const (
	testMaxArchiveBytes  = 128 << 20
	testMaxUnpackedBytes = 512 << 20
	testMaxArchiveFiles  = 16
)

// zeroReader yields count zero bytes without allocating a buffer that size.
type zeroReader struct {
	remaining int64
}

func (z *zeroReader) Read(p []byte) (int, error) {
	if z.remaining <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > z.remaining {
		n = int(z.remaining)
	}
	clear(p[:n])
	z.remaining -= int64(n)
	return n, nil
}

func TestDownloadRejectsOversizedArchive(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	checksumRequests := 0
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case testDownloadURL:
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/gzip"}},
				Body:       io.NopCloser(&zeroReader{remaining: testMaxArchiveBytes + 1}),
			}, nil
		case testChecksumsURL:
			checksumRequests++
			return responseWithBody(http.StatusOK, ""), nil
		default:
			return responseWithBody(http.StatusNotFound, "not found"), nil
		}
	})}
	_, err := (&Updater{HTTPClient: client}).Download(ReleaseInfo{
		Version:      "v1.2.3",
		AssetName:    "tidemail-linux-x86_64",
		DownloadURL:  testDownloadURL,
		ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
	})
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("expected oversized-archive error, got: %v", err)
	}
	if checksumRequests != 0 {
		t.Fatalf("checksum URL requested %d times for an oversized archive", checksumRequests)
	}
	if dirs := stagedDirs(t, tmp); len(dirs) != 0 {
		t.Fatalf("oversized download left %v behind", dirs)
	}
}

func TestDownloadAcceptsArchiveAtSizeLimit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	h := sha256.New()
	if _, err := io.Copy(h, &zeroReader{remaining: testMaxArchiveBytes}); err != nil {
		t.Fatal(err)
	}
	sums := hex.EncodeToString(h.Sum(nil)) + "  tidemail-linux-x86_64.tar.gz\n"
	checksumRequests := 0
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case testDownloadURL:
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/gzip"}},
				Body:       io.NopCloser(&zeroReader{remaining: testMaxArchiveBytes}),
			}, nil
		case testChecksumsURL:
			checksumRequests++
			return responseWithBody(http.StatusOK, sums), nil
		case testSignatureURL:
			return responseWithBody(http.StatusOK, signRelease(testKey, sums, "v1.2.3")), nil
		default:
			return responseWithBody(http.StatusNotFound, "not found"), nil
		}
	})}
	_, err := (&Updater{HTTPClient: client}).Download(ReleaseInfo{
		Version:      "v1.2.3",
		AssetName:    "tidemail-linux-x86_64",
		DownloadURL:  testDownloadURL,
		ChecksumsURL: testChecksumsURL, SignatureURL: testSignatureURL,
	})
	if err == nil {
		t.Fatal("expected gzip error after the checksum passed")
	}
	if strings.Contains(err.Error(), "larger than") {
		t.Fatalf("archive at the exact size limit was rejected: %v", err)
	}
	if checksumRequests != 1 {
		t.Fatalf("checksum URL requested %d times, want 1", checksumRequests)
	}
	if dirs := stagedDirs(t, tmp); len(dirs) != 0 {
		t.Fatalf("failed extraction left %v behind", dirs)
	}
}

type tarTestEntry struct {
	name     string
	content  string
	typeflag byte
}

func multiEntryTarGz(t *testing.T, entries []tarTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		typeflag := entry.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     entry.name,
			Mode:     0o755,
			Typeflag: typeflag,
			Size:     int64(len(entry.content)),
			ModTime:  time.Unix(1710000000, 0),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %q: %v", entry.name, err)
		}
		if entry.content == "" {
			continue
		}
		if _, err := tw.Write([]byte(entry.content)); err != nil {
			t.Fatalf("write tar content %q: %v", entry.name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buf.Bytes()
}

func headerOnlyTarGz(t *testing.T, name string, size int64) []byte {
	t.Helper()
	return headerOnlyTarGzType(t, name, size, tar.TypeReg)
}

func headerOnlyTarGzType(t *testing.T, name string, size int64, typeflag byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{
		Name:     name,
		Mode:     0o755,
		Typeflag: typeflag,
		Size:     size,
		ModTime:  time.Unix(1710000000, 0),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("write tar header: %v", err)
	}
	// The payload is deliberately omitted: extractTarGz must reject on the
	// header before it ever tries to read the body.
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func writeArchive(t *testing.T, archive []byte) (path, dest string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "update.tar.gz")
	if err := os.WriteFile(path, archive, 0o600); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return path, t.TempDir()
}

func TestExtractTarGzRejectsTooManyFiles(t *testing.T) {
	regular := make([]tarTestEntry, 0, testMaxArchiveFiles)
	for i := 0; i < testMaxArchiveFiles; i++ {
		regular = append(regular, tarTestEntry{name: "file-" + strconv.Itoa(i), content: "x"})
	}
	regular = append(regular, tarTestEntry{name: "tidemail-linux-x86_64", content: "binary"})

	dirs := make([]tarTestEntry, 0, testMaxArchiveFiles)
	for i := 0; i < testMaxArchiveFiles; i++ {
		dirs = append(dirs, tarTestEntry{name: "dir-" + strconv.Itoa(i) + "/", typeflag: tar.TypeDir})
	}
	dirs = append(dirs, tarTestEntry{name: "tidemail-linux-x86_64", content: "binary"})

	for name, entries := range map[string][]tarTestEntry{
		"regular files": regular,
		"non-regular":   dirs,
	} {
		t.Run(name, func(t *testing.T) {
			path, dest := writeArchive(t, multiEntryTarGz(t, entries))
			_, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
			if err == nil || !strings.Contains(err.Error(), "too many files") {
				t.Fatalf("expected too-many-files error, got: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dest, "tidemail-linux-x86_64")); !os.IsNotExist(statErr) {
				t.Fatalf("target extracted despite the file limit: %v", statErr)
			}
		})
	}
}

func TestExtractTarGzRejectsUnpackedSizeOverLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		header   string
		typeflag byte
	}{
		"target entry":      {header: "tidemail-linux-x86_64", typeflag: tar.TypeReg},
		"skipped entry":     {header: "notes.txt", typeflag: tar.TypeReg},
		"non-regular entry": {header: "notes.txt", typeflag: 'Z'},
	} {
		t.Run(name, func(t *testing.T) {
			path, dest := writeArchive(t, headerOnlyTarGzType(t, tc.header, testMaxUnpackedBytes+1, tc.typeflag))
			_, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
			if err == nil || !strings.Contains(err.Error(), "unpacks to more than") {
				t.Fatalf("expected unpacked-size error, got: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dest, "tidemail-linux-x86_64")); !os.IsNotExist(statErr) {
				t.Fatalf("target created despite the size limit: %v", statErr)
			}
		})
	}

	// Each skipped entry is under the limit on its own, but together they push
	// the target over it: the limit must track the running total.
	t.Run("cumulative skipped entries", func(t *testing.T) {
		path, dest := writeArchive(t, tarWithSkippedZeros(t, 100, testMaxUnpackedBytes-100, "x"))
		_, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
		if err == nil || !strings.Contains(err.Error(), "unpacks to more than") {
			t.Fatalf("expected unpacked-size error, got: %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(dest, "tidemail-linux-x86_64")); !os.IsNotExist(statErr) {
			t.Fatalf("target created despite the cumulative size limit: %v", statErr)
		}
	})
}

func tarWithSkippedZeros(t *testing.T, firstSize, secondSize int64, targetContent string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		t.Fatalf("create gzip writer: %v", err)
	}
	tw := tar.NewWriter(gz)
	for i, size := range []int64{firstSize, secondSize} {
		hdr := &tar.Header{
			Name:    "notes-" + strconv.Itoa(i),
			Mode:    0o644,
			Size:    size,
			ModTime: time.Unix(1710000000, 0),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %q: %v", hdr.Name, err)
		}
		if _, err := io.Copy(tw, &zeroReader{remaining: size}); err != nil {
			t.Fatalf("write skipped entry %q: %v", hdr.Name, err)
		}
	}
	hdr := &tar.Header{
		Name:    "tidemail-linux-x86_64",
		Mode:    0o755,
		Size:    int64(len(targetContent)),
		ModTime: time.Unix(1710000000, 0),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("write target header: %v", err)
	}
	if _, err := tw.Write([]byte(targetContent)); err != nil {
		t.Fatalf("write target content: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buf.Bytes()
}

func TestExtractTarGzAcceptsAtLimits(t *testing.T) {
	t.Run("max files", func(t *testing.T) {
		entries := make([]tarTestEntry, 0, testMaxArchiveFiles)
		for i := 0; i < testMaxArchiveFiles-1; i++ {
			entries = append(entries, tarTestEntry{name: "file-" + strconv.Itoa(i), content: "x"})
		}
		entries = append(entries, tarTestEntry{name: "tidemail-linux-x86_64", content: "binary"})
		path, dest := writeArchive(t, multiEntryTarGz(t, entries))
		got, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
		if err != nil {
			t.Fatalf("extractTarGz returned error: %v", err)
		}
		data, err := os.ReadFile(got)
		if err != nil {
			t.Fatalf("read extracted binary: %v", err)
		}
		if string(data) != "binary" {
			t.Fatalf("extracted binary = %q, want binary", data)
		}
	})

	t.Run("zero-byte binary", func(t *testing.T) {
		path, dest := writeArchive(t, multiEntryTarGz(t, []tarTestEntry{{name: "tidemail-linux-x86_64"}}))
		got, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
		if err != nil {
			t.Fatalf("extractTarGz returned error: %v", err)
		}
		data, err := os.ReadFile(got)
		if err != nil {
			t.Fatalf("read extracted binary: %v", err)
		}
		if len(data) != 0 {
			t.Fatalf("extracted binary length = %d, want 0", len(data))
		}
	})

	for _, size := range []int64{testMaxUnpackedBytes, testMaxUnpackedBytes - 1} {
		t.Run("declared size "+strconv.FormatInt(size, 10), func(t *testing.T) {
			path, dest := writeArchive(t, headerOnlyTarGz(t, "tidemail-linux-x86_64", size))
			_, err := extractTarGz(path, dest, "tidemail-linux-x86_64")
			if err == nil {
				t.Fatal("expected a payload read error on a header-only archive")
			}
			if strings.Contains(err.Error(), "unpacks to more than") {
				t.Fatalf("size at the boundary was rejected: %v", err)
			}
		})
	}
}
