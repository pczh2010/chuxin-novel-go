package main

// 采集公共层：与原 PHP 采集器逐项对齐（限速/清洗/切章/入库格式/封面/简介）

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const chuxinDir = "/opt/chuxin"

var catNameMap = map[int]string{18: "奇幻玄幻", 19: "武侠仙侠", 20: "历史军事", 21: "都市娱乐", 22: "科幻末日", 23: "悬疑灵异", 34: "游戏竞技", 35: "其他"}

func clog(format string, a ...any) {
	fmt.Printf("%s %s\n", time.Now().In(loc).Format("2006-01-02 15:04:05"), fmt.Sprintf(format, a...))
}
func runeLen(s string) int { return utf8.RuneCountInString(s) }
func sleepRand(minS, maxS int) {
	time.Sleep(time.Duration(minS*1000+rand.Intn((maxS-minS)*1000)) * time.Millisecond)
}

// fetch 与 PHP fetch() 一致：请求前随机间隔4-8秒，失败重试，200且>200字节才算成功
func fetchURL(rawurl, referer, proxy string, timeoutSec, minLen int) ([]byte, bool) {
	for try := 0; try < 2; try++ {
		sleepRand(4, 8)
		body, code := httpGet(rawurl, referer, proxy, timeoutSec, false)
		if code == 200 && len(body) > minLen {
			return body, true
		}
		if try == 0 {
			time.Sleep(3 * time.Second)
		}
	}
	return nil, false
}

func httpGet(rawurl, referer, proxy string, timeoutSec int, mobileUA bool) ([]byte, int) {
	tr := &http.Transport{}
	if proxy != "" {
		if pu, err := url.Parse(proxy); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second, Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			return nil
		}}
	req, err := http.NewRequest("GET", rawurl, nil)
	if err != nil {
		return nil, 0
	}
	ua := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	if mobileUA {
		ua = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode
}

func toUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	out, _, err := transform.String(simplifiedchinese.GB18030.NewDecoder(), string(b))
	if err != nil {
		return string(b)
	}
	return out
}

var (
	reScript     = regexp.MustCompile(`(?s)<script.*?</script>`)
	reStyle      = regexp.MustCompile(`(?s)<style.*?</style>`)
	reTag        = regexp.MustCompile(`<[^>]*>`)
	reAdFunc     = regexp.MustCompile(`(?i)\bad\d+\s*\(\s*\)\s*;?`)
	reBr         = regexp.MustCompile(`(?i)<br\s*/?>`)
	reNoticeLine = regexp.MustCompile(`^(请假|请假条|上架感言|完本感言|完结感言|感言|单章|通知|公告|更新说明|更新晚|晚半小时|晚十分钟|卡文|码字中|家里有事|休息一天|停更|断更|恢复更新|延迟更新|推迟更新|今天更新|今晚更新|明天更新|抽奖|活动预告|新书已发|作者的话|作品相关)`)
)

func stripTagsAll(s string) string { return reTag.ReplaceAllString(s, "") }

// 源站段首缩进占位符残留：&nbsp; 字面（含 &amp;nbsp; 双重转义、缺分号）、
// &#160;/&#xa0;、&ensp;/&emsp;/&thinsp;，以及截图样本的 &bp 四连
// （&bp&bp&bp&bp，疑似 &nbsp; 被源站/旧采集器截断后存入正文）。
// 只删这类占位符本身，段首正常缩进由阅读页段落样式承担，不动正文。
// &bp 后跟 = 或字母数字时视为 URL 参数/正常文本，不删，防误删。
var reSpacePlaceholder = regexp.MustCompile(`(?i)(?:&(?:amp;)*(?:nbsp;?|ensp;?|emsp;?|thinsp;?|#0*160;|#x0*a0;))+`)

func countBpPlaceholders(s string) int {
	n := 0
	for i := 0; i+3 <= len(s); i++ {
		if s[i] == '&' && (s[i+1] == 'b' || s[i+1] == 'B') && (s[i+2] == 'p' || s[i+2] == 'P') {
			if i+3 < len(s) {
				c := s[i+3]
				if c == '=' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					continue
				}
			}
			n++
			i += 2
		}
	}
	return n
}

func stripSpacePlaceholders(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	s = reSpacePlaceholder.ReplaceAllString(s, "")
	// &bp：后跟 =/字母数字/_ 视为 URL 参数不删（Go RE2 无预查，手动扫描）
	var b strings.Builder
	for i := 0; i < len(s); {
		if i+3 <= len(s) && s[i] == '&' && (s[i+1] == 'b' || s[i+1] == 'B') && (s[i+2] == 'p' || s[i+2] == 'P') {
			if i+3 < len(s) {
				c := s[i+3]
				if c == '=' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					b.WriteString(s[i : i+3])
					i += 3
					continue
				}
			}
			i += 3
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// cleanText 对齐各 PHP clean_text：去 script/style/标签/ad()，逐行删广告行与通知行
func cleanText(t, adwords string) string {
	t = reScript.ReplaceAllString(t, "")
	t = reStyle.ReplaceAllString(t, "")
	t = reBr.ReplaceAllString(t, "\n")
	t = html.UnescapeString(stripTagsAll(t))
	t = stripSpacePlaceholders(t)
	t = reAdFunc.ReplaceAllString(t, "")
	ad := adwords
	if ad != "" {
		ad += "|"
	}
	adRe := regexp.MustCompile(`(?i)(` + ad + `八零电子书|80电子书|txt808|8080txt|txt02|速读谷|sudugu|8xiaoshuo|奇书网|3qishu|feishuwx|suyingwang|笔趣阁|小说阅读网|免费提供|请大家收藏|更新速度全网最快|本书来自|本书由|首发于|请勿转载|转载请注明|章节错误|点此举报|加入书签|方便阅读|声明[:：]本书|仅供预览|仅供个人|版权归原作者|用户上传之内容|来源[:：]|https?://|www\.[a-z0-9\-]+\.[a-z]{2,}|wap\.[a-z0-9\-]+\.[a-z]{2,}|txt80\.com|txt80\.cc|txt80\.la|txt02\.com|txt53\.com|txt8080\.com|quanben\.io|biquge\.biz|101kan\.com|101kks\.com|xxsy\.net|qtshuxs@163\.com|6899\.cc|kanshu58\.com|shuhaige\.net|shukeba\.com|feisuxs\.com|qb5\.com|wosouxs\.com|sudugu\.org|shudugu\.org|gougoukshu\.com|miguxs\.com|jingpinxswz\.com|maoyanxs\.com|jxs\.biz|xt\.xyz|zww\.xyz|doudou\.co|ksk\.us|read_content_up|用户上传之内容结束|公众号|防盗|请收藏本站|最新章节请|手机阅读|说明[:：]?\s*$)`)
	var keep []string
	for _, ln := range strings.FieldsFunc(t, func(r rune) bool { return r == '\n' || r == '\r' }) {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if adRe.MatchString(ln) && runeLen(ln) < 260 {
			continue
		}
		if runeLen(ln) <= 40 && reNoticeLine.MatchString(ln) {
			continue
		}
		keep = append(keep, ln)
	}
	return strings.Join(keep, "\n")
}

var reUnicodeEsc = regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)

func decU(s string) string {
	if !strings.Contains(s, `\u`) {
		return s
	}
	return reUnicodeEsc.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseInt(m[2:], 16, 32)
		return string(rune(n))
	})
}

// ---- 状态文件（与 PHP 相同格式，flock 串行）----
func withStateLock(stateFile string, fn func(map[string]any) map[string]any) map[string]any {
	lf, _ := os.OpenFile(stateFile+".lock", os.O_CREATE|os.O_RDWR, 0644)
	if lf != nil {
		syscall.Flock(int(lf.Fd()), syscall.LOCK_EX)
		defer func() { syscall.Flock(int(lf.Fd()), syscall.LOCK_UN); lf.Close() }()
	}
	state := map[string]any{}
	if b, err := os.ReadFile(stateFile); err == nil {
		json.Unmarshal(b, &state)
	}
	state = fn(state)
	if b, err := json.MarshalIndent(state, "", "    "); err == nil {
		os.WriteFile(stateFile, b, 0644)
	}
	return state
}
func stateInt(state map[string]any, k string, def int) int {
	if v, ok := state[k].(float64); ok {
		return int(v)
	}
	return def
}

// ---- 章节目录（有序，格式与 ky_novel_chapter.chapter 完全一致）----
type chapEntry struct {
	Title      string `json:"title"`
	Intro      string `json:"intro"`
	UpdateTime int64  `json:"update_time"`
	Issued     int    `json:"issued"`
	Word       int    `json:"word"`
	Reurl      string `json:"reurl"`
	Auto       int    `json:"auto"`
	Path       string `json:"path"`
}
type orderedChapters struct {
	Keys []string
	Map  map[string]*chapEntry
}

func (o *orderedChapters) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range o.Keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(o.Map[k])
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func decodeChapterBlob(blob string) *orderedChapters {
	raw := blob
	if dec, err := base64.StdEncoding.DecodeString(blob); err == nil {
		if zr, err := zlib.NewReader(bytes.NewReader(dec)); err == nil {
			if out, err := io.ReadAll(zr); err == nil {
				raw = string(out)
			}
			zr.Close()
		}
	}
	oc := &orderedChapters{Map: map[string]*chapEntry{}}
	dec := json.NewDecoder(strings.NewReader(raw))
	t, err := dec.Token()
	if err != nil || t != json.Delim('{') {
		return oc
	}
	for dec.More() {
		kt, _ := dec.Token()
		key, _ := kt.(string)
		var e chapEntry
		if err := dec.Decode(&e); err != nil {
			break
		}
		oc.Keys = append(oc.Keys, key)
		ee := e
		oc.Map[key] = &ee
	}
	return oc
}

func encodeChapterBlob(oc *orderedChapters) string {
	b, _ := json.Marshal(oc)
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, 4)
	zw.Write(b)
	zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func compressText(s string) string {
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, 4)
	zw.Write([]byte(s))
	zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
func decompressText(raw string) (string, bool) {
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return raw, false
	}
	zr, err := zlib.NewReader(bytes.NewReader(dec))
	if err != nil {
		return raw, false
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		return raw, false
	}
	return string(out), true
}

func updatedJSON(oc *orderedChapters, now int64) string {
	if len(oc.Keys) == 0 {
		return ""
	}
	lastKey := oc.Keys[len(oc.Keys)-1]
	title := decU(oc.Map[lastKey].Title)
	mk := func(t string) string {
		kb, _ := json.Marshal(lastKey)
		tb, _ := json.Marshal(t)
		return fmt.Sprintf(`{"id":%s,"title":%s,"update_time":%d,"count":%d}`, kb, tb, now, len(oc.Keys))
	}
	s := mk(title)
	if len(s) > 250 {
		r := []rune(title)
		if len(r) > 40 {
			r = r[:40]
		}
		s = mk(string(r))
	}
	return s
}

func newChapKey(title string, used map[string]*chapEntry) string {
	for {
		h := md5.Sum([]byte(fmt.Sprintf("%d%s%d", time.Now().UnixNano(), title, rand.Int63())))
		k := hex.EncodeToString(h[:])[:12]
		if _, ok := used[k]; !ok {
			return k
		}
	}
}

type bookChapter struct{ Title, Body string }

var (
	chapRe    = regexp.MustCompile(`^\s*(?:\[[^\]]*\]\s*)?(?:正文卷?\s*)?(第[0-9０-９一二三四五六七八九十百千零两]+[章节回集篇].{0,60}|序章.{0,40}|楔子.{0,40}|引子.{0,40}|尾声.{0,40}|后记.{0,40}|番外.{0,60}|第[0-9]+卷.{0,50})\s*$`)
	chapRe2   = regexp.MustCompile(`^\d{1,4}[、.．]\s*\S.{0,50}$`)
	chapRe3   = regexp.MustCompile(`^\d{1,4}章[:：].{0,50}$`)
	reBracket = regexp.MustCompile(`^\[[^\]]*\]\s*`)
)

// splitChapters 对齐 txt808/empire 切章：正文<30字丢弃，同名连续章保留较长
func splitChapters(txt, adwords string) []bookChapter {
	var chapters []bookChapter
	var curTitle *string
	var cur []string
	flush := func() {
		if curTitle != nil {
			body := cleanText(strings.Join(cur, "\n"), adwords)
			if runeLen(body) >= 30 {
				chapters = append(chapters, bookChapter{*curTitle, body})
			}
		}
	}
	for _, ln := range strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n") {
		s2 := strings.TrimSpace(ln)
		s3 := reBracket.ReplaceAllString(s2, "")
		if runeLen(s2) <= 70 && (chapRe.MatchString(s2) || chapRe2.MatchString(s3) || chapRe3.MatchString(s3)) {
			flush()
			t := decU(s3)
			curTitle = &t
			cur = nil
		} else if curTitle != nil {
			cur = append(cur, ln)
		}
	}
	flush()
	var merged []bookChapter
	for _, c := range chapters {
		if len(merged) > 0 && merged[len(merged)-1].Title == c.Title {
			if runeLen(c.Body) > runeLen(merged[len(merged)-1].Body) {
				merged[len(merged)-1] = c
			}
		} else {
			merged = append(merged, c)
		}
	}
	return merged
}

// insertBook 对齐 PHP 入库：ky_novel + 正文文件 + ky_novel_chapter，事务
func insertBook(catID int, title, author, pic, intro, reurl string, serialize int, chapters []bookChapter, collectID int64) (int64, error) {
	intro = stripSpacePlaceholders(intro)
	for i := range chapters {
		chapters[i].Body = stripSpacePlaceholders(chapters[i].Body)
	}
	words := 0
	for _, c := range chapters {
		words += runeLen(c.Body)
	}
	now := time.Now().Unix()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	res, err := tx.Exec("INSERT INTO ky_novel(category,title,author,pic,content,tag,serialize,create_time,update_time,reurl,status,word) VALUES(?,?,?,?,?,?,?,?,?,?,1,?)",
		catID, title, author, pic, intro, catNameMap[catID], serialize, now, now, reurl, words)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	novelID, _ := res.LastInsertId()
	oc := &orderedChapters{Map: map[string]*chapEntry{}}
	txtDir := filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(novelID, 10))
	os.MkdirAll(txtDir, 0755)
	for _, c := range chapters {
		key := newChapKey(c.Title, oc.Map)
		os.WriteFile(filepath.Join(txtDir, key+".txt"), []byte(compressText(c.Body)), 0644)
		oc.Keys = append(oc.Keys, key)
		oc.Map[key] = &chapEntry{Title: c.Title, UpdateTime: now, Issued: 1, Word: runeLen(c.Body), Auto: 0,
			Path: fmt.Sprintf("%d/%s.txt", novelID, key)}
	}
	_, err = tx.Exec("INSERT INTO ky_novel_chapter(novel_id,source,chapter,status,reurl,collect_id,run_time,updated) VALUES(?,'',?,1,?,?,?,?)",
		novelID, encodeChapterBlob(oc), reurl, collectID, now+600, updatedJSON(oc, now))
	if err != nil {
		tx.Rollback()
		// ky_novel/ky_novel_chapter 是 MyISAM，事务回滚不生效，手动删掉刚插入的书，避免留 0 章节空书
		db.Exec("DELETE FROM ky_novel WHERE id=?", novelID)
		os.RemoveAll(txtDir)
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return novelID, nil
}

func novelExists(reurl, title, author string) bool {
	var id int
	if reurl != "" && db.QueryRow("SELECT id FROM ky_novel WHERE reurl=?", reurl).Scan(&id) == nil {
		return true
	}
	if title != "" && db.QueryRow("SELECT id FROM ky_novel WHERE title=? AND author=?", title, author).Scan(&id) == nil {
		return true
	}
	return false
}

// ---- 简介补全（intro.php 对齐：起点优先→源站→清空）----
func introBad(c string) bool {
	c = strings.TrimSpace(c)
	if c == "" || runeLen(c) < 20 {
		return true
	}
	if regexp.MustCompile(`(?i)^(ad\d+\s*\(\s*\)|function\s|document\.|window\.|<script)`).MatchString(c) {
		return true
	}
	return regexp.MustCompile(`(?i)\bad\d+\s*\(\s*\)`).MatchString(c)
}
func qidianIntro(title, author string) string {
	u := "https://m.qidian.com/soushu/" + url.QueryEscape(title) + ".html"
	body, code := httpGet(u, "", os.Getenv("CHUXIN_PROXY"), 20, true)
	if code != 200 || len(body) == 0 {
		return ""
	}
	re := regexp.MustCompile(`(?s)bid="(\d+)">(.*?)</a>`)
	for _, m := range re.FindAllStringSubmatch(string(body), -1) {
		seg := strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(html.UnescapeString(stripTagsAll(m[2])), " "))
		if !strings.HasPrefix(seg, title) {
			continue
		}
		if author != "" && !strings.Contains(seg, author) {
			continue
		}
		intro := strings.TrimSpace(seg[len(title):])
		if author != "" {
			if i := strings.LastIndex(intro, author); i >= 0 {
				intro = strings.TrimSpace(intro[:i])
			}
		}
		intro = strings.TrimSpace(regexp.MustCompile(`(?s)={3,}.*$`).ReplaceAllString(intro, ""))
		intro = strings.TrimSpace(regexp.MustCompile(`\s*(玄幻|武侠|都市|历史|军事|游戏|科幻|悬疑|轻小说|现实|体育|诸天无限|奇幻|仙侠|灵异|二次元)\s*(完结|连载).*$`).ReplaceAllString(intro, ""))
		if runeLen(intro) >= 20 && !introBad(intro) {
			return intro
		}
	}
	return ""
}
func fixIntro(title, author, source string) string {
	if qd := qidianIntro(title, author); qd != "" {
		return qd
	}
	if !introBad(source) {
		return strings.TrimSpace(source)
	}
	return ""
}

// ---- 生成封面（cover.php 对齐：分类渐变+星点+月亮+山影/楼影+书名作者）----
var fontCache = map[string]*opentype.Font{}
var fontMu sync.Mutex

func loadFont(path string) *opentype.Font {
	fontMu.Lock()
	defer fontMu.Unlock()
	if f, ok := fontCache[path]; ok {
		return f
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var f *opentype.Font
	if strings.HasSuffix(path, ".ttc") {
		coll, err := opentype.ParseCollection(b)
		if err == nil && coll.NumFonts() > 0 {
			f, _ = coll.Font(0)
		}
	} else {
		f, _ = opentype.Parse(b)
	}
	fontCache[path] = f
	return f
}
func fontFaceFrom(paths []string, size float64) font.Face {
	for _, p := range paths {
		if f := loadFont(p); f != nil {
			face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
			if err == nil {
				return face
			}
		}
	}
	return nil
}
func fontFace(size float64, sans bool) font.Face {
	paths := []string{"/usr/share/fonts/opentype/noto/NotoSerifCJK-Bold.ttc", "/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc"}
	if sans {
		paths = []string{paths[1], paths[0]}
	}
	return fontFaceFrom(paths, size)
}

// coverTitleFace 生成封面书名字体轮换：马善政体（Google Fonts
// googlefonts/mashanzheng，OFL）与思源宋体粗体按书名种子轮换，
// 与 EPUB 封面同一备选口径；字体文件缺失时自动回退思源。
func coverTitleFace(size float64, seed int64) font.Face {
	maShan := []string{"/opt/chuxin-go/fonts/MaShanZheng-Regular.ttf", "/opt/epubtool/fonts/MaShanZheng-Regular.ttf"}
	if d := os.Getenv("CHUXIN_FONT_DIR"); d != "" {
		maShan = append([]string{filepath.Join(d, "MaShanZheng-Regular.ttf")}, maShan...)
	}
	pool := [][]string{
		maShan,
		{"/usr/share/fonts/opentype/noto/NotoSerifCJK-Bold.ttc"},
	}
	idx := int(seed % int64(len(pool)))
	if idx < 0 {
		idx = -idx
	}
	if face := fontFaceFrom(pool[idx], size); face != nil {
		return face
	}
	return fontFace(size, false)
}
func textWidth(face font.Face, s string) int {
	if face == nil {
		return runeLen(s) * 20
	}
	return font.MeasureString(face, s).Ceil()
}
func drawText(img *image.RGBA, face font.Face, x, y int, col color.Color, s string) {
	if face == nil {
		return
	}
	d := &font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face,
		Dot: fixed.Point26_6{X: fixed.I(x), Y: fixed.I(y)}}
	d.DrawString(s)
}
func drawTextCenter(img *image.RGBA, face font.Face, w, y int, col color.Color, s string) {
	drawText(img, face, (w-textWidth(face, s))/2, y, col, s)
}
func fillRect(img *image.RGBA, x0, y0, x1, y1 int, col color.Color) {
	draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(col), image.Point{}, draw.Over)
}
func fillEllipse(img *image.RGBA, cx, cy, rx, ry int, col color.Color) {
	for y := cy - ry; y <= cy+ry; y++ {
		for x := cx - rx; x <= cx+rx; x++ {
			dx := float64(x-cx) / float64(rx)
			dy := float64(y-cy) / float64(ry)
			if dx*dx+dy*dy <= 1 {
				img.Set(x, y, col)
			}
		}
	}
}
func fillPolygon(img *image.RGBA, pts [][2]int, col color.Color) {
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	for y := minY; y <= maxY; y++ {
		var xs []int
		for i := 0; i < len(pts); i++ {
			a, b := pts[i], pts[(i+1)%len(pts)]
			if (a[1] <= y && b[1] > y) || (b[1] <= y && a[1] > y) {
				xs = append(xs, a[0]+(y-a[1])*(b[0]-a[0])/(b[1]-a[1]))
			}
		}
		for i := 0; i+1 < len(xs); i += 2 {
			x0, x1 := xs[i], xs[i+1]
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			for x := x0; x <= x1; x++ {
				img.Set(x, y, col)
			}
		}
	}
}

func makeCover(path, title, author string, catID int) bool {
	palettes := map[int][2][3]int{
		18: {{24, 18, 64}, {96, 44, 140}}, 19: {{18, 48, 52}, {64, 120, 110}},
		20: {{74, 44, 24}, {168, 104, 52}}, 21: {{16, 32, 72}, {36, 96, 160}},
		22: {{8, 16, 48}, {28, 80, 140}}, 23: {{20, 20, 28}, {72, 56, 96}},
		34: {{12, 52, 36}, {28, 140, 88}}, 35: {{52, 36, 64}, {120, 80, 140}},
		42: {{96, 64, 72}, {176, 128, 140}},
	}
	pal, ok := palettes[catID]
	if !ok {
		pal = palettes[18]
	}
	seed := int64(0)
	h := md5.Sum([]byte(title + author))
	for _, c := range h[:4] {
		seed = seed*31 + int64(c)
	}
	rng := rand.New(rand.NewSource(seed))
	const W, H = 600, 800
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		t := float64(y) / H
		col := color.RGBA{uint8(float64(pal[0][0]) + (float64(pal[1][0])-float64(pal[0][0]))*t),
			uint8(float64(pal[0][1]) + (float64(pal[1][1])-float64(pal[0][1]))*t),
			uint8(float64(pal[0][2]) + (float64(pal[1][2])-float64(pal[0][2]))*t), 255}
		fillRect(img, 0, y, W, y+1, col)
	}
	for i := 0; i < 90; i++ {
		s := 1 + rng.Intn(3)
		fillEllipse(img, rng.Intn(W), rng.Intn(520), s, s, color.RGBA{255, 255, 255, uint8(145 + rng.Intn(70))})
	}
	mx := 120 + int(seed%360)
	if mx < 60 {
		mx = 60
	}
	my := 110 + int((seed>>8)%120)
	fillEllipse(img, mx, my, 60, 60, color.RGBA{255, 236, 190, 225})
	fillEllipse(img, mx, my, 44, 44, color.RGBA{255, 240, 200, 255})
	dark := color.RGBA{10, 10, 24, 219}
	if catID == 21 || catID == 34 {
		for x := 0; x < W; x += 44 {
			hh := 140 + rng.Intn(180)
			fillRect(img, x, H-hh, x+40, H, dark)
			for wy := H - hh + 16; wy < H-20; wy += 26 {
				if rng.Intn(2) == 1 {
					fillRect(img, x+8, wy, x+16, wy+10, color.RGBA{255, 220, 140, 205})
				}
			}
		}
	} else {
		var pts [][2]int
		for x := 0; x <= W; x += 60 {
			d := x - 300
			if d < 0 {
				d = -d
			}
			pts = append(pts, [2]int{x, 560 + rng.Intn(140) - d/6})
		}
		pts = append(pts, [2]int{W, H}, [2]int{0, H})
		fillPolygon(img, pts, dark)
	}
	white := color.RGBA{255, 255, 255, 255}
	gold := color.RGBA{255, 222, 150, 255}
	label := "— " + catNameMap[catID] + " —"
	if catNameMap[catID] == "" {
		label = "— 小说 —"
	}
	drawTextCenter(img, fontFace(32, false), W, 88, gold, label)
	// 书名大字：按长度均衡分行，字号放大到占封面宽度大半（列表缩略图可读）
	runes := []rune(title)
	n := len(runes)
	lines := 1
	switch {
	case n > 20:
		lines = 5
	case n > 15:
		lines = 4
	case n > 8:
		lines = 3
	case n > 4:
		lines = 2
	}
	var titleLines []string
	per := (n + lines - 1) / lines
	for i := 0; i < n; i += per {
		end := i + per
		if end > n {
			end = n
		}
		titleLines = append(titleLines, string(runes[i:end]))
	}
	size := 150.0
	for size > 40 {
		face := coverTitleFace(size, seed)
		maxW := 0
		for _, line := range titleLines {
			if w := textWidth(face, line); w > maxW {
				maxW = w
			}
		}
		if maxW <= 540 && float64(len(titleLines))*(size*1.18) <= 440 {
			break
		}
		size -= 4
	}
	lineH := int(size * 1.18)
	y := 150 + (440-len(titleLines)*lineH)/2 + int(size)
	for _, line := range titleLines {
		face := coverTitleFace(size, seed)
		x := (W - textWidth(face, line)) / 2
		// 描边+多向偏移加粗，缩略图下也醒目
		for _, o := range [][2]int{{3, 3}, {-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-2, -2}, {2, -2}, {-2, 2}} {
			drawText(img, face, x+o[0], y+o[1], color.RGBA{0, 0, 0, 210}, line)
		}
		drawText(img, face, x, y, white, line)
		y += lineH
	}
	drawTextCenter(img, fontFace(42, false), W, 712, gold, author+" 著")
	drawTextCenter(img, fontFace(28, false), W, 768, color.RGBA{255, 255, 255, 215}, "初心小说")
	os.MkdirAll(filepath.Dir(path), 0755)
	f, err := os.Create(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return jpeg.Encode(f, img, &jpeg.Options{Quality: 90}) == nil
}

// saveCoverImage 原封面落盘（可裁水印底 16%）
func saveCoverImage(imgBytes []byte, dir, fn string, cropBottom bool) bool {
	os.MkdirAll(dir, 0755)
	dst := filepath.Join(dir, fn)
	if cropBottom {
		if im, _, err := image.Decode(bytes.NewReader(imgBytes)); err == nil {
			b := im.Bounds()
			h := int(float64(b.Dy()) * 0.84)
			out := image.NewRGBA(image.Rect(0, 0, b.Dx(), h))
			draw.Draw(out, out.Bounds(), im, b.Min, draw.Src)
			f, err := os.Create(dst)
			if err == nil {
				defer f.Close()
				return jpeg.Encode(f, out, &jpeg.Options{Quality: 90}) == nil
			}
		}
	}
	return os.WriteFile(dst, imgBytes, 0644) == nil
}

func coverPathFor(reurl string) (dir, fn, pic string) {
	day := time.Now().In(loc).Format("20060102")
	dir = filepath.Join(siteDir, "uploads", "novel", day)
	h := md5.Sum([]byte(reurl))
	fn = hex.EncodeToString(h[:]) + ".jpg"
	pic = "/uploads/novel/" + day + "/" + fn
	return
}

var _ = sql.ErrNoRows
