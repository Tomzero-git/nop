package main

/*
util.go —— 通用工具层
职责：下载、哈希校验、归档解压、磁盘统计等与业务无关的文件/网络操作。
*/
import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Go1.21+ 内置max，低版本兼容兜底
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// progressWriter 包装 io.Writer，定期打印下载进度
type progressWriter struct {
	writer    io.Writer
	total     int64
	written   int64
	lastPrint time.Time
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	n, err := pw.writer.Write(p)
	pw.written += int64(n)

	now := time.Now()
	if now.Sub(pw.lastPrint) >= 2*time.Second || (pw.total > 0 && pw.written >= pw.total) {
		if pw.total > 0 {
			pct := float64(pw.written) / float64(pw.total) * 100
			say("download_progress", pct, humanSize(pw.written), humanSize(pw.total))
		} else {
			say("download_progress_unknown", humanSize(pw.written))
		}
		pw.lastPrint = now
	}
	return n, err
}

func downloadFile(url, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errf("download_fail", resp.StatusCode, url)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}

	writer := &progressWriter{
		writer:    out,
		total:     resp.ContentLength,
		lastPrint: time.Now(),
	}

	written, copyErr := io.Copy(writer, resp.Body)
	closeErr := out.Close()

	fmt.Println() // 换行，结束进度输出

	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}

	say("download_done", humanSize(written))
	return nil
}

func fetchText(url string) (string, error) {
	return fetchTextTimeout(url, 0)
}

// fetchTextTimeout 与 fetchText 相同，但带超时；timeout<=0 表示不设超时。
// 版本索引查询这类"等待用户"的请求必须有超时，否则网络半死时会卡住整个命令。
func fetchTextTimeout(url string, timeout time.Duration) (string, error) {
	client := http.DefaultClient
	if timeout > 0 {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errf("fetch_fail", resp.StatusCode, url)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func calcFileSha256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// isHex64 判断是否为 64 位十六进制字符串（sha256 裸哈希）
func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// findSha256 从 SHASUMS 文本里找到指定文件对应的哈希
func findSha256(shasumText, fileName string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(shasumText))
	for scanner.Scan() {
		parts := strings.Fields(scanner.Text())
		if len(parts) < 2 {
			continue
		}
		// 部分发行版的校验文件里文件名带前导 '*' 或 './'
		name := strings.TrimPrefix(parts[1], "*")
		name = strings.TrimPrefix(name, "./")
		if name == fileName {
			return parts[0], nil
		}
	}
	return "", errf("err_checksum_notfound", fileName)
}

func verifySha256(filePath, expectHash string) error {
	localHash, err := calcFileSha256(filePath)
	if err != nil {
		return errf("err_hash_calc", err)
	}
	if !strings.EqualFold(localHash, strings.TrimSpace(expectHash)) {
		return errf("err_hash_mismatch", expectHash, localHash)
	}
	return nil
}

// safeJoin 防止归档里的 ../ 逃逸出目标目录，同时拒绝绝对路径
func safeJoin(targetDir, name string) (string, error) {
	// 拒绝绝对路径（如 /etc/passwd）
	if filepath.IsAbs(name) {
		return "", errf("err_abs_path", name)
	}

	cleanTarget := filepath.Clean(targetDir)
	fullPath := filepath.Clean(filepath.Join(cleanTarget, name))
	if fullPath != cleanTarget && !strings.HasPrefix(fullPath, cleanTarget+string(os.PathSeparator)) {
		return "", errf("err_illegal_path", name)
	}
	return fullPath, nil
}

// stripPath 去掉归档条目名前 strip 层目录；层级不足返回空表示跳过
func stripPath(name string, strip int) string {
	name = strings.TrimPrefix(name, "./")
	parts := strings.Split(name, "/")
	if len(parts) <= strip {
		return ""
	}
	return strings.Join(parts[strip:], "/")
}

// tarFileMode 取完整权限位（含 setuid/setgid/sticky），无损还原归档权限
func tarFileMode(h *tar.Header) os.FileMode {
	return os.FileMode(h.Mode) & 0o7777
}

// writeFileFromTar 写入普通文件，写完后显式 Chmod 绕开 umask，
// 保证 bin/node、bin/go 这类可执行位被精确还原。
func writeFileFromTar(tarReader *tar.Reader, fullPath string, mode os.FileMode) error {
	outFile, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(outFile, tarReader)
	closeErr := outFile.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Chmod(fullPath, mode)
}

func extractTarGz(srcFile, targetDir string, strip int) error {
	reader, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer reader.Close()
	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return err
	}
	defer gzReader.Close()
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}
	tarReader := tar.NewReader(gzReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := stripPath(header.Name, strip)
		if name == "" {
			continue
		}
		fullPath, err := safeJoin(targetDir, name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			mode := tarFileMode(header)
			if err := os.MkdirAll(fullPath, mode); err != nil {
				return err
			}
			// MkdirAll 对已存在目录不改权限，显式 Chmod 与归档保持一致
			if err := os.Chmod(fullPath, mode); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			if err := writeFileFromTar(tarReader, fullPath, tarFileMode(header)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// node 官方包里 bin/npm、bin/npx 是符号链接，丢了 npm 就不可用
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Symlink(header.Linkname, fullPath); err != nil {
				return err
			}
		case tar.TypeLink:
			linkTarget, err := safeJoin(targetDir, stripPath(header.Linkname, strip))
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				return err
			}
			_ = os.Remove(fullPath)
			if err := os.Link(linkTarget, fullPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func extractZip(srcFile, targetDir string, strip int) error {
	reader, err := zip.OpenReader(srcFile)
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}
	for _, f := range reader.File {
		name := stripPath(filepath.FromSlash(f.Name), strip)
		if name == "" {
			continue
		}
		fullPath, err := safeJoin(targetDir, name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(fullPath, f.Mode()); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		perm := f.Mode().Perm()
		if perm == 0 {
			perm = 0644
		}
		outFile, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(outFile, rc)
		closeErr := outFile.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if err := os.Chmod(fullPath, perm); err != nil {
			return err
		}
	}
	return nil
}

// ============================================================
// 安装包描述
// ============================================================

// verifyArtifact 校验下载产物。
// 上游提供校验文件时比对 sha256；未提供时明确提示并跳过，不做静默放行。
func verifyArtifact(art artifact, filePath string) error {
	expect := art.checksumRaw
	if expect == "" && art.checksumURL != "" {
		say("checksum_start")
		text, err := fetchText(art.checksumURL)
		if err != nil {
			if art.checksumOptional {
				say("checksum_skip", err)
				return nil
			}
			return errf("err_checksum_fetch", err)
		}
		if isHex64(strings.TrimSpace(text)) {
			// 部分上游（如 Go 官方 .sha256）只给裸哈希，没有文件名列
			expect = strings.TrimSpace(text)
		} else if expect, err = findSha256(text, art.checksumKey); err != nil {
			return err
		}
	}
	if expect == "" {
		say("checksum_no_file")
		return nil
	}
	if err := verifySha256(filePath, expect); err != nil {
		return err
	}
	say("checksum_pass")
	return nil
}

// ============================================================
// 交互、格式化、辅助函数
// ============================================================

func confirm(prompt string) bool {
	line, err := readTTYLine(prompt + " (y/N) ")
	if err != nil {
		return false
	}
	l := strings.ToLower(strings.TrimSpace(line))
	return l == "y" || l == "yes"
}

// sanitizeFileName 把上游文件名收敛成安全文件名，杜绝路径分隔符与 ..
func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "..", "")
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '.', r == '-', r == '_', r == '+':
			return r
		}
		return '_'
	}, name)
	if name == "" {
		name = "download"
	}
	return name
}

// displayWidth 计算字符串的显示宽度，中日韩等宽字符按 2 列计
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r >= '\u1100' && (r <= '\u115f' || r == '\u2329' || r == '\u232a' ||
			r >= '\u2e80' && r <= '\ua4cf' || r >= '\uac00' && r <= '\ud7a3' ||
			r >= '\uf900' && r <= '\ufaff' || r >= '\ufe30' && r <= '\ufe6f' ||
			r >= '\uff00' && r <= '\uff60' || r >= '\uffe0' && r <= '\uffe6') {
			w += 2
			continue
		}
		w++
	}
	return w
}

func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-displayWidth(s)))
}

func padLeft(s string, width int) string {
	return strings.Repeat(" ", max(0, width-displayWidth(s))) + s
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// dirSize 统计目录占用；跳过符号链接，避免把链接目标重复计入
func dirSize(path string) int64 {
	var size int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			size += fi.Size()
		}
		return nil
	})
	return size
}

// compareVersion 数字段按数值比较，非数字段按字符串比较。
// 规则：数字段始终大于非数字段，确保预发布版本排在正式版之前
// （1.0.0-beta.1 < 1.0.0，符合语义化版本规范）。
func compareVersion(a, b string) int {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool {
			return r == '.' || r == '-' || r == '+' || r == '_'
		})
	}

	as, bs := split(a), split(b)
	for i := 0; i < max(len(as), len(bs)); i++ {
		x, y := "0", "0"
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}

		xn, xe := strconv.Atoi(x)
		yn, ye := strconv.Atoi(y)

		if xe == nil && ye == nil {
			// 都是数字段，按数值比较
			if xn != yn {
				return cmp.Compare(xn, yn)
			}
		} else if xe == nil && ye != nil {
			// x 是数字、y 是非数字 → 正式版 > 预发布
			return 1
		} else if xe != nil && ye == nil {
			// x 是非数字、y 是数字 → 预发布 < 正式版
			return -1
		} else {
			// 都是非数字段，按字典序比较（alpha < beta < rc）
			if x != y {
				return cmp.Compare(x, y)
			}
		}
	}
	return 0
}
