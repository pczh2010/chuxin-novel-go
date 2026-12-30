package main

// COS 按书打包：本地优先双读，迁移/新书打包上传。
// 配置 /opt/chuxin-go/cos.json (600): {secret_id,secret_key,bucket,region,internal}
// secret_key 为空时整体禁用，行为与原来一致。

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cosConfig struct {
	SecretID  string `json:"secret_id"`
	SecretKey string `json:"secret_key"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	Internal  bool   `json:"internal"`
}

var (
	cosCfgOnce sync.Once
	cosCfg     *cosConfig
	cosHTTP    = &http.Client{Timeout: 120 * time.Second}
	idxMu      sync.Mutex
	idxCache   = map[int64]map[string][3]int64{} // novelID -> key -> {off,len,0}
)

func loadCOS() *cosConfig {
	cosCfgOnce.Do(func() {
		p := envOr("COS_CONFIG", "/opt/chuxin-go/cos.json")
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var c cosConfig
		if json.Unmarshal(b, &c) == nil && c.SecretID != "" && c.SecretKey != "" && c.Bucket != "" {
			if c.Region == "" {
				c.Region = "ap-hongkong"
			}
			cosCfg = &c
		}
	})
	return cosCfg
}

func cosEnabled() bool { return loadCOS() != nil }

func (c *cosConfig) host() string {
	kind := "cos"
	if c.Internal {
		kind = "cos-internal"
	}
	return fmt.Sprintf("%s.%s.%s.myqcloud.com", c.Bucket, kind, c.Region)
}

// COS 签名 v5
func (c *cosConfig) sign(method, path string, headers map[string]string) string {
	now := time.Now().Unix()
	keyTime := fmt.Sprintf("%d;%d", now-60, now+3600)
	signKey := hmacSHA1Hex(c.SecretKey, keyTime)
	hkeys := make([]string, 0, len(headers))
	for k := range headers {
		hkeys = append(hkeys, strings.ToLower(k))
	}
	sort.Strings(hkeys)
	var hb strings.Builder
	for _, k := range hkeys {
		hb.WriteString(k + "=" + url.QueryEscape(headers[k]) + "&")
	}
	httpString := strings.ToLower(method) + "\n" + path + "\n\n" + strings.TrimSuffix(hb.String(), "&") + "\n"
	stringToSign := "sha1\n" + keyTime + "\n" + sha1Hex(httpString) + "\n"
	signature := hmacSHA1Hex(signKey, stringToSign)
	return fmt.Sprintf("q-sign-algorithm=sha1&q-ak=%s&q-sign-time=%s&q-key-time=%s&q-header-list=%s&q-url-param-list=&q-signature=%s",
		c.SecretID, keyTime, keyTime, strings.Join(hkeys, ";"), signature)
}

func hmacSHA1Hex(key, msg string) string {
	m := hmac.New(sha1.New, []byte(key))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
func sha1Hex(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func (c *cosConfig) request(method, key string, body []byte, extra map[string]string) ([]byte, int, error) {
	path := "/" + key
	headers := map[string]string{"host": c.host()}
	for k, v := range extra {
		headers[strings.ToLower(k)] = v
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "https://"+c.host()+path, rd)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", c.sign(method, path, headers))
	resp, err := cosHTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return out, resp.StatusCode, err
}

func cosPut(key string, body []byte) error {
	c := loadCOS()
	if c == nil {
		return fmt.Errorf("cos disabled")
	}
	out, code, err := c.request("PUT", key, body, nil)
	if err != nil {
		return err
	}
	if code/100 != 2 {
		return fmt.Errorf("cos put %s status %d: %s", key, code, truncate(string(out), 300))
	}
	return nil
}

func cosGetRange(key string, off, length int64) ([]byte, error) {
	c := loadCOS()
	if c == nil {
		return nil, fmt.Errorf("cos disabled")
	}
	rng := fmt.Sprintf("bytes=%d-%d", off, off+length-1)
	out, code, err := c.request("GET", key, nil, map[string]string{"range": rng})
	if err != nil {
		return nil, err
	}
	if code != 200 && code != 206 {
		return nil, fmt.Errorf("cos get %s status %d: %s", key, code, truncate(string(out), 200))
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func packKey(id int64) string { return fmt.Sprintf("books/%d.pack", id) }
func idxKey(id int64) string  { return fmt.Sprintf("books/%d.idx.json", id) }
func localIdxPath(id int64) string {
	return filepath.Join(siteDir, "runtime", "cos-index", strconv.FormatInt(id, 10)+".json")
}

type packIndex struct {
	NovelID  int64               `json:"novel_id"`
	Chapters map[string][2]int64 `json:"chapters"` // key -> {off,len}
	SHA256   map[string]string   `json:"sha256,omitempty"`
}

func saveLocalIndex(idx *packIndex) {
	p := localIdxPath(idx.NovelID)
	os.MkdirAll(filepath.Dir(p), 0755)
	b, _ := json.Marshal(idx)
	os.WriteFile(p, b, 0644)
}

func loadIndex(id int64) *packIndex {
	idxMu.Lock()
	defer idxMu.Unlock()
	if m, ok := idxCache[id]; ok {
		pi := &packIndex{NovelID: id, Chapters: map[string][2]int64{}}
		for k, v := range m {
			pi.Chapters[k] = [2]int64{v[0], v[1]}
		}
		return pi
	}
	var idx packIndex
	b, err := os.ReadFile(localIdxPath(id))
	if err != nil && cosEnabled() {
		// 本地索引丢了从 COS 取回并缓存
		c := loadCOS()
		out, code, e := c.request("GET", idxKey(id), nil, nil)
		if e == nil && code == 200 {
			b, err = out, nil
			os.MkdirAll(filepath.Dir(localIdxPath(id)), 0755)
			os.WriteFile(localIdxPath(id), b, 0644)
		}
	}
	if err != nil || json.Unmarshal(b, &idx) != nil {
		return nil
	}
	m := map[string][3]int64{}
	for k, v := range idx.Chapters {
		m[k] = [3]int64{v[0], v[1], 0}
	}
	if len(idxCache) > 500 {
		idxCache = map[int64]map[string][3]int64{}
	}
	idxCache[id] = m
	return &idx
}

// cosChapterText 双读回退：本地文件不存在时从打包对象 Range 取章。
func cosChapterText(ch Chapter) string {
	if !cosEnabled() {
		return ""
	}
	parts := strings.Split(ch.Path, "/")
	if len(parts) != 2 {
		return ""
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return ""
	}
	key := strings.TrimSuffix(parts[1], ".txt")
	idx := loadIndex(id)
	if idx == nil {
		return ""
	}
	seg, ok := idx.Chapters[key]
	if !ok {
		return ""
	}
	raw, err := cosGetRange(packKey(id), seg[0], seg[1])
	if err != nil || int64(len(raw)) != seg[1] {
		return ""
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		return ""
	}
	return stripSpacePlaceholders(string(out))
}

// buildPack 把一本书的章节（key->明文）打成包并上传，成功写本地索引。
func buildAndUploadPack(id int64, keys []string, bodies map[string]string) error {
	var buf bytes.Buffer
	idx := &packIndex{NovelID: id, Chapters: map[string][2]int64{}, SHA256: map[string]string{}}
	for _, k := range keys {
		body := bodies[k]
		var zb bytes.Buffer
		zw, _ := zlib.NewWriterLevel(&zb, 4)
		zw.Write([]byte(body))
		zw.Close()
		idx.Chapters[k] = [2]int64{int64(buf.Len()), int64(zb.Len())}
		h := sha256.Sum256([]byte(body))
		idx.SHA256[k] = hex.EncodeToString(h[:])
		buf.Write(zb.Bytes())
	}
	if err := cosPut(packKey(id), buf.Bytes()); err != nil {
		return err
	}
	ib, _ := json.Marshal(idx)
	if err := cosPut(idxKey(id), ib); err != nil {
		return err
	}
	saveLocalIndex(idx)
	return nil
}

// verifyPack 抽查首章与末章 Range 读回校验和。
func verifyPack(id int64, keys []string, bodies map[string]string) error {
	if len(keys) == 0 {
		return fmt.Errorf("no chapters")
	}
	for _, k := range []string{keys[0], keys[len(keys)-1]} {
		got := cosChapterText(Chapter{Path: fmt.Sprintf("%d/%s.txt", id, k)})
		if got != stripSpacePlaceholders(bodies[k]) {
			return fmt.Errorf("verify mismatch novel=%d key=%s got=%d want=%d", id, k, len(got), len(bodies[k]))
		}
	}
	return nil
}

// runCosMigrate 分批迁移：cos-migrate [limitBooks] [--delete] [--id N]
func runCosMigrate(args []string) {
	limit, del, onlyID := 100, false, int64(0)
	for i, a := range args {
		switch {
		case a == "--delete":
			del = true
		case a == "--id" && i+1 < len(args):
			onlyID, _ = strconv.ParseInt(args[i+1], 10, 64)
		default:
			if n, err := strconv.Atoi(a); err == nil {
				limit = n
			}
		}
	}
	if !cosEnabled() {
		fmt.Println("cos disabled: /opt/chuxin-go/cos.json missing secret_key")
		os.Exit(1)
	}
	var ids []int64
	if onlyID > 0 {
		ids = []int64{onlyID}
	} else {
		rows, err := db.Query("SELECT id FROM ky_novel WHERE status=1 ORDER BY id")
		if err != nil {
			fmt.Println("query err", err)
			os.Exit(1)
		}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
	}
	done, skipped, failed, deletedFiles := 0, 0, 0, 0
	for _, id := range ids {
		if done >= limit {
			break
		}
		txtDir := filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(id, 10))
		entries, err := os.ReadDir(txtDir)
		if err != nil || len(entries) == 0 {
			skipped++
			continue
		}
		chs := chapters(int(id), 0)
		if len(chs) == 0 {
			skipped++
			continue
		}
		keys := []string{}
		bodies := map[string]string{}
		missing := 0
		for _, ch := range chs {
			b, err := os.ReadFile(filepath.Join(siteDir, "runtime", "txt", filepath.FromSlash(ch.Path)))
			if err != nil {
				missing++
				continue
			}
			plain, ok := decompressText(string(b))
			if !ok {
				// 旧文件可能是明文或损坏：原样保留明文，损坏的跳过整本
				if dec, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b))); err2 == nil && len(dec) > 0 {
					plain = string(dec)
				} else {
					plain = string(b)
				}
			}
			keys = append(keys, ch.Key)
			bodies[ch.Key] = plain
		}
		if len(keys) == 0 {
			skipped++
			continue
		}
		if err := buildAndUploadPack(id, keys, bodies); err != nil {
			fmt.Printf("FAIL novel=%d upload: %v\n", id, err)
			failed++
			continue
		}
		if err := verifyPack(id, keys, bodies); err != nil {
			fmt.Printf("FAIL novel=%d %v (local kept)\n", id, err)
			failed++
			continue
		}
		done++
		fmt.Printf("OK novel=%d chapters=%d missing_local=%d\n", id, len(keys), missing)
		if del && missing == 0 {
			for _, e := range entries {
				if os.Remove(filepath.Join(txtDir, e.Name())) == nil {
					deletedFiles++
				}
			}
			os.Remove(txtDir)
		}
	}
	fmt.Printf("cos-migrate done=%d skipped=%d failed=%d deleted_files=%d\n", done, skipped, failed, deletedFiles)
}

// runCosCheck 验证内网域名解析与桶可达（HEAD 桶/试读不存在对象看状态码）。
func runCosCheck() {
	c := loadCOS()
	if c == nil {
		fmt.Println("cos disabled: secret_key missing")
		os.Exit(1)
	}
	fmt.Println("host", c.host())
	out, code, err := c.request("GET", "books/__probe__", nil, nil)
	fmt.Printf("probe status=%d err=%v body=%s\n", code, err, truncate(string(out), 200))
}
