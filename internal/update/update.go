package update

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// checksumsAssetName is the release asset listing the SHA-256 of every archive.
// The updater verifies its signature (see signature.go) and then the downloaded
// archive against it, and refuses to install when either does not match or is
// missing, so a tampered release can't be auto-installed as arbitrary code.
const checksumsAssetName = "SHA256SUMS"

// installScriptAssetName is the installer published in the signed release.
const installScriptAssetName = "install.sh"

// Limits keep a malicious or corrupt release from filling the disk or
// unpacking without bound. They are checked by the installed binary against
// the release that replaces it, so a release that outgrows them strands every
// user on the version before it: keep them several times the size of a real
// release (a stripped binary is about 92 MiB, its archive about 16 MiB).
const (
	maxArchiveBytes = 128 << 20
	maxUnpackedSize = 512 << 20 // all tar entry payloads together
	maxFiles        = 16
)

const defaultReleasesURL = "https://api.github.com/repos/allisonhere/tidemail/releases/latest"
const binaryName = "tidemail"

// ErrUpdatesManagedExternally reports that the package manager owns updates
// for this build.
var ErrUpdatesManagedExternally = errors.New("updates are managed by the package manager")

// Updater checks GitHub releases and installs the asset matching the current platform. -allie
type Updater struct {
	ReleasesURL string
	HTTPClient  *http.Client
	GOOS        string
	GOARCH      string
	// signers overrides releaseSigners in tests.
	signers string
}

// ReleaseInfo is the normalized release and asset metadata the UI needs after a check. -allie
type ReleaseInfo struct {
	Version             string
	PublishedAt         time.Time
	Summary             string
	Body                string
	AssetName           string
	DownloadURL         string
	ChecksumsURL        string
	SignatureURL        string
	InstallScriptURL    string
	InstallScriptSHA256 string
}

// CheckResult reports whether a newer stable release is available for the running version. -allie
type CheckResult struct {
	CurrentVersion string
	Latest         ReleaseInfo
	Available      bool
}

// DownloadedAsset points at the extracted update payload staged for installation. -allie
type DownloadedAsset struct {
	Release     ReleaseInfo
	ArchivePath string
	BinaryPath  string
	// TempDir holds the archive and binary; Install removes it once it is no
	// longer needed.
	TempDir string
}

// InstallResult tells the UI whether Tide was replaced directly or needs a manual command. -allie
type InstallResult struct {
	Version         string
	ExecutablePath  string
	RequiresManual  bool
	ManualCommand   string
	Restartable     bool
	ShadowedPath    string
	ShadowedCommand string
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Body        string        `json:"body"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
}

func New() *Updater {
	return &Updater{
		ReleasesURL: defaultReleasesURL,
		HTTPClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (u *Updater) Check(currentVersion string) (CheckResult, error) {
	if UpdatesManagedByPackageManager() {
		return CheckResult{}, ErrUpdatesManagedExternally
	}
	client := u.httpClient()
	req, err := http.NewRequest(http.MethodGet, u.releasesURL(), nil)
	if err != nil {
		return CheckResult{}, fmt.Errorf("build update check request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tide-update-check")

	resp, err := client.Do(req)
	if err != nil {
		return CheckResult{}, fmt.Errorf("check latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return CheckResult{}, fmt.Errorf("release check failed: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return CheckResult{}, fmt.Errorf("decode latest release: %w", err)
	}

	assetName, err := u.assetName()
	if err != nil {
		return CheckResult{}, err
	}

	var downloadURL, checksumsURL, signatureURL, installScriptURL string
	for _, asset := range release.Assets {
		switch asset.Name {
		case assetName + ".tar.gz":
			downloadURL = asset.DownloadURL
		case checksumsAssetName:
			checksumsURL = asset.DownloadURL
		case signatureAssetName:
			signatureURL = asset.DownloadURL
		case installScriptAssetName:
			installScriptURL = asset.DownloadURL
		}
	}
	if downloadURL == "" {
		return CheckResult{}, fmt.Errorf("latest release %s does not have asset %s.tar.gz", release.TagName, assetName)
	}
	if !TrustedAssetHost(downloadURL) {
		return CheckResult{}, fmt.Errorf("latest release %s has an untrusted download host", release.TagName)
	}

	info := ReleaseInfo{
		Version:          strings.TrimSpace(release.TagName),
		PublishedAt:      release.PublishedAt,
		Summary:          summarizeReleaseNotes(release.Body),
		Body:             strings.TrimSpace(release.Body),
		AssetName:        assetName,
		DownloadURL:      downloadURL,
		ChecksumsURL:     checksumsURL,
		SignatureURL:     signatureURL,
		InstallScriptURL: installScriptURL,
	}
	available := IsNewerVersion(info.Version, currentVersion)
	if available {
		if err := u.verifyReleaseMetadata(&info); err != nil {
			return CheckResult{}, err
		}
	}
	return CheckResult{
		CurrentVersion: currentVersion,
		Latest:         info,
		Available:      available,
	}, nil
}

// verifyReleaseMetadata verifies the signed checksums before the UI offers an
// update or a manual install command. It records the installer digest only when
// that asset is hosted on GitHub and listed in the signed checksums.
func (u *Updater) verifyReleaseMetadata(info *ReleaseInfo) error {
	if info.ChecksumsURL == "" || info.SignatureURL == "" {
		return fmt.Errorf("release %s is not signed yet; refusing to offer it", info.Version)
	}
	list, err := u.fetchSmallAsset("checksums", info.ChecksumsURL)
	if err != nil {
		return err
	}
	signature, err := u.fetchSmallAsset("signature", info.SignatureURL)
	if err != nil {
		return err
	}
	signers := u.signers
	if signers == "" {
		signers = releaseSigners
	}
	if err := verifySignature(signers, list, signature, info.Version); err != nil {
		return fmt.Errorf("release %s: %w; refusing to offer it", info.Version, err)
	}
	sums := parseChecksums(bytes.NewReader(list))
	if !validReleaseInstallerURL(*info) {
		return fmt.Errorf("release %s has no valid %s asset", info.Version, installScriptAssetName)
	}
	digest, ok := sums[installScriptAssetName]
	if !ok || !isSHA256Hex(digest) {
		return fmt.Errorf("release %s has no valid checksum for %s", info.Version, installScriptAssetName)
	}
	info.InstallScriptSHA256 = strings.ToLower(strings.TrimSpace(digest))
	return nil
}

func validReleaseInstallerURL(release ReleaseInfo) bool {
	version := strings.TrimSpace(release.Version)
	url := strings.TrimSpace(release.InstallScriptURL)
	if version == "" || !IsStableVersion(version) || !TrustedAssetHost(url) {
		return false
	}
	return url == "https://github.com/allisonhere/tidemail/releases/download/"+version+"/install.sh"
}

func isSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func (u *Updater) Download(release ReleaseInfo) (DownloadedAsset, error) {
	// Integrity is enforced before anything from the archive touches disk as an
	// executable: the download host must be GitHub, the SHA256SUMS asset must
	// carry a valid signature for this version, and the archive's SHA-256 must
	// match it. A release missing either is rejected rather than installed
	// unverified.
	if !TrustedAssetHost(release.DownloadURL) {
		return DownloadedAsset{}, fmt.Errorf("refusing to download update from untrusted host: %s", release.DownloadURL)
	}
	if release.ChecksumsURL == "" {
		return DownloadedAsset{}, fmt.Errorf("release %s has no %s asset; refusing to install unverified update", release.Version, checksumsAssetName)
	}
	if release.SignatureURL == "" {
		return DownloadedAsset{}, fmt.Errorf("release %s: %w", release.Version, ErrNotSigned)
	}

	// The archive is the one large transfer. The client's Timeout caps the
	// whole request, body included, so a slow link would cut the download off
	// partway. Allow any total time instead, as long as data keeps arriving:
	// the stall timer cancels the request after a quiet spell, which also
	// bounds the wait for the response to start.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stall := time.AfterFunc(downloadStallTimeout, cancel)
	defer stall.Stop()
	client := u.assetClient()
	client.Timeout = 0
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, release.DownloadURL, nil)
	if err != nil {
		return DownloadedAsset{}, fmt.Errorf("build download request: %w", err)
	}
	req.Header.Set("User-Agent", "tide-update-download")

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			err = errDownloadStalled
		}
		return DownloadedAsset{}, fmt.Errorf("download update %s: %w", release.Version, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return DownloadedAsset{}, fmt.Errorf("download failed: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	tmpDir, err := os.MkdirTemp("", "tide-update-*")
	if err != nil {
		return DownloadedAsset{}, fmt.Errorf("create update temp dir: %w", err)
	}
	// A failed download leaves nothing behind; a successful one is handed to
	// Install, which removes the directory when it is done with it.
	staged := false
	defer func() {
		if !staged {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	archivePath := filepath.Join(tmpDir, release.AssetName+".tar.gz")
	archiveFile, err := os.Create(archivePath)
	if err != nil {
		return DownloadedAsset{}, fmt.Errorf("create archive file: %w", err)
	}
	n, err := io.Copy(archiveFile, io.LimitReader(stallReader{resp.Body, stall}, maxArchiveBytes+1))
	if err != nil {
		archiveFile.Close()
		if ctx.Err() != nil {
			err = errDownloadStalled
		}
		return DownloadedAsset{}, fmt.Errorf("download update %s: %w", release.Version, err)
	}
	if n > maxArchiveBytes {
		archiveFile.Close()
		return DownloadedAsset{}, fmt.Errorf("update archive is larger than %d bytes", maxArchiveBytes)
	}
	if err := archiveFile.Close(); err != nil {
		return DownloadedAsset{}, fmt.Errorf("close archive file: %w", err)
	}

	if err := u.verifyArchiveChecksum(release, archivePath); err != nil {
		return DownloadedAsset{}, err
	}

	binaryPath, err := extractTarGz(archivePath, tmpDir, release.AssetName)
	if err != nil {
		return DownloadedAsset{}, err
	}
	if err := os.Chmod(binaryPath, 0o755); err != nil {
		return DownloadedAsset{}, fmt.Errorf("mark update binary executable: %w", err)
	}

	staged = true
	return DownloadedAsset{
		Release:     release,
		ArchivePath: archivePath,
		BinaryPath:  binaryPath,
		TempDir:     tmpDir,
	}, nil
}

// downloadStallTimeout is how long an update download may go without receiving
// any data before it is abandoned. A variable so tests can shorten it.
var downloadStallTimeout = 30 * time.Second

var errDownloadStalled = errors.New("download stalled: no data received for a while")

// stallReader restarts the stall timer every time data arrives.
type stallReader struct {
	r     io.Reader
	timer *time.Timer
}

func (s stallReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.timer.Reset(downloadStallTimeout)
	}
	return n, err
}

// fetchSmallAsset downloads a release asset that describes the archives.
func (u *Updater) fetchSmallAsset(what, address string) ([]byte, error) {
	if !TrustedAssetHost(address) {
		return nil, fmt.Errorf("refusing to fetch %s from untrusted host: %s", what, address)
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("build %s request: %w", what, err)
	}
	req.Header.Set("User-Agent", "tide-update-checksums")

	resp, err := u.assetClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", what, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s failed: HTTP %d", what, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", what, err)
	}
	return data, nil
}

// verifyArchiveChecksum downloads the release's SHA256SUMS asset, verifies its
// signature, and confirms the on-disk archive's SHA-256 matches the entry for
// its filename. Any problem — untrusted host, download failure, bad signature,
// missing entry, or mismatch — is a hard error so a tampered or corrupt archive
// is never extracted and installed.
func (u *Updater) verifyArchiveChecksum(release ReleaseInfo, archivePath string) error {
	list, err := u.fetchSmallAsset("checksums", release.ChecksumsURL)
	if err != nil {
		return err
	}
	signature, err := u.fetchSmallAsset("signature", release.SignatureURL)
	if err != nil {
		return err
	}
	signers := u.signers
	if signers == "" {
		signers = releaseSigners
	}
	if err := verifySignature(signers, list, signature, release.Version); err != nil {
		return fmt.Errorf("release %s: %w; nothing was installed", release.Version, err)
	}

	sums := parseChecksums(bytes.NewReader(list))
	want, ok := sums[release.AssetName+".tar.gz"]
	if !ok {
		return fmt.Errorf("%s does not list a checksum for %s.tar.gz", checksumsAssetName, release.AssetName)
	}

	got, err := sha256File(archivePath)
	if err != nil {
		return fmt.Errorf("hash downloaded archive: %w", err)
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("update checksum mismatch for %s.tar.gz: expected %s, got %s", release.AssetName, want, got)
	}
	return nil
}

// parseChecksums reads `sha256sum`-style lines ("<hex>␠␠<name>") into a
// filename→hash map, tolerating the binary-mode "*name" marker.
func parseChecksums(r io.Reader) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		out[name] = strings.ToLower(fields[0])
	}
	return out
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// TrustedAssetHost restricts downloads (updates, plugin installs) to GitHub-hosted HTTPS URLs so a
// tampered API response can't redirect the updater to an attacker's host.
func TrustedAssetHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "githubusercontent.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

// TrustedRedirects is an http.Client CheckRedirect that follows a redirect only
// to an address trusted accepts, so a download that starts on a trusted host
// cannot be bounced somewhere else.
func TrustedRedirects(trusted func(rawURL string) bool) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if !trusted(req.URL.String()) {
			return fmt.Errorf("refusing redirect to untrusted host %s", req.URL.Host)
		}
		return nil
	}
}

func (u *Updater) Install(asset DownloadedAsset, currentExec string) (InstallResult, error) {
	result := InstallResult{
		Version:        asset.Release.Version,
		ExecutablePath: currentExec,
	}
	// The staged download is needed only until the binary is in place, or by
	// the manual install command, which copies from it.
	defer func() {
		if asset.TempDir != "" && !result.RequiresManual {
			_ = os.RemoveAll(asset.TempDir)
		}
	}()
	if asset.BinaryPath == "" {
		return result, fmt.Errorf("downloaded update has no binary path")
	}
	if currentExec == "" {
		return result, fmt.Errorf("current executable path is empty")
	}
	if UpdatesManagedByPackageManager() {
		result.RequiresManual = true
		result.ManualCommand = PackageManagerUpdateCommand()
		return result, nil
	}

	// Never write beside a package-managed binary: the copy would shadow it
	// and desync the package manager's file list.
	if owner, owned := owningPackage(currentExec); owned {
		result.RequiresManual = true
		result.ManualCommand = owner.UpdateCommand()
		if result.ManualCommand == "" {
			result.ManualCommand = manualInstallCommand(asset.BinaryPath, currentExec)
		}
		return result, nil
	}

	targetExec, err := installTarget(currentExec, true)
	if err != nil {
		result.RequiresManual = true
		result.ManualCommand = manualInstallCommand(asset.BinaryPath, currentExec)
		return result, nil
	}
	result.ExecutablePath = targetExec

	nextPath := targetExec + ".new"
	backupPath := targetExec + ".bak"
	_ = os.Remove(nextPath)
	_ = os.Remove(backupPath)

	if err := copyExecutable(asset.BinaryPath, nextPath); err != nil {
		return result, fmt.Errorf("stage update binary: %w", err)
	}

	_, statErr := os.Stat(targetExec)
	targetExists := statErr == nil
	if statErr != nil && !os.IsNotExist(statErr) {
		return result, fmt.Errorf("stat current executable: %w", statErr)
	}

	if targetExists {
		if err := os.Rename(targetExec, backupPath); err != nil {
			return result, fmt.Errorf("backup current executable: %w", err)
		}
	}

	if err := os.Rename(nextPath, targetExec); err != nil {
		if targetExists {
			_ = os.Rename(backupPath, targetExec)
		}
		return result, fmt.Errorf("replace executable: %w", err)
	}

	if targetExists {
		_ = os.Remove(backupPath)
	}
	result.Restartable = true
	if shadowedBy(currentExec, targetExec) {
		result.ShadowedPath = currentExec
		result.ShadowedCommand = removeCommand(currentExec)
	}
	return result, nil
}

func IsStableVersion(v string) bool {
	_, ok := parseVersion(v)
	return ok
}

func IsNewerVersion(latest, current string) bool {
	if latest == "" || current == "" {
		return false
	}
	lv, lok := parseVersion(latest)
	cv, cok := parseVersion(current)
	if lok && cok {
		return compareParsedVersions(lv, cv) > 0
	}
	// If either version is not a valid semver, we cannot reliably compare,
	// so don't claim an update is available.
	return false
}

type parsedVersion struct {
	major int
	minor int
	patch int
}

func parseVersion(v string) (parsedVersion, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return parsedVersion{}, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return parsedVersion{}, false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return parsedVersion{}, false
	}
	patch, err := strconv.Atoi(parts[2])
	if err != nil {
		return parsedVersion{}, false
	}
	return parsedVersion{major: major, minor: minor, patch: patch}, true
}

func compareParsedVersions(a, b parsedVersion) int {
	switch {
	case a.major != b.major:
		return cmp(a.major, b.major)
	case a.minor != b.minor:
		return cmp(a.minor, b.minor)
	default:
		return cmp(a.patch, b.patch)
	}
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func summarizeReleaseNotes(body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return "New TideMail release available."
	}
	for _, block := range strings.Split(body, "\n\n") {
		line := strings.Join(strings.Fields(strings.TrimSpace(block)), " ")
		if line == "" {
			continue
		}
		if len(line) > 140 {
			return line[:137] + "..."
		}
		return line
	}
	return "New TideMail release available."
}

func (u *Updater) httpClient() *http.Client {
	if u != nil && u.HTTPClient != nil {
		return u.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// assetClient downloads release files. Unlike the release check, it may only
// be redirected between GitHub's own hosts.
func (u *Updater) assetClient() *http.Client {
	client := *u.httpClient()
	client.CheckRedirect = TrustedRedirects(TrustedAssetHost)
	return &client
}

func (u *Updater) releasesURL() string {
	if u != nil && u.ReleasesURL != "" {
		return u.ReleasesURL
	}
	return defaultReleasesURL
}

func (u *Updater) assetName() (string, error) {
	goos := runtime.GOOS
	goarch := runtime.GOARCH
	if u != nil && u.GOOS != "" {
		goos = u.GOOS
	}
	if u != nil && u.GOARCH != "" {
		goarch = u.GOARCH
	}

	var arch string
	switch goarch {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	default:
		return "", fmt.Errorf("unsupported architecture: %s", goarch)
	}

	switch goos {
	case "linux", "darwin":
		return "tidemail-" + goos + "-" + arch, nil
	default:
		return "", fmt.Errorf("unsupported OS: %s", goos)
	}
}

func extractTarGz(archivePath, destDir, expectedName string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("open gzip stream: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	files, total := 0, int64(0)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read archive: %w", err)
		}
		files++
		if files > maxFiles {
			return "", fmt.Errorf("update archive has too many files")
		}
		// Count every header's declared payload, not only regular files: a
		// non-regular entry with a large Size would otherwise be skipped and
		// discarded from the compressed stream without touching the limit.
		if hdr.Size < 0 || hdr.Size > maxUnpackedSize-total {
			return "", fmt.Errorf("update archive unpacks to more than %d bytes", maxUnpackedSize)
		}
		total += hdr.Size
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := filepath.Base(hdr.Name)
		if name != expectedName {
			continue
		}

		outPath := filepath.Join(destDir, name)
		outFile, err := os.Create(outPath)
		if err != nil {
			return "", fmt.Errorf("create extracted binary: %w", err)
		}
		if _, err := io.Copy(outFile, io.LimitReader(tr, hdr.Size)); err != nil {
			outFile.Close()
			return "", fmt.Errorf("extract binary: %w", err)
		}
		if err := outFile.Close(); err != nil {
			return "", fmt.Errorf("close extracted binary: %w", err)
		}
		return outPath, nil
	}

	return "", fmt.Errorf("archive does not contain %s", expectedName)
}

// InstallDestinationWritable reports whether the directory containing the current executable allows creating files (same gate as in-place install).
func InstallDestinationWritable() (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	// A package-managed binary is never ours to replace, even though the
	// ~/.local/bin fallback below would happily accept the write.
	if _, owned := owningPackage(exe); owned {
		return false, nil
	}
	if _, err := installTarget(exe, false); err != nil {
		return false, nil
	}
	return true, nil
}

// ManualUpdateCommand is the command to show when a package manager owns the
// running binary. Non-package installs use VerifiedManualInstallCommand, which
// needs the release metadata verified by Check.
func ManualUpdateCommand() string {
	if UpdatesManagedByPackageManager() {
		return PackageManagerUpdateCommand()
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if owner, owned := owningPackage(exe); owned {
		if cmd := owner.UpdateCommand(); cmd != "" {
			return cmd
		}
	}
	return ""
}

// VerifiedManualInstallCommand builds a tag-pinned command from release
// metadata already checked against the signed SHA256SUMS. It downloads only
// the installer named there, checks its digest, and runs it only on a match.
func VerifiedManualInstallCommand(release ReleaseInfo) string {
	digest := strings.ToLower(strings.TrimSpace(release.InstallScriptSHA256))
	if !validReleaseInstallerURL(release) || !isSHA256Hex(digest) {
		return ""
	}
	url := strings.TrimSpace(release.InstallScriptURL)
	const script = `sh -c 'set -e;f=$(mktemp);c(){ rm -f -- "$f";};trap c 0;curl -fsSL --proto =https --tlsv1.2 "%s" -o "$f";h=$(sha256sum "$f" 2>/dev/null||shasum -a 256 "$f" 2>/dev/null||openssl dgst -sha256 -r "$f");[ "${h%%%% *}" = "%s" ]||{ echo "Installer checksum mismatch" >&2;exit 1;};sh "$f"'`
	return fmt.Sprintf(script, url, digest)
}

var (
	userHomeDir = os.UserHomeDir
	dirWritable = ensureDirWritable
)

func installTarget(currentExec string, createFallbackDir bool) (string, error) {
	currentExec = strings.TrimSpace(currentExec)
	if currentExec == "" {
		return "", fmt.Errorf("current executable path is empty")
	}
	currentExec, err := filepath.Abs(currentExec)
	if err != nil {
		return "", err
	}
	if err := dirWritable(filepath.Dir(currentExec)); err == nil {
		return currentExec, nil
	}

	fallback, err := defaultUserInstallPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(fallback)
	if createFallbackDir {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	} else if _, err := os.Stat(dir); err != nil {
		if statErr := dirWritable(filepath.Dir(filepath.Dir(dir))); statErr != nil {
			return "", err
		}
		return fallback, nil
	}
	if err := dirWritable(dir); err != nil {
		return "", err
	}
	return fallback, nil
}

func defaultUserInstallPath() (string, error) {
	home, err := userHomeDir()
	if err != nil {
		return "", err
	}
	home = strings.TrimSpace(home)
	if home == "" {
		return "", fmt.Errorf("home directory is empty")
	}
	return filepath.Join(home, ".local", "bin", binaryName), nil
}

func shadowedBy(candidate, target string) bool {
	candidate = strings.TrimSpace(candidate)
	target = strings.TrimSpace(target)
	if candidate == "" || target == "" {
		return false
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	if candidateAbs == targetAbs {
		return false
	}
	seenCandidate := false
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		path, err := filepath.Abs(filepath.Join(dir, binaryName))
		if err != nil {
			continue
		}
		switch path {
		case targetAbs:
			return seenCandidate
		case candidateAbs:
			seenCandidate = true
		}
	}
	return false
}

func ensureDirWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".tide-update-write-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if closeErr := f.Close(); closeErr != nil {
		_ = os.Remove(name)
		return closeErr
	}
	return os.Remove(name)
}

func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0o755)
}

func manualInstallCommand(binaryPath, target string) string {
	return fmt.Sprintf("sudo install -m 0755 %q %q", binaryPath, target)
}

func removeCommand(path string) string {
	return fmt.Sprintf("sudo rm -f %q", path)
}
