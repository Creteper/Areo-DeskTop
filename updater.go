package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const githubReleaseLatestAPI = "https://api.github.com/repos/Creteper/Areo-DeskTop/releases/latest"

// appVersion is overridden at release build time via -ldflags "-X main.appVersion=vX.Y.Z".
var appVersion = "v0.3.0"

type UpdateStatus struct {
	State          string `json:"state"` // "idle" | "checking" | "available" | "downloading" | "verifying" | "installing" | "up-to-date" | "error"
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	AssetURL       string `json:"assetUrl,omitempty"`
	ChecksumURL    string `json:"checksumUrl,omitempty"`
	Progress       int    `json:"progress"` // 0..100
	VerifiedSHA256 string `json:"verifiedSha256,omitempty"`
	Error          string `json:"error,omitempty"`
}

type ghReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghReleaseResponse struct {
	TagName string           `json:"tag_name"`
	HTMLURL string           `json:"html_url"`
	Body    string           `json:"body"`
	Assets  []ghReleaseAsset `json:"assets"`
}

// compareSemver returns 1 if a > b, -1 if a < b, 0 if equal.
func compareSemver(a, b string) int {
	parse := func(s string) [3]int {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		if idx := strings.IndexAny(s, "-+"); idx >= 0 {
			s = s[:idx]
		}
		parts := strings.Split(s, ".")
		var out [3]int
		for i := 0; i < 3 && i < len(parts); i++ {
			v, _ := strconv.Atoi(parts[i])
			out[i] = v
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func isTrustedGitHubDownloadURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" ||
		host == "objects.githubusercontent.com" ||
		host == "release-assets.githubusercontent.com" ||
		strings.HasSuffix(host, ".githubusercontent.com")
}

func parseSHA256Sums(content string, targetAssetName string) (string, bool) {
	wantName := strings.TrimSpace(targetAssetName)
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hashHex := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		name = filepath.Base(name)
		if len(hashHex) != 64 {
			continue
		}
		if strings.EqualFold(name, wantName) {
			return hashHex, true
		}
	}
	return "", false
}

func isCurrentDirWritable() bool {
	exePath := getExecutablePath()
	if exePath == "" {
		return false
	}
	dir := filepath.Dir(exePath)
	tmp, err := os.CreateTemp(dir, ".areo-write-check-*")
	if err != nil {
		return false
	}
	name := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(name)
	return true
}

func selectReleaseAsset(assets []ghReleaseAsset, preferPortable bool) (asset ghReleaseAsset, checksumURL string, ok bool) {
	for _, a := range assets {
		if strings.EqualFold(a.Name, "SHA256SUMS.txt") {
			checksumURL = a.BrowserDownloadURL
		}
	}

	goos := runtime.GOOS
	goarch := runtime.GOARCH
	needle := fmt.Sprintf("-%s-%s", goos, goarch)

	var portable, installer, fallback ghReleaseAsset
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if !strings.Contains(lower, needle) {
			continue
		}
		if goos == "windows" {
			if strings.HasSuffix(lower, "-portable.exe") {
				portable = a
			} else if strings.HasSuffix(lower, "-installer.exe") {
				installer = a
			} else if strings.HasSuffix(lower, ".exe") && fallback.Name == "" {
				fallback = a
			}
		} else if strings.HasSuffix(lower, ".tar.gz") {
			fallback = a
		}
	}

	if goos == "windows" {
		if preferPortable && portable.Name != "" {
			return portable, checksumURL, true
		}
		if installer.Name != "" {
			return installer, checksumURL, true
		}
		if portable.Name != "" {
			return portable, checksumURL, true
		}
	}
	if fallback.Name != "" {
		return fallback, checksumURL, true
	}
	return ghReleaseAsset{}, checksumURL, false
}

func checkLatestGitHubRelease(ctx context.Context) (UpdateStatus, error) {
	st := UpdateStatus{
		State:          "checking",
		CurrentVersion: appVersion,
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubReleaseLatestAPI, nil)
	if err != nil {
		st.State = "error"
		st.Error = err.Error()
		return st, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Areo-DeskTop/"+appVersion)

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		st.State = "error"
		st.Error = "检查更新失败，请检查网络连接"
		return st, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		st.State = "error"
		st.Error = fmt.Sprintf("GitHub Release 接口返回 HTTP %d", resp.StatusCode)
		return st, errors.New(st.Error)
	}

	var rel ghReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&rel); err != nil {
		st.State = "error"
		st.Error = "解析版本信息失败"
		return st, err
	}

	st.LatestVersion = strings.TrimSpace(rel.TagName)
	st.ReleaseURL = rel.HTMLURL
	st.ReleaseNotes = strings.TrimSpace(rel.Body)

	if st.LatestVersion == "" || compareSemver(st.LatestVersion, appVersion) <= 0 {
		st.State = "up-to-date"
		return st, nil
	}

	asset, checksumURL, found := selectReleaseAsset(rel.Assets, isCurrentDirWritable())
	if !found {
		st.State = "error"
		st.Error = fmt.Sprintf("未找到适配 %s/%s 的安装包", runtime.GOOS, runtime.GOARCH)
		return st, errors.New(st.Error)
	}

	st.State = "available"
	st.AssetName = asset.Name
	st.AssetURL = asset.BrowserDownloadURL
	st.ChecksumURL = checksumURL
	return st, nil
}

// downloadAndVerifyAsset downloads the release asset and strictly verifies its SHA-256 hash
// against the release's SHA256SUMS.txt before returning the local file path.
func downloadAndVerifyAsset(
	ctx context.Context,
	st UpdateStatus,
	onProgress func(pct int),
) (localPath string, verifiedHash string, err error) {
	if !isTrustedGitHubDownloadURL(st.AssetURL) {
		return "", "", errors.New("安全拒绝：下载地址非 GitHub 官方 HTTPS 域名")
	}
	if !isTrustedGitHubDownloadURL(st.ChecksumURL) {
		return "", "", errors.New("安全拒绝：该版本缺少官方 SHA256SUMS.txt 校验文件，已中止自动更新")
	}

	client := &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			if !isTrustedGitHubDownloadURL(req.URL.String()) {
				return errors.New("安全拒绝：重定向目标非 GitHub 官方域名")
			}
			return nil
		},
	}

	// 1. Fetch official SHA256SUMS.txt first
	sumReq, err := http.NewRequestWithContext(ctx, http.MethodGet, st.ChecksumURL, nil)
	if err != nil {
		return "", "", err
	}
	sumReq.Header.Set("User-Agent", "Areo-DeskTop/"+appVersion)
	sumResp, err := client.Do(sumReq)
	if err != nil {
		return "", "", fmt.Errorf("下载 SHA256SUMS.txt 失败: %v", err)
	}
	defer sumResp.Body.Close()
	if sumResp.StatusCode < 200 || sumResp.StatusCode >= 300 {
		return "", "", fmt.Errorf("获取校验文件失败 (HTTP %d)", sumResp.StatusCode)
	}
	sumRaw, err := io.ReadAll(io.LimitReader(sumResp.Body, 64*1024))
	if err != nil {
		return "", "", err
	}
	expectedHash, ok := parseSHA256Sums(string(sumRaw), st.AssetName)
	if !ok {
		return "", "", fmt.Errorf("安全拒绝：SHA256SUMS.txt 中未找到 %s 的哈希值", st.AssetName)
	}

	// 2. Download binary to isolated temp folder while computing streaming SHA-256
	updateDir := filepath.Join(os.TempDir(), "Areo-DeskTop-Update")
	if err := os.MkdirAll(updateDir, 0o700); err != nil {
		return "", "", err
	}
	targetFile := filepath.Join(updateDir, filepath.Base(st.AssetName))
	_ = os.Remove(targetFile)

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, st.AssetURL, nil)
	if err != nil {
		return "", "", err
	}
	dlReq.Header.Set("User-Agent", "Areo-DeskTop/"+appVersion)
	dlResp, err := client.Do(dlReq)
	if err != nil {
		return "", "", fmt.Errorf("下载更新包失败: %v", err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
		return "", "", fmt.Errorf("下载更新包失败 (HTTP %d)", dlResp.StatusCode)
	}

	f, err := os.OpenFile(targetFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return "", "", err
	}
	hasher := sha256.New()
	total := dlResp.ContentLength
	var written int64
	lastPct := -1
	buf := make([]byte, 32*1024)
	for {
		n, rErr := dlResp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.Remove(targetFile)
				return "", "", wErr
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			if total > 0 && onProgress != nil {
				pct := int(written * 100 / total)
				if pct > 100 {
					pct = 100
				}
				if pct != lastPct {
					lastPct = pct
					onProgress(pct)
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = f.Close()
			_ = os.Remove(targetFile)
			return "", "", rErr
		}
	}
	_ = f.Close()

	// 3. Mandatory constant-time SHA-256 verification; delete file immediately on mismatch!
	actualHash := strings.ToLower(hex.EncodeToString(hasher.Sum(nil)))
	if len(actualHash) != len(expectedHash) || subtle.ConstantTimeCompare([]byte(actualHash), []byte(expectedHash)) != 1 {
		_ = os.Remove(targetFile)
		return "", "", errors.New("安全校验失败：下载文件 SHA-256 哈希值不匹配，已自动删除")
	}

	return targetFile, actualHash, nil
}

// applyVerifiedUpdate launches the verified installer or performs atomic binary swap + relaunch.
func applyVerifiedUpdate(localFile string) error {
	if runtime.GOOS != "windows" {
		return ShellExecuteOpen(filepath.Dir(localFile))
	}
	lower := strings.ToLower(localFile)
	if strings.HasSuffix(lower, "-installer.exe") {
		// Silent NSIS upgrade; installer replaces binary and relaunches
		cmd := exec.Command(localFile, "/S")
		return cmd.Start()
	}

	// Atomic portable/in-place exe replacement after current PID exits
	exePath := getExecutablePath()
	if exePath == "" {
		return errors.New("无法定位当前程序路径")
	}
	pid := os.Getpid()
	scriptPath := filepath.Join(filepath.Dir(localFile), "apply-update.ps1")
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$pidToWait = %d
$src = '%s'
$dst = '%s'
for ($i = 0; $i -lt 40; $i++) {
    if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }
    Start-Sleep -Milliseconds 250
}
Start-Sleep -Milliseconds 300
Copy-Item -Path $src -Destination $dst -Force
Start-Process -FilePath $dst
Remove-Item -Path $src -Force -ErrorAction SilentlyContinue
`, pid, strings.ReplaceAll(localFile, "'", "''"), strings.ReplaceAll(exePath, "'", "''"))

	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass",
		"-File", scriptPath,
	)
	return cmd.Start()
}
