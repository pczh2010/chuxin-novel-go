package main

// 速读谷：Gather 规则引擎 + 整本TXT导入逐章校验 + 连载追更/完结采集 + 存量补导入
// 对齐 Gather.php / Collect.php sever_data / sudugu_txt.php / auto_collect.php / sudugu_backfill.php

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------- sdg 基础 ----------
var sdgProxyIdx int

func sdgProxies() []string {
	var p []string
	if env := os.Getenv("CHUXIN_PROXY"); env != "" {
		p = append(p, env)
	}
	for _, x := range []string{"http://127.0.0.1:18082", "http://127.0.0.1:18081"} {
		found := false
		for _, y := range p {
			if y == x {
				found = true
			}
		}
		if !found {
			p = append(p, x)
		}
	}
	return p
}
func sdgFetch(rawurl, referer string, timeoutSec, minLen int) ([]byte, bool) {
	proxies := sdgProxies()
	for try := 0; try < len(proxies); try++ {
		proxy := proxies[(sdgProxyIdx+try)%len(proxies)]
		sleepRand(4, 8)
		body, code := httpGet(rawurl, referer, proxy, timeoutSec, false)
		if code == 200 && len(body) >= minLen {
			sdgProxyIdx++
			return body, true
		}
		if try < len(proxies)-1 {
			time.Sleep(6 * time.Second)
		}
	}
	sdgProxyIdx++
	return nil, false
}

var sdgAdRe = regexp.MustCompile(`(?i)(速读谷|sudugu|八零电子书|80电子书|txt808|8xiaoshuo|奇书网|3qishu|feishuwx|suyingwang|笔趣阁|小说阅读网|免费提供|请大家收藏|更新速度全网最快|本书来自|本书由|首发于|请勿转载|转载请注明|章节错误|点此举报|加入书签|方便阅读|声明[:：]本书|仅供预览|仅供个人|版权归原作者|用户上传之内容|来源[:：]|https?://|www\.[a-z0-9\-]+\.[a-z]{2,}|wap\.[a-z0-9\-]+\.[a-z]{2,}|txt80\.com|txt80\.cc|txt80\.la|txt02\.com|txt53\.com|txt8080\.com|quanben\.io|biquge\.biz|101kan\.com|101kks\.com|xxsy\.net|qtshuxs@163\.com|6899\.cc|kanshu58\.com|shuhaige\.net|shukeba\.com|feisuxs\.com|qb5\.com|wosouxs\.com|sudugu\.org|shudugu\.org|gougoukshu\.com|miguxs\.com|jingpinxswz\.com|maoyanxs\.com|jxs\.biz|xt\.xyz|zww\.xyz|doudou\.co|ksk\.us|read_content_up|用户上传之内容结束|公众号|防盗|请收藏本站|最新章节请|手机阅读|谷内无错|无错字精校)`)

func sdgClean(t string) string {
	t = stripSpacePlaceholders(t)
	var keep []string
	for _, ln := range strings.FieldsFunc(t, func(r rune) bool { return r == '\n' || r == '\r' }) {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if runeLen(ln) < 260 && sdgAdRe.MatchString(ln) {
			continue
		}
		keep = append(keep, ln)
	}
	return strings.Join(keep, "\n")
}
func sdgChapNum(t string) int {
	if m := regexp.MustCompile(`第\s*([0-9]+)\s*[章节回集篇]`).FindStringSubmatch(t); m != nil {
		return atoi(m[1])
	}
	if m := regexp.MustCompile(`^\s*([0-9]{1,4})[、.．]`).FindStringSubmatch(t); m != nil {
		return atoi(m[1])
	}
	return -1
}
func sdgNorm(t string) string {
	t = decU(strings.TrimSpace(stripTagsAll(t)))
	t = regexp.MustCompile(`[\s　·・:：,，.。!！?？\-—_~～()（）\[\]《》"“”'‘’]`).ReplaceAllString(t, "")
	return strings.ToLower(t)
}
func sdgNormStripped(t string) string {
	t = sdgNorm(t)
	t = regexp.MustCompile(`^[0-9]+(第)`).ReplaceAllString(t, "$1")
	t = regexp.MustCompile(`^第[0-9０-９一二三四五六七八九十百千零两]+卷`).ReplaceAllString(t, "")
	t = regexp.MustCompile(`^正文卷`).ReplaceAllString(t, "")
	t = regexp.MustCompile(`^第[0-9０-９一二三四五六七八九十百千零两]+[章节回集篇]`).ReplaceAllString(t, "")
	t = regexp.MustCompile(`^[0-9]+[、.]`).ReplaceAllString(t, "")
	t = regexp.MustCompile(`^章[一二三四五六七八九十百千零0-9]+`).ReplaceAllString(t, "")
	return t
}
func sdgIsNotice(t string) bool {
	t = strings.TrimSpace(t)
	if regexp.MustCompile(`(请假|感言|求票|求月票|求推荐|求订阅|求追读|更新延迟|更新说明|更新晚|晚半小时|晚十分钟|卡文|码字中|家里有事|上架|完本感言|完结感言|新书已|新书发布|说明$|^说明|作品相关|作者的话|停更|断更|通知|公告|感谢|致谢|打赏|盟主|成绩汇报|成绩|上榜|汇报|总结|抽奖|名单|活动|加更|爆更|欠更|补更|致歉|道歉|抱歉|单章|预告|关于.{0,12}(这本书|的事情|番外|感想|BUG|bug|修正|修改)|番外的事情|更搞定了|恢复更新|延迟更新|推迟更新|请假条|出了点岔子|刷新一下即可|月末|月初|年终|拜年|节日快乐|祝大家|发布时间调整|章节问题)`).MatchString(t) {
		return true
	}
	if !regexp.MustCompile(`^(第[0-9０-９一二三四五六七八九十百千零两]+[章节回集篇卷]|序章|楔子|引子|尾声|后记|番外|章[一二三四五六七八九十百千零0-9]+|[0-9]{1,4}[、.．章])`).MatchString(t) {
		return true
	}
	return false
}

var sdgChapRe = regexp.MustCompile(`^\s*(?:\[[^\]]*\]\s*)?(?:正文卷?\s*)?(?:第[0-9０-９一二三四五六七八九十百千零两]+卷\s*)?(第[0-9０-９一二三四五六七八九十百千零两]+[章节回集篇].{0,60}|序章.{0,40}|楔子.{0,40}|引子.{0,40}|尾声.{0,40}|后记.{0,40}|番外.{0,60}|第[0-9]+卷.{0,50}|章[一二三四五六七八九十百千零0-9]+.{0,50})\s*$`)

func sdgParseTxt(raw []byte) []bookChapter {
	txt := toUTF8(raw)
	var chapters []bookChapter
	var curTitle *string
	var cur []string
	flush := func() {
		if curTitle != nil {
			chapters = append(chapters, bookChapter{*curTitle, sdgClean(strings.Join(cur, "\n"))})
		}
	}
	for _, ln := range strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n") {
		s2 := strings.TrimSpace(ln)
		s3 := reBracket.ReplaceAllString(s2, "")
		if runeLen(s2) <= 70 && (sdgChapRe.MatchString(s2) || chapRe2.MatchString(s3) || chapRe3.MatchString(s3)) {
			newTitle := decU(s3)
			if curTitle != nil && strings.TrimSpace(strings.Join(cur, "\n")) == "" &&
				(sdgNorm(newTitle) == sdgNorm(*curTitle) || sdgNormStripped(newTitle) == sdgNormStripped(*curTitle) ||
					(sdgChapNum(newTitle) > 0 && sdgChapNum(newTitle) == sdgChapNum(*curTitle))) {
				if runeLen(newTitle) > runeLen(*curTitle) {
					*curTitle = newTitle
				}
				cur = nil
			} else {
				flush()
				t := newTitle
				curTitle = &t
				cur = nil
			}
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
	hasBody := map[string]bool{}
	for _, c := range merged {
		if runeLen(strings.TrimSpace(c.Body)) >= 30 {
			hasBody[sdgNorm(c.Title)] = true
			hasBody["s:"+sdgNormStripped(c.Title)] = true
		}
	}
	var out []bookChapter
	for _, c := range merged {
		if runeLen(strings.TrimSpace(c.Body)) < 30 && (hasBody[sdgNorm(c.Title)] || hasBody["s:"+sdgNormStripped(c.Title)]) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// ---------- 逐章校验 ----------
type verifyStats struct{ Chapters, Auto, Missing, Empty, Short, NonUTF8, BadPath int }

func sdgVerifyBook(novelID int64) (bool, []string, verifyStats) {
	var st verifyStats
	var errs []string
	var title, author, pic, content string
	err := db.QueryRow("SELECT title,author,pic,content FROM ky_novel WHERE id=?", novelID).Scan(&title, &author, &pic, &content)
	if err != nil {
		return false, []string{"书不存在"}, st
	}
	var blob, updated string
	err = db.QueryRow("SELECT chapter,updated FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&blob, &updated)
	if err != nil {
		return false, []string{"无目录"}, st
	}
	oc := decodeChapterBlob(blob)
	if len(oc.Keys) == 0 {
		return false, []string{"目录空/损坏"}, st
	}
	st.Chapters = len(oc.Keys)
	for _, k := range oc.Keys {
		v := oc.Map[k]
		if v.Auto != 0 {
			st.Auto++
		}
		if strings.Contains(v.Path, `\`) {
			st.BadPath++
		}
		fp := filepath.Join(siteDir, "runtime", "txt", strings.ReplaceAll(v.Path, `\`, "/"))
		raw, err := os.ReadFile(fp)
		if err != nil {
			st.Missing++
			continue
		}
		t, _ := decompressText(string(raw))
		if !utf8.ValidString(t) {
			st.NonUTF8++
		}
		l := runeLen(strings.TrimSpace(stripTagsAll(t)))
		if l < 5 {
			st.Empty++
		} else if l < 30 {
			st.Short++
		}
	}
	if st.Auto > 0 {
		errs = append(errs, fmt.Sprintf("auto未缓存 %d 章", st.Auto))
	}
	if st.Missing > 0 {
		errs = append(errs, fmt.Sprintf("正文文件缺失 %d 章", st.Missing))
	}
	if st.Empty > 0 {
		errs = append(errs, fmt.Sprintf("空白正文 %d 章", st.Empty))
	}
	if st.Short > 0 {
		errs = append(errs, fmt.Sprintf("残章(正文<30字) %d 章", st.Short))
	}
	if st.NonUTF8 > 0 {
		errs = append(errs, fmt.Sprintf("非UTF-8 %d 章", st.NonUTF8))
	}
	if st.BadPath > 0 {
		errs = append(errs, fmt.Sprintf("路径含反斜杠 %d 章", st.BadPath))
	}
	var uu struct {
		Title string `json:"title"`
	}
	json.Unmarshal([]byte(updated), &uu)
	if regexp.MustCompile(`\\u[0-9a-fA-F]{4}`).MatchString(uu.Title) {
		errs = append(errs, "最新章节unicode乱码")
	} else if uu.Title == "" || !regexp.MustCompile(`[\x{4e00}-\x{9fff}]`).MatchString(uu.Title) {
		errs = append(errs, "最新章节非中文: "+uu.Title)
	}
	if pic == "" {
		errs = append(errs, "封面缺失")
	} else if fi, err := os.Stat(siteDir + pic); err != nil {
		errs = append(errs, "封面缺失")
	} else if fi.Size() < 3000 {
		errs = append(errs, "封面文件过小")
	}
	if introBad(strings.TrimSpace(content)) {
		errs = append(errs, "简介不完整/广告残留")
	}
	_ = author
	return len(errs) == 0, errs, st
}

// ---------- 整本TXT导入 ----------
func sdgImportBook(novelID int64) (bool, string) {
	var title, author, pic, content, reurl string
	var category int
	err := db.QueryRow("SELECT title,author,pic,content,reurl,category FROM ky_novel WHERE id=?", novelID).
		Scan(&title, &author, &pic, &content, &reurl, &category)
	if err != nil {
		return false, "书不存在"
	}
	m := regexp.MustCompile(`sudugu520\.com/(\d+)`).FindStringSubmatch(reurl)
	if m == nil {
		return false, "非速读谷来源 " + reurl
	}
	sdgID := m[1]
	var rowID int64
	var blob string
	err = db.QueryRow("SELECT id,chapter FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&rowID, &blob)
	if err != nil {
		return false, "无目录"
	}
	oc := decodeChapterBlob(blob)
	if len(oc.Keys) == 0 {
		return false, "目录空/损坏"
	}
	needAuto := 0
	for _, k := range oc.Keys {
		if oc.Map[k].Auto != 0 {
			needAuto++
		}
	}
	if needAuto == 0 {
		ok, errs, _ := sdgVerifyBook(novelID)
		if ok {
			return true, "已全入库校验通过"
		}
		return false, "已入库但校验不过: " + strings.Join(errs, "; ")
	}
	segs := (len(oc.Keys) + 499) / 500
	if txtPage, ok := sdgFetch("https://www.sudugu520.com/"+sdgID+"/txt.html", "https://www.sudugu520.com/"+sdgID+"/", 60, 500); ok {
		maxP := 0
		for _, pm := range regexp.MustCompile(`/txt/\?id=`+sdgID+`&p=(\d+)`).FindAllStringSubmatch(string(txtPage), -1) {
			if atoi(pm[1]) > maxP {
				maxP = atoi(pm[1])
			}
		}
		if maxP > 0 {
			segs = maxP
		}
	}
	clog("TXT导入 %s id=%d sdg=%s chapters=%d auto=%d segments=%d", title, novelID, sdgID, len(oc.Keys), needAuto, segs)
	var txtChapters []bookChapter
	for p := 1; p <= segs; p++ {
		raw, ok := sdgFetch(fmt.Sprintf("https://www.sudugu520.com/txt/?id=%s&p=%d", sdgID, p),
			"https://www.sudugu520.com/"+sdgID+"/txt.html", 180, 5000)
		if !ok {
			return false, fmt.Sprintf("TXT第%d段下载失败", p)
		}
		parsed := sdgParseTxt(raw)
		clog(" segment %d bytes=%d parsed=%d", p, len(raw), len(parsed))
		txtChapters = append(txtChapters, parsed...)
	}
	if len(txtChapters) < 10 {
		return false, fmt.Sprintf("TXT切章过少 %d", len(txtChapters))
	}
	txtNorm := make([]string, len(txtChapters))
	txtStrip := make([]string, len(txtChapters))
	for i, c := range txtChapters {
		txtNorm[i] = sdgNorm(c.Title)
		txtStrip[i] = sdgNormStripped(c.Title)
	}
	newOC := &orderedChapters{Map: map[string]*chapEntry{}}
	j, matched, noticeDeleted := 0, 0, 0
	var unmatched []string
	for _, k := range oc.Keys {
		v := oc.Map[k]
		if v.Auto == 0 {
			if sdgIsNotice(v.Title) && v.Word < 1500 {
				noticeDeleted++
				continue
			}
			fp0 := filepath.Join(siteDir, "runtime", "txt", strings.ReplaceAll(v.Path, `\`, "/"))
			if raw0, err := os.ReadFile(fp0); err == nil {
				if dec0, ok := decompressText(string(raw0)); ok {
					clean0 := sdgClean(dec0)
					if clean0 != dec0 && runeLen(clean0) >= 30 {
						os.WriteFile(fp0, []byte(compressText(clean0)), 0644)
						v.Word = runeLen(clean0)
					}
				}
			}
			newOC.Keys = append(newOC.Keys, k)
			newOC.Map[k] = v
			continue
		}
		want, wantS := sdgNorm(v.Title), sdgNormStripped(v.Title)
		found, foundEmpty := -1, -1
		limit := j + 40
		if limit > len(txtChapters) {
			limit = len(txtChapters)
		}
		for i := j; i < limit; i++ {
			if txtNorm[i] == want || (wantS != "" && txtStrip[i] == wantS) {
				if runeLen(strings.TrimSpace(txtChapters[i].Body)) >= 30 {
					found = i
					break
				}
				if foundEmpty < 0 {
					foundEmpty = i
				}
			}
		}
		if found < 0 {
			for i := 0; i < len(txtChapters); i++ {
				if txtNorm[i] == want || (wantS != "" && txtStrip[i] == wantS) {
					if runeLen(strings.TrimSpace(txtChapters[i].Body)) >= 30 {
						found = i
						break
					}
					if foundEmpty < 0 {
						foundEmpty = i
					}
				}
			}
		}
		if found < 0 && sdgChapNum(v.Title) > 0 {
			cn := sdgChapNum(v.Title)
			for i := 0; i < len(txtChapters); i++ {
				if sdgChapNum(txtChapters[i].Title) == cn && runeLen(strings.TrimSpace(txtChapters[i].Body)) >= 30 {
					found = i
					break
				}
			}
		}
		if found < 0 {
			found = foundEmpty
		}
		if found < 0 {
			if sdgIsNotice(v.Title) {
				noticeDeleted++
				continue
			}
			unmatched = append(unmatched, v.Title)
			newOC.Keys = append(newOC.Keys, k)
			newOC.Map[k] = v
			continue
		}
		if found+1 > j {
			j = found + 1
		}
		body := txtChapters[found].Body
		if runeLen(strings.TrimSpace(body)) < 30 {
			if sdgIsNotice(v.Title) {
				noticeDeleted++
				continue
			}
			unmatched = append(unmatched, fmt.Sprintf("%s(残章%d字)", v.Title, runeLen(strings.TrimSpace(body))))
			newOC.Keys = append(newOC.Keys, k)
			newOC.Map[k] = v
			continue
		}
		path := strings.ReplaceAll(v.Path, `\`, "/")
		dst := filepath.Join(siteDir, "runtime", "txt", path)
		os.MkdirAll(filepath.Dir(dst), 0755)
		os.WriteFile(dst, []byte(compressText(body)), 0644)
		v.Path, v.Auto, v.Word = path, 0, runeLen(body)
		v.Title = decU(strings.TrimSpace(v.Title))
		newOC.Keys = append(newOC.Keys, k)
		newOC.Map[k] = v
		matched++
	}
	if len(unmatched) > 0 {
		n := 8
		if len(unmatched) < n {
			n = len(unmatched)
		}
		return false, fmt.Sprintf("未匹配正式章 %d: %s", len(unmatched), strings.Join(unmatched[:n], " | "))
	}
	if len(newOC.Keys) == 0 {
		return false, "导入后目录为空"
	}
	if introBad(strings.TrimSpace(content)) {
		if intro := fixIntro(title, author, strings.TrimSpace(content)); intro != "" {
			db.Exec("UPDATE ky_novel SET content=? WHERE id=?", intro, novelID)
		}
	}
	if pic == "" || func() bool { _, err := os.Stat(siteDir + pic); return err != nil }() {
		if true {
			dir, fn, newPic := coverPathFor(reurl)
			makeCover(filepath.Join(dir, fn), title, author, category)
			db.Exec("UPDATE ky_novel SET pic=? WHERE id=?", newPic, novelID)
		}
	}
	words := 0
	for _, k := range newOC.Keys {
		words += newOC.Map[k].Word
	}
	now := time.Now().Unix()
	db.Exec("UPDATE ky_novel_chapter SET chapter=?,updated=? WHERE id=?", encodeChapterBlob(newOC), updatedJSON(newOC, now), rowID)
	db.Exec("UPDATE ky_novel SET word=?,update_time=? WHERE id=?", words, now, novelID)
	ok, errs, _ := sdgVerifyBook(novelID)
	if !ok {
		return false, "导入后校验不过: " + strings.Join(errs, "; ")
	}
	clog("TXT导入成功 %s matched=%d notice_deleted=%d chapters=%d words=%d 逐章校验通过", title, matched, noticeDeleted, len(newOC.Keys), words)
	return true, fmt.Sprintf("matched=%d notice_deleted=%d chapters=%d", matched, noticeDeleted, len(newOC.Keys))
}

// ---------- Gather 规则引擎 ----------
type collectRule struct {
	Field   string `json:"field"`
	Source  string `json:"source"`
	Rule    string `json:"rule"`
	Merge   string `json:"merge"`
	Strip   string `json:"strip"`
	Replace any    `json:"replace"`
	Serial  string `json:"serial"`
	Over    string `json:"over"`
}
type relationRule struct {
	Title    string `json:"title"`
	Page     string `json:"page"`
	Chapter  int    `json:"chapter"`
	Section  string `json:"section"`
	URLRule  string `json:"url_rule"`
	URLMerge string `json:"url_merge"`
}
type gatherInfo struct {
	ID, CategoryWay, CategoryFixed, PicLocal, Update, URLComplete int
	Charset, Section, URLRule, URLMerge, URLMust                  string
	Rules                                                         map[string]collectRule
	RuleOrder                                                     []string
	Relations                                                     []relationRule
	CatEquiv                                                      []struct {
		Target string `json:"target"`
		Local  int    `json:"local"`
	}
}

func loadGatherInfo(id int) (*gatherInfo, error) {
	var ci gatherInfo
	var relationJSON, ruleJSON, catJSON string
	err := db.QueryRow("SELECT charset,url_complete,section,url_rule,url_merge,url_must,relation_url,rule,category_way,category_fixed,category_equivalents,pic_local,`update` FROM ky_collect WHERE id=?", id).
		Scan(&ci.Charset, &ci.URLComplete, &ci.Section, &ci.URLRule, &ci.URLMerge, &ci.URLMust, &relationJSON, &ruleJSON, &ci.CategoryWay, &ci.CategoryFixed, &catJSON, &ci.PicLocal, &ci.Update)
	if err != nil {
		return nil, err
	}
	ci.ID = id
	// rule JSON 保持字段顺序
	ci.Rules = map[string]collectRule{}
	dec := json.NewDecoder(strings.NewReader(ruleJSON))
	dec.Token()
	for dec.More() {
		kt, _ := dec.Token()
		key, _ := kt.(string)
		var r collectRule
		dec.Decode(&r)
		ci.Rules[key] = r
		ci.RuleOrder = append(ci.RuleOrder, key)
	}
	json.Unmarshal([]byte(relationJSON), &ci.Relations)
	json.Unmarshal([]byte(catJSON), &ci.CatEquiv)
	return &ci, nil
}

func urlCompleteHTML(htmlStr, base string) string {
	re := regexp.MustCompile(`(?i)\b(href|src)=(['"])([^'"]*)(['"])`)
	return re.ReplaceAllStringFunc(htmlStr, func(m string) string {
		sub := re.FindStringSubmatch(m)
		return sub[1] + "=" + sub[2] + createURL(sub[3], base) + sub[4]
	})
}
func createURL(u, base string) string {
	// 对齐 Gather::create_url
	bu := regexp.MustCompile(`^(https?)://([^/]+)(/.*)?$`).FindStringSubmatch(base)
	if bu == nil {
		return u
	}
	scheme, host, path := bu[1], bu[2], bu[3]
	dir := "/"
	if strings.HasSuffix(path, "/") {
		dir = strings.TrimSuffix(path, "/") + "/"
	} else if i := strings.LastIndex(path, "/"); i >= 0 {
		dir = path[:i+1]
	}
	basePrefix := scheme + "://" + host + dir
	if !strings.Contains(u, "://") && u != "" {
		if strings.HasPrefix(u, "/") {
			return scheme + "://" + host + u
		}
		return basePrefix + u
	}
	if strings.Count(u, "://") > 1 {
		u = strings.Replace(u, scheme+"://"+host, "", 1)
	}
	return u
}

func gatherGetHTML(rawurl string, ci *gatherInfo) (string, bool) {
	// Http::doGet 经 CHUXIN_PROXY（cron 注入沙盒代理），60秒超时
	body, code := httpGet(rawurl, "", os.Getenv("CHUXIN_PROXY"), 60, false)
	if code != 200 || len(body) == 0 {
		// PHP: curl 失败返回 false；非200仍返回 body 的情况由规则解析兜底，这里与失败同处理更安全
		if len(body) == 0 {
			return "", false
		}
	}
	h := string(body)
	if ci.URLComplete != 0 {
		h = urlCompleteHTML(h, rawurl)
	}
	if !utf8.ValidString(h) {
		h = toUTF8(body)
		if ci.URLComplete != 0 {
			h = urlCompleteHTML(h, rawurl)
		}
	}
	return h, true
}

func getSectionData(s, section string) string {
	if section == "" || s == "" {
		return s
	}
	parts := strings.SplitN(section, "[内容]", 2)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return s
	}
	i := strings.Index(s, parts[0])
	if i < 0 {
		return s
	}
	rest := s[i+len(parts[0]):]
	j := strings.Index(rest, parts[1])
	if j < 0 {
		return rest
	}
	return rest[:j]
}

// convertSignMatch 对齐 Gather::convert_sign_match
func convertSignMatch(rule string, chapter bool) string {
	re := regexp.MustCompile(`(={0,1})(\s*)(['"]{0,1})\[内容(\d*)\](['"]{0,1})`)
	rule = re.ReplaceAllStringFunc(rule, func(m string) string {
		sub := re.FindStringSubmatch(m)
		// PHP 用反向引用要求闭合引号与开引号相同；这里近似：开引号非空时要求闭合相同
		if sub[3] != "" && sub[5] != sub[3] {
			return m
		}
		s := sub[1] + sub[2] + sub[3] + "(?P<match" + sub[4] + ">"
		if sub[1] != "" && sub[3] != "" {
			s += "[^<>]*?)"
		} else {
			s += `[\s\S]*?)`
		}
		s += sub[3]
		// 闭合引号已被模式吃掉时补回（sub[5]==sub[3] 已由 s 末尾补）
		return s
	})
	rule = regexp.MustCompile(`\\\*(['/])`).ReplaceAllString(rule, `\\$1`)
	rule = strings.ReplaceAll(rule, "(*)", `[\s\S]*?`)
	if chapter {
		rule = strings.ReplaceAll(rule, "[章节标题]", `(?P<title>[\s\S]*?)`)
	}
	return rule
}

func stripTagsContent(content, tags string) string {
	var special, ordinary []string
	seen := map[string]bool{}
	for _, t := range strings.Split(tags, ",") {
		t = strings.ToLower(strings.TrimSpace(t))
		if seen[t] {
			continue
		}
		seen[t] = true
		if t == "script" || t == "style" || t == "object" {
			special = append(special, t)
		} else if t != "" {
			ordinary = append(ordinary, t)
		}
	}
	for _, t := range special {
		content = regexp.MustCompile(`(?is)<`+t+`[^<>]*>.*?</`+t+`>`).ReplaceAllString(content, "")
	}
	if len(ordinary) > 0 {
		content = regexp.MustCompile(`(?i)</?(`+strings.Join(ordinary, "|")+`)[^<>]*>`).ReplaceAllString(content, "")
	}
	return content
}

type fieldParams struct {
	Rule, Merge, Strip string
	Replace            any
	Chapter            bool
}

// fieldRule 对齐 Gather::field_rule（loop 返回列表/章节，单值返回字符串）
func fieldRule(fp fieldParams, htmlStr string, loop bool) ([]bookChapter, []string, string, bool) {
	rule := convertSignMatch(fp.Rule, fp.Chapter)
	merge := fp.Merge
	if merge == "" {
		for _, m := range regexp.MustCompile(`(?i)<match(\d*)>`).FindAllStringSubmatch(rule, -1) {
			merge += "[内容" + m[1] + "]"
		}
	}
	signs := regexp.MustCompile(`\[内容(\d*)\]`).FindAllStringSubmatch(merge, -1)
	if rule == "" || len(signs) == 0 {
		return nil, nil, "", false
	}
	re, err := regexp.Compile("(?i)" + rule)
	if err != nil {
		return nil, nil, "", false
	}
	var matches [][]string
	if loop {
		matches = re.FindAllStringSubmatch(htmlStr, -1)
	} else if m := re.FindStringSubmatch(htmlStr); m != nil {
		matches = [][]string{m}
	}
	if len(matches) == 0 {
		return nil, nil, "", false
	}
	names := re.SubexpNames()
	var chapters []bookChapter
	var vals []string
	var single string
	for _, match := range matches {
		byName := map[string]string{}
		for i, n := range names {
			if n != "" {
				byName[n] = match[i]
			}
		}
		cont := merge
		for _, s := range signs {
			cont = strings.Replace(cont, s[0], byName["match"+s[1]], 1)
		}
		if fp.Strip != "" {
			if strings.Contains(fp.Strip, "all") {
				cont = stripTagsAll(stripTagsContent(cont, "style,script,object"))
			} else {
				cont = stripTagsContent(cont, fp.Strip)
			}
		}
		if fp.Replace != nil {
			var reps []struct {
				Find     string `json:"find"`
				Replaces string `json:"replaces"`
			}
			switch v := fp.Replace.(type) {
			case string:
				json.Unmarshal([]byte(v), &reps)
			default:
				b, _ := json.Marshal(v)
				json.Unmarshal(b, &reps)
			}
			for _, r := range reps {
				cont = strings.ReplaceAll(cont, r.Find, r.Replaces)
			}
		}
		if loop {
			if fp.Chapter {
				chapters = append(chapters, bookChapter{Title: strings.TrimSpace(decU(stripTagsAll(byName["title"]))), Body: cont})
			} else {
				vals = append(vals, strings.TrimSpace(cont))
			}
		} else {
			single = strings.TrimSpace(cont)
		}
	}
	return chapters, vals, single, true
}

func cleanAdText(text string) string {
	if text == "" {
		return text
	}
	text = stripSpacePlaceholders(text)
	lines := regexp.MustCompile(`(?i)(<br\s*/?>|</p>|\n)`).Split(text, -1)
	var out []string
	adRe := regexp.MustCompile(`(?i)(https?://|www\.[a-z0-9\-]+\.[a-z]{2,}|wap\.[a-z0-9\-]+\.[a-z]{2,}|txt80\.com|txt80\.cc|txt80\.la|txt02\.com|txt53\.com|txt8080\.com|quanben\.io|biquge\.biz|101kan\.com|101kks\.com|xxsy\.net|qtshuxs@163\.com|6899\.cc|kanshu58\.com|shuhaige\.net|shukeba\.com|feisuxs\.com|qb5\.com|wosouxs\.com|sudugu\.org|shudugu\.org|gougoukshu\.com|miguxs\.com|jingpinxswz\.com|maoyanxs\.com|jxs\.biz|xt\.xyz|zww\.xyz|doudou\.co|ksk\.us|read_content_up|用户上传之内容结束|来源[:：]|小说网|公众号|微信号|防盗|仅供个人阅读|本书收录|请收藏本站|速读谷|肉肉屋|80电子书|最新章节请)`)
	for _, ln := range lines {
		plain := strings.TrimSpace(stripTagsAll(ln))
		if plain != "" && runeLen(plain) < 220 && adRe.MatchString(plain) {
			continue
		}
		ln = regexp.MustCompile(`(?i)https?://\S+|www\.[a-z0-9\-]+\.[a-z]{2,}(/\S*)?`).ReplaceAllString(ln, "")
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

type gatheredBook struct {
	Category  int
	Title     string
	Author    string
	Serialize int
	Pic       string
	Content   string
	Tag       string
	Reurl     string
	Chapters  []bookChapter // Title + url in Body
	ExistID   int64
	SkipMsg   string
	ErrMsg    string
}

func downImg(rawurl string) string {
	if !regexp.MustCompile(`^https?://`).MatchString(rawurl) {
		return ""
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.Split(rawurl, "?")[0]), "."))
	if !map[string]bool{"jpg": true, "jpeg": true, "png": true, "gif": true, "bmp": true, "wepb": true}[ext] {
		return ""
	}
	h := md5hex(rawurl)
	rel := "/uploads/novel/" + time.Now().In(loc).Format("20060102") + "/" + h + "." + ext
	body, code := httpGet(rawurl, "", os.Getenv("CHUXIN_PROXY"), 60, false)
	if code != 200 || len(body) == 0 {
		return ""
	}
	dst := siteDir + rel
	os.MkdirAll(filepath.Dir(dst), 0755)
	if os.WriteFile(dst, body, 0644) != nil {
		return ""
	}
	return rel
}

// fieldContent 对齐 Gather::field_content（default 页）
func fieldContent(ci *gatherInfo, rawurl string) *gatheredBook {
	gb := &gatheredBook{Reurl: rawurl}
	var existID int64
	var existTitle string
	hasURL := db.QueryRow("SELECT id,title FROM ky_novel WHERE reurl=?", rawurl).Scan(&existID, &existTitle) == nil
	if hasURL && ci.Update == 0 {
		gb.SkipMsg = "已存在"
		gb.Title = existTitle
		return gb
	}
	htmlStr, ok := gatherGetHTML(rawurl, ci)
	if !ok {
		gb.ErrMsg = "无法获取页面"
		return gb
	}
	for _, key := range ci.RuleOrder {
		rv := ci.Rules[key]
		if rv.Source != "default" {
			continue
		}
		switch rv.Field {
		case "category":
			if ci.CategoryWay == 1 {
				gb.Category = ci.CategoryFixed
			} else {
				_, _, catMB, ok := fieldRule(fieldParams{rv.Rule, rv.Merge, rv.Strip, rv.Replace, false}, htmlStr, false)
				if !ok || catMB == "" {
					gb.SkipMsg = "未获取到栏目"
					return gb
				}
				if len(ci.CatEquiv) == 0 {
					gb.SkipMsg = "栏目规则-栏目转换不能为空"
					return gb
				}
				for _, e := range ci.CatEquiv {
					if e.Target == catMB {
						gb.Category = e.Local
					}
				}
				if gb.Category == 0 {
					gb.SkipMsg = "获取对应栏目出错--" + catMB
					return gb
				}
			}
		case "pic":
			if gb.ExistID == 0 {
				_, _, pic, _ := fieldRule(fieldParams{rv.Rule, rv.Merge, rv.Strip, rv.Replace, false}, htmlStr, false)
				if ci.PicLocal == 1 {
					pic = downImg(pic)
				}
				gb.Pic = pic
			}
		case "serialize":
			_, _, s, _ := fieldRule(fieldParams{rv.Rule, rv.Merge, rv.Strip, rv.Replace, false}, htmlStr, false)
			if s == rv.Over {
				gb.Serialize = 1
			} else {
				gb.Serialize = 0
			}
		default:
			_, _, val, _ := fieldRule(fieldParams{rv.Rule, rv.Merge, rv.Strip, rv.Replace, false}, htmlStr, false)
			if rv.Field == "content" || rv.Field == "title" || rv.Field == "tag" {
				val = cleanAdText(val)
			}
			switch rv.Field {
			case "title":
				gb.Title = val
			case "author":
				gb.Author = val
			case "content":
				gb.Content = val
			case "tag":
				gb.Tag = val
			}
			// has_title: title+author 齐了才查
			if gb.Title != "" && gb.Author != "" && gb.ExistID == 0 {
				var id int64
				var t string
				if db.QueryRow("SELECT id,title FROM ky_novel WHERE title=? AND author=?", gb.Title, gb.Author).Scan(&id, &t) == nil {
					if ci.Update == 0 {
						gb.SkipMsg = "已存在"
						return gb
					}
					gb.ExistID = id
				}
			}
		}
	}
	// 关联页：章节目录
	for _, rel := range ci.Relations {
		if rel.Page != "default" {
			continue
		}
		h := htmlStr
		if rel.Section != "" {
			h = getSectionData(h, rel.Section)
		}
		chapters, vals, _, ok := fieldRule(fieldParams{rel.URLRule, rel.URLMerge, "", nil, rel.Chapter != 0}, h, true)
		if !ok || (rel.Chapter != 0 && len(chapters) == 0) || (rel.Chapter == 0 && len(vals) == 0) {
			gb.SkipMsg = "获取关联页面出错"
			return gb
		}
		if rel.Chapter != 0 {
			var filtered []bookChapter
			for _, c := range chapters {
				t := strings.TrimSpace(stripTagsAll(c.Title))
				if regexp.MustCompile(`^(说明|介绍|作品说明|内容简介|书籍说明|收录说明|作品相关)$`).MatchString(t) {
					continue
				}
				if regexp.MustCompile(`(请假|更新时间调整|停更说明|公告说明)`).MatchString(t) {
					continue
				}
				filtered = append(filtered, c)
			}
			gb.Chapters = filtered
		}
	}
	_ = html.UnescapeString
	return gb
}

// severData 对齐 Collect::sever_data
func severData(ci *gatherInfo, gb *gatheredBook) int64 {
	now := time.Now().Unix()
	var dataID int64
	if gb.ExistID != 0 && ci.Update != 0 {
		db.Exec("UPDATE ky_novel SET reurl=?,update_time=?,serialize=? WHERE id=?", gb.Reurl, now, gb.Serialize, gb.ExistID)
		dataID = gb.ExistID
	} else {
		if introBad(strings.TrimSpace(gb.Content)) {
			gb.Content = fixIntro(gb.Title, gb.Author, strings.TrimSpace(gb.Content))
		}
		res, err := db.Exec("INSERT INTO ky_novel(category,title,pic,content,author,tag,serialize,word,reurl,create_time,update_time) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
			gb.Category, gb.Title, gb.Pic, gb.Content, gb.Author, gb.Tag, gb.Serialize, len(gb.Chapters)*2000, gb.Reurl, now, now)
		if err != nil {
			clog("sever insert err %v", err)
			return 0
		}
		dataID, _ = res.LastInsertId()
	}
	oc := &orderedChapters{Map: map[string]*chapEntry{}}
	for _, c := range gb.Chapters {
		key := newChapKey(c.Title, oc.Map)
		oc.Keys = append(oc.Keys, key)
		oc.Map[key] = &chapEntry{Title: decU(c.Title), UpdateTime: now, Issued: 1, Word: 2000,
			Reurl: c.Body, Auto: 2, Path: fmt.Sprintf("%d/%s.txt", dataID, key)}
	}
	blob := encodeChapterBlob(oc)
	updated := updatedJSON(oc, now)
	if gb.ExistID != 0 && ci.Update != 0 {
		os.RemoveAll(filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(dataID, 10)))
		db.Exec("UPDATE ky_bookshelf SET chapter_id=0,chapter_key='' WHERE novel_id=?", dataID)
		db.Exec("UPDATE ky_novel_chapter SET status=1,chapter=?,reurl=?,collect_id=?,run_time=?,updated=? WHERE novel_id=?",
			blob, gb.Reurl, ci.ID, now+600, updated, dataID)
	} else {
		db.Exec("INSERT INTO ky_novel_chapter(status,novel_id,chapter,reurl,collect_id,run_time,updated) VALUES(1,?,?,?,?,?,?)",
			dataID, blob, gb.Reurl, ci.ID, now+600, updated)
	}
	return dataID
}

func sdgRollbackNew(novelID int64) {
	db.Exec("DELETE FROM ky_novel_chapter WHERE novel_id=?", novelID)
	db.Exec("DELETE FROM ky_novel WHERE id=?", novelID)
	os.RemoveAll(filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(novelID, 10)))
}

type sdgSnapshot struct {
	chapterRow map[string]any
	novelRow   map[string]any
	bakDir     string
}

func dumpRow(query string, arg int64) map[string]any {
	rows, err := db.Query(query, arg)
	if err != nil {
		return nil
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	if !rows.Next() {
		return nil
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	rows.Scan(ptrs...)
	out := map[string]any{}
	for i, c := range cols {
		if b, ok := vals[i].([]byte); ok {
			out[c] = string(b)
		} else {
			out[c] = vals[i]
		}
	}
	return out
}
func restoreRow(table string, row map[string]any, idCol string, id int64) {
	if row == nil {
		return
	}
	var sets []string
	var args []any
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sets = append(sets, "`"+k+"`=?")
		args = append(args, row[k])
	}
	args = append(args, id)
	db.Exec("UPDATE "+table+" SET "+strings.Join(sets, ",")+" WHERE "+idCol+"=?", args...)
}
func copyDir(src, dst string) {
	filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			os.MkdirAll(filepath.Join(dst, rel), 0755)
		} else {
			if b, err := os.ReadFile(p); err == nil {
				os.WriteFile(filepath.Join(dst, rel), b, 0644)
			}
		}
		return nil
	})
}
func sdgTakeSnapshot(novelID int64) *sdgSnapshot {
	snap := &sdgSnapshot{
		chapterRow: dumpRow("SELECT * FROM ky_novel_chapter WHERE novel_id=?", novelID),
		novelRow:   dumpRow("SELECT * FROM ky_novel WHERE id=?", novelID),
		bakDir:     fmt.Sprintf("/tmp/chuxin-snap-%d-%d", novelID, os.Getpid()),
	}
	dir := filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(novelID, 10))
	if _, err := os.Stat(dir); err == nil {
		copyDir(dir, snap.bakDir)
	}
	return snap
}
func sdgRestore(novelID int64, snap *sdgSnapshot) {
	if snap.chapterRow != nil {
		if idv, ok := snap.chapterRow["id"].(int64); ok {
			restoreRow("ky_novel_chapter", snap.chapterRow, "id", idv)
		}
	}
	restoreRow("ky_novel", snap.novelRow, "id", novelID)
	dir := filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(novelID, 10))
	os.RemoveAll(dir)
	if _, err := os.Stat(snap.bakDir); err == nil {
		os.Rename(snap.bakDir, dir)
	}
}

// ---------- auto_collect ----------
func collectSudugu(mode string, limitNew int) {
	stateFile := chuxinDir + "/state.json"
	state := map[string]any{}
	if b, err := os.ReadFile(stateFile); err == nil {
		json.Unmarshal(b, &state)
	}
	if _, ok := state["next_wanjie"]; !ok {
		state["next_wanjie"] = 11
	}
	if _, ok := state["runs"]; !ok {
		state["runs"] = 0
	}
	if banUntil := stateInt(state, "ban_until", 0); banUntil > 0 && time.Now().Unix() < int64(banUntil) {
		clog("sudugu ban backoff until %s, skip", time.Unix(int64(banUntil), 0).In(loc).Format("2006-01-02 15:04:05"))
		return
	}
	collectID := 2
	var pages []string
	if mode == "wanjie" {
		collectID = 1
		p := stateInt(state, "next_wanjie", 11)
		if p == 1 {
			pages = []string{"https://www.sudugu520.com/wanjie/"}
		} else {
			pages = []string{fmt.Sprintf("https://www.sudugu520.com/wanjie/%d.html", p)}
		}
	} else {
		pages = []string{"https://www.sudugu520.com/zuixin/"}
	}
	ci, err := loadGatherInfo(collectID)
	if err != nil {
		clog("collect rule %d missing", collectID)
		os.Exit(1)
	}
	db.Exec("UPDATE ky_collect SET collect_time=? WHERE id=?", time.Now().Unix(), collectID)
	newN, updatedN, skip, errN, seen := 0, 0, 0, 0, 0
loop:
	for _, pageURL := range pages {
		htmlStr, ok := gatherGetHTML(pageURL, ci)
		if !ok {
			clog("list fetch fail %s", pageURL)
			errN++
			state["ban_until"] = time.Now().Unix() + 6*3600
			if b, err := json.MarshalIndent(state, "", "    "); err == nil {
				os.WriteFile(stateFile, b, 0644)
			}
			clog("sudugu unreachable, backoff 6h")
			break
		}
		htmlStr = getSectionData(htmlStr, ci.Section)
		_, urls, _, ok := fieldRule(fieldParams{ci.URLRule, ci.URLMerge, "", nil, false}, htmlStr, true)
		if !ok {
			clog("list parse fail %s", pageURL)
			errN++
			continue
		}
		uniq := map[string]bool{}
		var uniqURLs []string
		for _, u := range urls {
			if !uniq[u] {
				uniq[u] = true
				uniqURLs = append(uniqURLs, u)
			}
		}
		for _, rawurl := range uniqURLs {
			if ci.URLMust != "" && !regexp.MustCompile("(?i)"+ci.URLMust).MatchString(rawurl) {
				continue
			}
			seen++
			var existID int64
			var existTitle string
			var existSerialize int
			exist := db.QueryRow("SELECT id,title,serialize FROM ky_novel WHERE reurl=?", rawurl).
				Scan(&existID, &existTitle, &existSerialize) == nil
			if exist && mode == "wanjie" {
				skip++
				continue
			}
			gb := fieldContent(ci, rawurl)
			if gb.ErrMsg != "" {
				clog("ERR %s %s", rawurl, gb.ErrMsg)
				errN++
				time.Sleep(6 * time.Second)
				continue
			}
			if gb.SkipMsg != "" {
				skip++
				clog("skip %s %s", gb.SkipMsg, rawurl)
				time.Sleep(4 * time.Second)
				continue
			}
			if exist {
				var updatedStr string
				db.QueryRow("SELECT updated FROM ky_novel_chapter WHERE novel_id=?", existID).Scan(&updatedStr)
				var uu struct {
					Count int `json:"count"`
				}
				json.Unmarshal([]byte(updatedStr), &uu)
				if len(gb.Chapters) <= uu.Count && gb.Serialize == existSerialize {
					skip++
					time.Sleep(4 * time.Second)
					continue
				}
				gb.ExistID = existID
				snap := sdgTakeSnapshot(existID)
				severData(ci, gb)
				db.Exec("UPDATE ky_novel SET serialize=?,update_time=? WHERE id=?", gb.Serialize, time.Now().Unix(), existID)
				okImp, msg := sdgImportBook(existID)
				if !okImp {
					sdgRestore(existID, snap)
					errN++
					clog("UPDATE FAIL回滚 %s %s", gb.Title, msg)
				} else {
					os.RemoveAll(snap.bakDir)
					updatedN++
					clog("UPDATED %s chapters %d->%d serialize=%d TXT整本导入逐章校验通过 %s", gb.Title, uu.Count, len(gb.Chapters), gb.Serialize, msg)
					if len(gb.Chapters) >= 850 {
						if okR, msgR := sdgRepairBook(existID, false); !okR {
							clog("REPAIR FAIL %s %s", gb.Title, msgR)
						}
					}
				}
			} else {
				if novelExists("", gb.Title, gb.Author) {
					skip++
					time.Sleep(4 * time.Second)
					continue
				}
				nid := severData(ci, gb)
				var okImp bool
				var msg string
				if nid > 0 {
					okImp, msg = sdgImportBook(nid)
				} else {
					msg = "入库后找不到书"
				}
				if !okImp {
					if nid > 0 {
						sdgRollbackNew(nid)
					}
					errN++
					clog("NEW FAIL回滚 %s / %s %s", gb.Title, gb.Author, msg)
					time.Sleep(6 * time.Second)
					continue
				}
				newN++
				clog("NEW %s / %s chapters=%d serialize=%d TXT整本导入逐章校验通过 %s", gb.Title, gb.Author, len(gb.Chapters), gb.Serialize, msg)
				if len(gb.Chapters) >= 850 {
					if okR, msgR := sdgRepairBook(nid, false); !okR {
						clog("REPAIR FAIL %s %s", gb.Title, msgR)
					}
				}
				if newN >= limitNew {
					break loop
				}
			}
			time.Sleep(6 * time.Second)
		}
		time.Sleep(8 * time.Second)
	}
	if mode == "wanjie" && errN == 0 {
		state["next_wanjie"] = stateInt(state, "next_wanjie", 11) + 1
	}
	state["runs"] = stateInt(state, "runs", 0) + 1
	state["last_run"] = time.Now().In(loc).Format("2006-01-02 15:04:05")
	state["last_mode"] = mode
	if b, err := json.MarshalIndent(state, "", "    "); err == nil {
		os.WriteFile(stateFile, b, 0644)
	}
	var total int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel").Scan(&total)
	clog("DONE mode=%s seen=%d new=%d updated=%d skip=%d err=%d total=%d next_wanjie=%d",
		mode, seen, newN, updatedN, skip, errN, total, stateInt(state, "next_wanjie", 11))
}

// ---------- 存量补导入 ----------
func suduguBackfill(limit int) {
	rows, err := db.Query("SELECT n.id,n.title,c.chapter FROM ky_novel n JOIN ky_novel_chapter c ON c.novel_id=n.id WHERE n.reurl LIKE '%sudugu520%'")
	if err != nil {
		clog("backfill query err %v", err)
		return
	}
	type todoT struct {
		id    int64
		title string
		auto  int
		total int
	}
	var todo []todoT
	autoSum := 0
	for rows.Next() {
		var id int64
		var title, blob string
		rows.Scan(&id, &title, &blob)
		oc := decodeChapterBlob(blob)
		auto := 0
		for _, k := range oc.Keys {
			if oc.Map[k].Auto != 0 {
				auto++
			}
		}
		if auto > 0 {
			todo = append(todo, todoT{id, title, auto, len(oc.Keys)})
			autoSum += auto
		}
	}
	rows.Close()
	clog("backfill todo books=%d auto_chapters=%d", len(todo), autoSum)
	done, fail := 0, 0
	for i, t := range todo {
		if i >= limit {
			break
		}
		ok, msg := sdgImportBook(t.id)
		if ok {
			done++
			clog("BACKFILL OK %s %s", t.title, msg)
		} else {
			fail++
			clog("BACKFILL FAIL %s %s", t.title, msg)
		}
		time.Sleep(8 * time.Second)
	}
	clog("BACKFILL DONE ok=%d fail=%d remain=%d", done, fail, len(todo)-done)
}

// ---------- 存量补全（目录页截断修复） ----------
// 速读谷目录页只列约1000条链接，长书入库时目录被截断、TXT多出的章节被丢弃，
// 且完结采集跳过已有书，导致标完结但缺尾段。本命令下载整本TXT，
// 按标题顺序对齐已有目录，把缺失章节插入正确位置（已有章节id/路径不动）。
func sdgRepairBook(novelID int64, dryRun bool) (bool, string) {
	var title, reurl string
	var serialize int
	err := db.QueryRow("SELECT title,reurl,serialize FROM ky_novel WHERE id=?", novelID).Scan(&title, &reurl, &serialize)
	if err != nil {
		return false, "书不存在"
	}
	m := regexp.MustCompile(`sudugu520\.com/(\d+)`).FindStringSubmatch(reurl)
	if m == nil {
		return false, "非速读谷来源 " + reurl
	}
	sdgID := m[1]
	var rowID int64
	var blob string
	if err := db.QueryRow("SELECT id,chapter FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&rowID, &blob); err != nil {
		return false, "无目录"
	}
	oc := decodeChapterBlob(blob)
	if len(oc.Keys) == 0 {
		return false, "目录空/损坏"
	}
	segs := 0
	if txtPage, ok := sdgFetch("https://www.sudugu520.com/"+sdgID+"/txt.html", "https://www.sudugu520.com/"+sdgID+"/", 60, 500); ok {
		for _, pm := range regexp.MustCompile(`/txt/\?id=`+sdgID+`&p=(\d+)`).FindAllStringSubmatch(string(txtPage), -1) {
			if atoi(pm[1]) > segs {
				segs = atoi(pm[1])
			}
		}
	}
	if segs == 0 {
		return false, "TXT段数获取失败"
	}
	var txtChapters []bookChapter
	for p := 1; p <= segs; p++ {
		raw, ok := sdgFetch(fmt.Sprintf("https://www.sudugu520.com/txt/?id=%s&p=%d", sdgID, p),
			"https://www.sudugu520.com/"+sdgID+"/txt.html", 180, 5000)
		if !ok {
			return false, fmt.Sprintf("TXT第%d段下载失败", p)
		}
		txtChapters = append(txtChapters, sdgParseTxt(raw)...)
	}
	if len(txtChapters) < 10 {
		return false, fmt.Sprintf("TXT切章过少 %d", len(txtChapters))
	}
	// 尾段追加：目录截断缺的是尾段。定位已有最后几章在TXT中的位置，
	// 其后的正式章全部追加；中间编号重复/标题不一致是源站既有问题，不在此动。
	bodyKey := func(body string) string {
		r := []rune(sdgNorm(sdgClean(body)))
		if len(r) > 400 {
			r = r[200:400]
		} else if len(r) > 80 {
			r = r[:80]
		}
		return string(r)
	}
	// 已有末章（及往前几章）的标题/正文指纹
	type fpT struct{ norm, strip, body string }
	var fps []fpT
	for i := len(oc.Keys) - 1; i >= 0 && len(fps) < 5; i-- {
		v := oc.Map[oc.Keys[i]]
		fp := fpT{norm: sdgNorm(v.Title), strip: sdgNormStripped(v.Title)}
		path := filepath.Join(siteDir, "runtime", "txt", strings.ReplaceAll(v.Path, `\`, "/"))
		if raw, err := os.ReadFile(path); err == nil {
			if dec, ok := decompressText(string(raw)); ok {
				fp.body = bodyKey(dec)
			}
		}
		fps = append(fps, fp)
	}
	// 在TXT中从后往前找末章位置（优先正文指纹，其次标题）
	tailIdx := -1
	for i := len(txtChapters) - 1; i >= 0 && tailIdx < 0; i-- {
		c := txtChapters[i]
		if runeLen(strings.TrimSpace(c.Body)) < 30 {
			continue
		}
		bk := bodyKey(c.Body)
		for _, fp := range fps {
			if fp.body != "" && bk == fp.body {
				tailIdx = i
			}
		}
	}
	if tailIdx < 0 {
		for i := len(txtChapters) - 1; i >= 0 && tailIdx < 0; i-- {
			c := txtChapters[i]
			for _, fp := range fps {
				if sdgNorm(c.Title) == fp.norm || (fp.strip != "" && sdgNormStripped(c.Title) == fp.strip) {
					tailIdx = i
				}
			}
		}
	}
	if tailIdx < 0 {
		return false, fmt.Sprintf("TXT中找不到已有末章 %s，不动", oc.Map[oc.Keys[len(oc.Keys)-1]].Title)
	}
	type insertT struct {
		anchor int
		ch     bookChapter
	}
	var inserts []insertT
	for _, c := range txtChapters[tailIdx+1:] {
		if runeLen(strings.TrimSpace(c.Body)) < 30 {
			continue
		}
		// 只收正式章标题；带求票/感谢后缀的正式章也收，
		// 无编号通知（完本感言/请假等）与正文碎片不收
		if sdgChapRe.MatchString(c.Title) && !(sdgIsNotice(c.Title) &&
			!regexp.MustCompile(`^第[0-9０-９一二三四五六七八九十百千零两]+[章节回集篇]`).MatchString(c.Title) &&
			!regexp.MustCompile(`^(序章|楔子|引子|尾声|后记|番外)`).MatchString(c.Title)) {
			inserts = append(inserts, insertT{len(oc.Keys), c})
		}
	}
	if len(inserts) == 0 {
		return true, fmt.Sprintf("无需补 exist=%d txt=%d tailIdx=%d segs=%d", len(oc.Keys), len(txtChapters), tailIdx, segs)
	}
	first, last := inserts[0].ch.Title, inserts[len(inserts)-1].ch.Title
	if dryRun {
		for _, ins := range inserts {
			clog(" DRYINSERT title=%s word=%d", ins.ch.Title, runeLen(ins.ch.Body))
		}
		return true, fmt.Sprintf("DRYRUN exist=%d txt=%d tailIdx=%d inserts=%d first=%s last=%s segs=%d",
			len(oc.Keys), len(txtChapters), tailIdx, len(inserts), first, last, segs)
	}
	_, preErrs, preSt := sdgVerifyBook(novelID)
	snap := sdgTakeSnapshot(novelID)
	now := time.Now().Unix()
	byAnchor := map[int][]bookChapter{}
	for _, ins := range inserts {
		byAnchor[ins.anchor] = append(byAnchor[ins.anchor], ins.ch)
	}
	newOC := &orderedChapters{Map: map[string]*chapEntry{}}
	for k, v := range oc.Map {
		newOC.Map[k] = v
	}
	addInserts := func(anchor int) {
		for _, c := range byAnchor[anchor] {
			key := newChapKey(c.Title, newOC.Map)
			path := fmt.Sprintf("%d/%s.txt", novelID, key)
			dst := filepath.Join(siteDir, "runtime", "txt", path)
			os.MkdirAll(filepath.Dir(dst), 0755)
			os.WriteFile(dst, []byte(compressText(c.Body)), 0644)
			newOC.Keys = append(newOC.Keys, key)
			newOC.Map[key] = &chapEntry{Title: c.Title, UpdateTime: now, Issued: 1,
				Word: runeLen(c.Body), Auto: 0, Path: path}
		}
	}
	for i, k := range oc.Keys {
		addInserts(i)
		newOC.Keys = append(newOC.Keys, k)
	}
	addInserts(len(oc.Keys))
	words := 0
	for _, k := range newOC.Keys {
		words += newOC.Map[k].Word
	}
	if _, err := db.Exec("UPDATE ky_novel_chapter SET chapter=?,updated=? WHERE id=?",
		encodeChapterBlob(newOC), updatedJSON(newOC, now), rowID); err != nil {
		sdgRestore(novelID, snap)
		return false, "目录更新失败已回滚: " + err.Error()
	}
	db.Exec("UPDATE ky_novel SET word=?,update_time=? WHERE id=?", words, now, novelID)
	ok, errs, st := sdgVerifyBook(novelID)
	if !ok {
		// 既有问题（简介/残章等补前就有）不阻断补章；只拦补章新引入的问题
		newBad := st.Auto > preSt.Auto || st.Missing > preSt.Missing || st.Empty > preSt.Empty ||
			st.Short > preSt.Short || st.NonUTF8 > preSt.NonUTF8 || st.BadPath > preSt.BadPath
		introNew := false
		for _, e := range errs {
			if strings.Contains(e, "简介") {
				found := false
				for _, pe := range preErrs {
					if strings.Contains(pe, "简介") {
						found = true
					}
				}
				if !found {
					introNew = true
				}
			}
		}
		if newBad || introNew {
			sdgRestore(novelID, snap)
			return false, "补后校验不过已回滚: " + strings.Join(errs, "; ")
		}
		clog("REPAIR 既有校验问题保留 %s id=%d %s", title, novelID, strings.Join(errs, "; "))
	}
	os.RemoveAll(snap.bakDir)
	clog("REPAIR OK %s id=%d exist=%d->%d inserts=%d first=%s last=%s", title, novelID, len(oc.Keys), len(newOC.Keys), len(inserts), first, last)
	return true, fmt.Sprintf("补%d章 %d->%d first=%s last=%s", len(inserts), len(oc.Keys), len(newOC.Keys), first, last)
}

// sudugu-repair [bookID|all] [--dry-run]：all=全部速读谷书（章数>=850优先排查截断）
func suduguRepair(arg string, dryRun bool) {
	if arg != "" && arg != "all" && arg != "all0" {
		id := int64(atoi(arg))
		ok, msg := sdgRepairBook(id, dryRun)
		clog("REPAIR id=%d ok=%v %s", id, ok, msg)
		return
	}
	ser := 1
	if arg == "all0" {
		ser = 0
	}
	rows, err := db.Query("SELECT n.id,n.title,n.serialize,c.updated FROM ky_novel n JOIN ky_novel_chapter c ON c.novel_id=n.id WHERE n.reurl LIKE '%sudugu520%' AND n.serialize=? ORDER BY n.id", ser)
	if err != nil {
		clog("repair query err %v", err)
		return
	}
	type todoT struct {
		id    int64
		title string
		ser   int
		count int
	}
	var todo []todoT
	for rows.Next() {
		var t todoT
		var upd string
		rows.Scan(&t.id, &t.title, &t.ser, &upd)
		var uu struct {
			Count int `json:"count"`
		}
		json.Unmarshal([]byte(upd), &uu)
		t.count = uu.Count
		if t.count >= 850 {
			todo = append(todo, t)
		}
	}
	rows.Close()
	clog("repair todo books=%d dry=%v", len(todo), dryRun)
	done, repaired, fail := 0, 0, 0
	for _, t := range todo {
		ok, msg := sdgRepairBook(t.id, dryRun)
		if !ok {
			fail++
			clog("REPAIR FAIL id=%d %s ser=%d count=%d %s", t.id, t.title, t.ser, t.count, msg)
		} else if strings.Contains(msg, "无需补") {
			done++
			clog("REPAIR NONE id=%d %s ser=%d count=%d %s", t.id, t.title, t.ser, t.count, msg)
		} else {
			repaired++
			clog("REPAIR %s id=%d %s ser=%d count=%d %s", map[bool]string{true: "DRY", false: "DONE"}[dryRun], t.id, t.title, t.ser, t.count, msg)
		}
		time.Sleep(6 * time.Second)
	}
	clog("REPAIR ALL DONE none=%d repaired=%d fail=%d total=%d", done, repaired, fail, len(todo))
}
