package main

// 每日校验 / 起点榜同步 / 横幅轮换 / 磁盘日志清理（validate.php / qidian_rank.php / banner_rotate.php / disk_log_clean.sh 对齐）

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// ---------- validate ----------
var validateAdPatterns = []string{"速读谷", "sudugu520", "8xiaoshuo", "奇书网", "3qishu", "feishuwx", "suyingwang", "笔趣阁", "小说阅读网", "免费提供", "请大家收藏", "更新速度全网最快", "本书来自", "本书由", "首发于", "请勿转载", "转载请注明", "章节错误", "点此举报", "加入书签", "方便阅读", "最新章节请收藏", "手机阅读", "公众号", "防盗章节", "仅供个人阅读", "无错字精校版", "请多多分享", "谷内无错", "rourouwu", "肉肉屋", "来源：", "来源:"}

var validateSplitRe = regexp.MustCompile(`(?i)\r\n|\r|\n|<br\s*/?>|</p>`)
var validateURLRe = regexp.MustCompile(`(?i)(https?://|www\.[a-z0-9\-]+\.[a-z]{2,}|wap\.[a-z0-9\-]+\.[a-z]{2,}|txt80\.com|txt80\.cc|txt80\.la|txt02\.com|txt53\.com|txt8080\.com|quanben\.io|biquge\.biz|101kan\.com|101kks\.com|xxsy\.net|qtshuxs@163\.com|6899\.cc|kanshu58\.com|shuhaige\.net|shukeba\.com|feisuxs\.com|qb5\.com|wosouxs\.com|sudugu\.org|shudugu\.org|gougoukshu\.com|miguxs\.com|jingpinxswz\.com|maoyanxs\.com|jxs\.biz|xt\.xyz|zww\.xyz|doudou\.co|ksk\.us|read_content_up|用户上传之内容结束)`)

func validateCleanText(t string) string {
	if t == "" {
		return t
	}
	t = stripSpacePlaceholders(t)
	lines := validateSplitRe.Split(t, -1)
	var keep []string
	for _, ln := range lines {
		bad := false
		for _, p := range validateAdPatterns {
			if strings.Contains(ln, p) {
				bad = true
				break
			}
		}
		if validateURLRe.MatchString(ln) && runeLen(ln) < 260 {
			bad = true
		}
		if !bad && strings.TrimSpace(stripTagsAll(ln)) != "" {
			keep = append(keep, ln)
		}
	}
	return strings.Join(keep, "\n")
}

type novelRow struct {
	ID        int64
	Title     string
	Author    string
	Pic       string
	Content   string
	Serialize int
	Update    int64
}

func runValidate() {
	rows, err := db.Query("SELECT id,title,author,pic,content,serialize,update_time FROM ky_novel")
	if err != nil {
		clog("validate query err %v", err)
		return
	}
	var novels []novelRow
	for rows.Next() {
		var n novelRow
		rows.Scan(&n.ID, &n.Title, &n.Author, &n.Pic, &n.Content, &n.Serialize, &n.Update)
		novels = append(novels, n)
	}
	rows.Close()
	var issues []string
	fixed := 0
	noticeRe := regexp.MustCompile(`^(请假|请假条|上架感言|完本感言|完结感言|感言|单章|通知|公告|更新说明|更新晚|晚半小时|晚十分钟|卡文|码字中|家里有事|休息一天|停更|断更|恢复更新|延迟更新|推迟更新|今天更新|今晚更新|明天更新|抽奖|活动|新书已发|作者的话|作品相关|总结|汇报|感谢|致谢|抱歉|道歉|拜年|节日快乐)`)
	chapPrefixRe := regexp.MustCompile(`^第[0-9一二三四五六七八九十百千零两]+[章节回]\s*`)
	for _, n := range novels {
		c := validateCleanText(n.Content)
		if c != n.Content {
			db.Exec("UPDATE ky_novel SET content=? WHERE id=?", c, n.ID)
			fixed++
		}
		if strings.TrimSpace(n.Content) == "" {
			issues = append(issues, fmt.Sprintf("%d %s 简介空", n.ID, n.Title))
		}
		if n.Pic == "" {
			issues = append(issues, fmt.Sprintf("%d %s 封面空", n.ID, n.Title))
		}
		var rowID int64
		var blob, updated string
		var collectID int
		err := db.QueryRow("SELECT id,chapter,updated,collect_id FROM ky_novel_chapter WHERE novel_id=?", n.ID).
			Scan(&rowID, &blob, &updated, &collectID)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%d %s 无目录", n.ID, n.Title))
			continue
		}
		oc := decodeChapterBlob(blob)
		if len(oc.Keys) == 0 {
			issues = append(issues, fmt.Sprintf("%d %s 目录空/损坏", n.ID, n.Title))
			continue
		}
		seenTitle := map[string]bool{}
		newOC := &orderedChapters{Map: map[string]*chapEntry{}}
		removed := 0
		for _, k := range oc.Keys {
			v := oc.Map[k]
			t := strings.TrimSpace(stripTagsAll(decU(v.Title)))
			if t != v.Title {
				v.Title = t
				removed++
			}
			if regexp.MustCompile(`^(说明|介绍|作品说明|内容简介|书籍说明|收录说明|作品相关)$`).MatchString(t) {
				removed++
				continue
			}
			if v.Word < 1500 && noticeRe.MatchString(chapPrefixRe.ReplaceAllString(t, "")) {
				removed++
				continue
			}
			if seenTitle[t] && t != "" {
				removed++
				continue
			}
			seenTitle[t] = true
			newOC.Keys = append(newOC.Keys, k)
			newOC.Map[k] = v
		}
		if removed > 0 && len(newOC.Keys) > 0 {
			last := newOC.Map[newOC.Keys[len(newOC.Keys)-1]]
			db.Exec("UPDATE ky_novel_chapter SET chapter=?,updated=? WHERE id=?",
				encodeChapterBlob(newOC), updatedJSON(newOC, last.UpdateTime), rowID)
			fixed++
			issues = append(issues, fmt.Sprintf("%d %s 删说明/重复章 %d", n.ID, n.Title, removed))
		}
		var uu struct {
			Title string `json:"title"`
		}
		json.Unmarshal([]byte(updated), &uu)
		if regexp.MustCompile(`\\u[0-9a-fA-F]{4}`).MatchString(uu.Title) {
			issues = append(issues, fmt.Sprintf("%d %s 最新章节unicode残留", n.ID, n.Title))
		}
		if n.Serialize == 0 && collectID > 0 && time.Now().Unix()-n.Update > 30*86400 {
			issues = append(issues, fmt.Sprintf("%d %s 连载停更超30天", n.ID, n.Title))
		}
	}
	// 已缓存正文广告行清理（近2天文件）
	cleanedFiles := 0
	txtDir := filepath.Join(siteDir, "runtime", "txt")
	// 并发清理（功能与原逐文件一致，仅提速）
	jobs := make(chan string, 256)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				raw, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				t, _ := decompressText(string(raw))
				c := validateCleanText(t)
				if c != t {
					os.WriteFile(p, []byte(compressText(c)), 0644)
					mu.Lock()
					cleanedFiles++
					mu.Unlock()
				}
			}
		}()
	}
	filepath.Walk(txtDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(info.Name(), ".txt") {
			return nil
		}
		if time.Since(info.ModTime()) > 2*24*time.Hour {
			return nil
		}
		jobs <- p
		return nil
	})
	close(jobs)
	wg.Wait()
	// 简介补全（每轮最多200本，941本积压曾因30本/轮长期补不完）
	introFixed := 0
	for _, n := range novels {
		c := strings.TrimSpace(n.Content)
		if introBad(c) {
			if introFixed < 200 {
				newIntro := fixIntro(n.Title, n.Author, c)
				db.Exec("UPDATE ky_novel SET content=? WHERE id=?", newIntro, n.ID)
				introFixed++
				suffix := ""
				if newIntro == "" {
					suffix = "->清空垃圾"
				}
				issues = append(issues, fmt.Sprintf("%d %s 简介已补全(起点优先)%s", n.ID, n.Title, suffix))
				time.Sleep(2 * time.Second)
			} else {
				issues = append(issues, fmt.Sprintf("%d %s 简介不完整待补(起点优先)", n.ID, n.Title))
			}
		}
	}
	// 正文可读性抽查 + auto未缓存 + 豆腐封面
	autoTotal := 0
	for _, n := range novels {
		var blob string
		if db.QueryRow("SELECT chapter FROM ky_novel_chapter WHERE novel_id=?", n.ID).Scan(&blob) != nil {
			continue
		}
		oc := decodeChapterBlob(blob)
		if len(oc.Keys) == 0 {
			continue
		}
		badPath, bookAuto := 0, 0
		for _, k := range oc.Keys {
			v := oc.Map[k]
			if v.Auto != 0 {
				autoTotal++
				bookAuto++
			}
			if strings.Contains(v.Path, `\`) {
				badPath++
			}
		}
		if bookAuto > 0 {
			issues = append(issues, fmt.Sprintf("%d %s auto未缓存 %d 章(须整本TXT导入, sudugu_backfill.php)", n.ID, n.Title, bookAuto))
		}
		if badPath > 0 {
			issues = append(issues, fmt.Sprintf("%d %s 章节路径含反斜杠 %d 章(CMS读不到正文,需修复path)", n.ID, n.Title, badPath))
		}
		picks := []string{oc.Keys[0], oc.Keys[len(oc.Keys)/2]}
		for _, k := range picks {
			v := oc.Map[k]
			if v.Auto != 0 {
				continue
			}
			fp := filepath.Join(siteDir, "runtime", "txt", strings.ReplaceAll(v.Path, `\`, "/"))
			raw, err := os.ReadFile(fp)
			if err != nil {
				issues = append(issues, fmt.Sprintf("%d %s 章节文件缺失 %s", n.ID, n.Title, v.Title))
				continue
			}
			t, _ := decompressText(string(raw))
			if runeLen(strings.TrimSpace(stripTagsAll(t))) < 30 {
				issues = append(issues, fmt.Sprintf("%d %s 章节正文空/转码失败 %s", n.ID, n.Title, v.Title))
			}
			if !utf8.ValidString(t) {
				issues = append(issues, fmt.Sprintf("%d %s 章节非UTF-8 %s", n.ID, n.Title, v.Title))
			}
		}
		if n.Pic != "" && regexp.MustCompile(`^/uploads/novel/20`).MatchString(n.Pic) {
			if raw, err := os.ReadFile(siteDir + n.Pic); err == nil {
				if im, err := jpeg.Decode(bytes.NewReader(raw)); err == nil {
					b := im.Bounds()
					if b.Dx() == 600 && b.Dy() == 800 {
						corners := map[color.Color]bool{
							im.At(2, 2): true, im.At(b.Dx()-3, 2): true,
							im.At(2, b.Dy()-3): true, im.At(b.Dx()-3, b.Dy()-3): true,
						}
						if len(corners) <= 2 {
							issues = append(issues, fmt.Sprintf("%d %s 疑似豆腐块封面", n.ID, n.Title))
						}
					}
				}
			}
		}
	}
	if autoTotal > 0 {
		issues = append(issues, fmt.Sprintf("auto未缓存章节共 %d 章(目标0, 须整本TXT导入)", autoTotal))
	}
	out, _ := json.MarshalIndent(map[string]any{
		"time": time.Now().In(loc).Format("2006-01-02 15:04:05"), "auto_uncached": autoTotal, "issues": issues,
	}, "", "    ")
	os.WriteFile(chuxinDir+"/issues.json", out, 0644)
	clog("validate done books=%d fixed=%d cleanedTxt=%d auto_uncached=%d issues=%d", len(novels), fixed, cleanedFiles, autoTotal, len(issues))
	for i, s := range issues {
		if i >= 30 {
			break
		}
		fmt.Println("  " + s)
	}
}

// ---------- 起点榜 ----------
// hash01 按书名+作者+盐做稳定伪随机（0~1），同一本书每天尾数一致、不同书不同值
func hash01(salt, title, author string) float64 {
	h := fnv.New64a()
	h.Write([]byte(salt + "|" + title + "|" + author))
	return float64(h.Sum64()%100000) / 100000
}

func runQidianRank() {
	// 起点不公开真实点击数，按全网排行名次折算到正常量级：
	// 总榜第1约52万、分类榜第1约13万，带每书固定随机尾数，不取整、不雷同
	ranks := []struct {
		key, name string
		weight    float64
	}{{"hotsales", "畅销榜", 1.0}, {"yuepiao", "月票榜", 1.0}, {"readindex", "阅读指数榜", 0.9}, {"rec", "推荐榜", 0.8}, {"sign", "签约榜", 0.6}, {"newbook", "新书榜", 0.5}}
	type info struct {
		rank, hits, day, week, month, recommend int
		author, list                            string
	}
	all := map[string]info{}
	re := regexp.MustCompile(`(?s)_ranking_\w+[^>]*>(\d+)</div><h2[^>]*>([^<]+)</h2>.*?<p class="_subTitle_\w+">([^<]+) <em>`)
	// 分类畅销/月票榜（全网排行分榜，权重低于总榜；不含轻小说/短篇）
	for _, cat := range []int{21, 1, 2, 22, 4, 15, 6, 5, 7, 8, 9, 10} {
		ranks = append(ranks,
			struct {
				key, name string
				weight    float64
			}{fmt.Sprintf("hotsales/catid%d", cat), fmt.Sprintf("分类畅销榜%d", cat), 0.25},
			struct {
				key, name string
				weight    float64
			}{fmt.Sprintf("yuepiao/catid%d", cat), fmt.Sprintf("分类月票榜%d", cat), 0.25})
	}
	for _, r := range ranks {
		body, code := httpGet("https://m.qidian.com/rank/"+r.key+"/", "", "", 25, true)
		if code != 200 || len(body) == 0 {
			fmt.Printf("%s fetch fail\n", r.name)
			continue
		}
		cnt := 0
		for _, m := range re.FindAllStringSubmatch(string(body), -1) {
			rank := atoi(m[1])
			title := strings.TrimSpace(html.UnescapeString(m[2]))
			if title == "捞尸人" { // 晚风定：不进推荐/排行榜，同步时排除
				continue
			}
			author := strings.TrimSpace(m[3])
			jitter := 0.82 + 0.36*hash01("hits", title, author)
			hits := int(520000 * r.weight / math.Pow(float64(rank), 0.55) * jitter)
			if hits < 3000 {
				hits = 3000 + int(hash01("floor", title, author)*4000)
			}
			month := int(float64(hits) * (0.06 + 0.08*hash01("month", title, author)))
			week := int(float64(month) * (0.18 + 0.14*hash01("week", title, author)))
			day := int(float64(week) * (0.10 + 0.12*hash01("day", title, author)))
			recommend := int(float64(hits) * (0.004 + 0.008*hash01("rec", title, author)))
			if day < 1 {
				day = 1 + int(hash01("dayfloor", title, author)*20)
			}
			if old, ok := all[title]; !ok || hits > old.hits {
				all[title] = info{rank, hits, day, week, month, recommend, author, r.name}
			}
			cnt++
		}
		fmt.Printf("%s parsed %d\n", r.name, cnt)
		time.Sleep(2 * time.Second)
	}
	if len(all) == 0 {
		fmt.Println("qidian rank unavailable, keep existing order")
		os.Exit(1)
	}
	matched := 0
	type miss struct {
		Title  string `json:"title"`
		Author string `json:"author"`
		Rank   int    `json:"rank"`
		List   string `json:"list"`
	}
	var missing []miss
	// 清掉上一轮榜单标记（总点击保留），掉榜的书不再冒充当前全网排行。
	// 上一轮同步名单存 qidian_synced.json；hits_month>90000 是旧版离谱折算的存量标记，一并清。
	decay := func(id int64) { // 掉榜不归零：日/周/月点击与推荐票按总点击衰减到正常小量级
		var title, author string
		var hits int
		if db.QueryRow("SELECT title,author,hits FROM ky_novel WHERE id=?", id).Scan(&title, &author, &hits) != nil {
			return
		}
		month := int(float64(hits) * (0.02 + 0.03*hash01("dmonth", title, author)))
		week := int(float64(month) * (0.15 + 0.15*hash01("dweek", title, author)))
		day := int(float64(week) * (0.08 + 0.14*hash01("dday", title, author)))
		rec := int(float64(hits) * (0.003 + 0.007*hash01("drec", title, author)))
		db.Exec("UPDATE ky_novel SET hits_day=?,hits_week=?,hits_month=?,recommend=? WHERE id=?", day, week, month, rec, id)
	}
	if raw, err := os.ReadFile(chuxinDir + "/qidian_synced.json"); err == nil {
		var prev struct {
			IDs []int64 `json:"ids"`
		}
		if json.Unmarshal(raw, &prev) == nil {
			for _, pid := range prev.IDs {
				decay(pid)
			}
		}
	}
	if rows, err := db.Query("SELECT id FROM ky_novel WHERE hits_month>90000"); err == nil {
		var legacy []int64
		for rows.Next() {
			var lid int64
			if rows.Scan(&lid) == nil {
				legacy = append(legacy, lid)
			}
		}
		rows.Close()
		for _, lid := range legacy {
			decay(lid)
		}
	}
	// 捞尸人：不进推荐/排行榜，但详情页数值也正常化（不再是200万整）
	{
		hits := 78000 + int(hash01("laoshi", "捞尸人", "")*30000)
		month := int(float64(hits) * (0.06 + 0.08*hash01("month", "捞尸人", "")))
		week := int(float64(month) * (0.18 + 0.14*hash01("week", "捞尸人", "")))
		day := int(float64(week) * (0.10 + 0.12*hash01("day", "捞尸人", "")))
		rec := int(float64(hits) * (0.004 + 0.008*hash01("rec", "捞尸人", "")))
		db.Exec("UPDATE ky_novel SET hits=?,hits_day=?,hits_week=?,hits_month=?,recommend=?,position=position & ~4 WHERE title='捞尸人'", hits, day, week, month, rec)
	}
	var syncedIDs []int64
	for title, in := range all {
		var id int64
		err := db.QueryRow("SELECT id FROM ky_novel WHERE title=? AND author=?", title, in.author).Scan(&id)
		if err != nil {
			err = db.QueryRow("SELECT id FROM ky_novel WHERE title=?", title).Scan(&id)
		}
		if err == nil {
			db.Exec("UPDATE ky_novel SET hits=?,hits_day=?,hits_week=?,hits_month=?,recommend=? WHERE id=?",
				in.hits, in.day, in.week, in.month, in.recommend, id)
			syncedIDs = append(syncedIDs, id)
			matched++
			fmt.Printf("  sync #%d %s / %s (%s) hits=%d month=%d recommend=%d\n", in.rank, title, in.author, in.list, in.hits, in.month, in.recommend)
		} else {
			missing = append(missing, miss{title, in.author, in.rank, in.list})
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].Rank < missing[j].Rank })
	if missing == nil {
		missing = []miss{}
	}
	b1, _ := json.MarshalIndent(map[string]any{"time": time.Now().In(loc).Format("2006-01-02 15:04:05"), "missing": missing}, "", "    ")
	os.WriteFile(chuxinDir+"/qidian_missing.json", b1, 0644)
	b2, _ := json.MarshalIndent(map[string]any{"time": time.Now().In(loc).Format("2006-01-02 15:04:05"), "total": len(all), "matched": matched}, "", "    ")
	os.WriteFile(chuxinDir+"/qidian_rank.json", b2, 0644)
	if syncedIDs == nil {
		syncedIDs = []int64{}
	}
	b3, _ := json.MarshalIndent(map[string]any{"time": time.Now().In(loc).Format("2006-01-02 15:04:05"), "ids": syncedIDs}, "", "    ")
	os.WriteFile(chuxinDir+"/qidian_synced.json", b3, 0644)
	clog("qidian sync total=%d matched=%d missing=%d", len(all), matched, len(missing))
	for i, x := range missing {
		if i >= 10 {
			break
		}
		fmt.Printf("  missing #%d %s / %s (%s)\n", x.Rank, x.Title, x.Author, x.List)
	}
}

// ---------- 字数回填 ----------
// runFixWords 以章节目录每章 word 求和为准回填总字数；条目 word 缺失的读正文文件数汉字/字符。
func runFixWords() {
	rows, err := db.Query("SELECT n.id,n.title,IFNULL(n.word,0),c.chapter FROM ky_novel n JOIN ky_novel_chapter c ON c.novel_id=n.id")
	if err != nil {
		clog("fix-words query err %v", err)
		os.Exit(1)
	}
	type bk struct {
		id, word int64
		title    string
		blob     string
	}
	var books []bk
	for rows.Next() {
		var b bk
		if rows.Scan(&b.id, &b.title, &b.word, &b.blob) == nil {
			books = append(books, b)
		}
	}
	rows.Close()
	changed, zeroBefore, stillZero := 0, 0, 0
	for _, b := range books {
		if b.word == 0 {
			zeroBefore++
		}
		oc := decodeChapterBlob(b.blob)
		total := 0
		for _, k := range oc.Keys {
			v := oc.Map[k]
			if v.Word > 0 {
				total += v.Word
				continue
			}
			if v.Auto != 0 || v.Path == "" {
				continue
			}
			fp := filepath.Join(siteDir, "runtime", "txt", strings.ReplaceAll(v.Path, `\`, "/"))
			raw, err := os.ReadFile(fp)
			if err != nil {
				continue
			}
			t, _ := decompressText(string(raw))
			total += runeLen(strings.TrimSpace(stripTagsAll(t)))
		}
		if total == 0 {
			stillZero++
			continue
		}
		if int64(total) != b.word {
			db.Exec("UPDATE ky_novel SET word=? WHERE id=?", total, b.id)
			changed++
		}
	}
	fmt.Printf("fix-words total=%d zero_before=%d changed=%d still_zero=%d\n", len(books), zeroBefore, changed, stillZero)
	clog("fix-words total=%d zero_before=%d changed=%d still_zero=%d", len(books), zeroBefore, changed, stillZero)
}

// runFixHits 给非起点榜同步的书补正常量级点击/推荐票：
// 总点击0的按字数折算小量级（几百到几千），>=100万的离谱存量改正常值，
// 推荐票/日周月点击为0的按总点击比例派生，每书尾数不同。榜单同步书不动。
func runFixHits() {
	synced := map[int64]bool{}
	if raw, err := os.ReadFile(chuxinDir + "/qidian_synced.json"); err == nil {
		var sf struct {
			IDs []int64 `json:"ids"`
		}
		if json.Unmarshal(raw, &sf) == nil {
			for _, id := range sf.IDs {
				synced[id] = true
			}
		}
	}
	rows, err := db.Query("SELECT id,title,author,IFNULL(word,0),hits,hits_day,hits_week,hits_month,recommend FROM ky_novel WHERE status=1")
	if err != nil {
		clog("fix-hits query err %v", err)
		os.Exit(1)
	}
	type bk struct {
		id                                int64
		title, author                     string
		word, hits, day, week, month, rec int
	}
	var books []bk
	for rows.Next() {
		var b bk
		if rows.Scan(&b.id, &b.title, &b.author, &b.word, &b.hits, &b.day, &b.week, &b.month, &b.rec) == nil {
			books = append(books, b)
		}
	}
	rows.Close()
	changed := 0
	for _, b := range books {
		if synced[b.id] {
			continue
		}
		hits, day, week, month, rec := b.hits, b.day, b.week, b.month, b.rec
		if b.title == "捞尸人" {
			hits = 78000 + int(hash01("laoshi", b.title, "")*30000)
			month = int(float64(hits) * (0.06 + 0.08*hash01("month", b.title, "")))
			week = int(float64(month) * (0.18 + 0.14*hash01("week", b.title, "")))
			day = int(float64(week) * (0.10 + 0.12*hash01("day", b.title, "")))
			rec = int(float64(hits) * (0.004 + 0.008*hash01("rec", b.title, "")))
		} else {
			if hits == 0 || hits >= 1000000 {
				hits = 300 + int(float64(b.word)/1000*(0.5+1.5*hash01("base", b.title, b.author))) + int(hash01("base2", b.title, b.author)*500)
			}
			if month == 0 {
				month = int(float64(hits) * (0.03 + 0.05*hash01("month", b.title, b.author)))
			}
			if week == 0 {
				week = int(float64(month) * (0.15 + 0.17*hash01("week", b.title, b.author)))
			}
			if day == 0 {
				day = int(float64(week) * (0.08 + 0.16*hash01("day", b.title, b.author)))
			}
			if rec == 0 {
				rec = int(float64(hits) * (0.004 + 0.008*hash01("rec", b.title, b.author)))
				if rec == 0 {
					rec = 1 + int(hash01("recfloor", b.title, b.author)*9)
				}
			}
			if day == 0 {
				day = 1 + int(hash01("dayfloor", b.title, b.author)*5)
			}
		}
		if hits != b.hits || day != b.day || week != b.week || month != b.month || rec != b.rec {
			db.Exec("UPDATE ky_novel SET hits=?,hits_day=?,hits_week=?,hits_month=?,recommend=? WHERE id=?", hits, day, week, month, rec, b.id)
			changed++
		}
	}
	fmt.Printf("fix-hits total=%d synced_skip=%d changed=%d\n", len(books), len(synced), changed)
	clog("fix-hits total=%d synced_skip=%d changed=%d", len(books), len(synced), changed)
}

// ---------- 横幅轮换 ----------
func wrapBannerText(text string, size float64, maxW, maxLines int) []string {
	text = regexp.MustCompile(`\s+`).ReplaceAllString(strings.TrimSpace(stripTagsAll(text)), " ")
	face := fontFace(size, true)
	var lines []string
	line := ""
	for _, ch := range text {
		if textWidth(face, line+string(ch)) > maxW && line != "" {
			lines = append(lines, line)
			line = string(ch)
			if len(lines) >= maxLines {
				break
			}
		} else {
			line += string(ch)
		}
	}
	if len(lines) < maxLines && line != "" {
		lines = append(lines, line)
	}
	if len(lines) == maxLines {
		lines[maxLines-1] = strings.TrimRight(lines[maxLines-1], " ") + "…"
	}
	return lines
}

func runBanner(force bool) {
	stateFile := chuxinDir + "/banner_state.json"
	state := map[string]any{}
	if b, err := os.ReadFile(stateFile); err == nil {
		json.Unmarshal(b, &state)
	}
	now := time.Now().Unix()
	if !force {
		if last := int64(stateInt(state, "last_time", 0)); last > 0 && now-last < 3*86400 {
			clog("banner skip, last %s", time.Unix(last, 0).In(loc).Format("2006-01-02 15:04:05"))
			return
		}
	}
	batchNo := stateInt(state, "batch_no", 0)
	var lastIDs []int
	if v, ok := state["last_ids"].([]any); ok {
		for _, x := range v {
			if f, ok := x.(float64); ok {
				lastIDs = append(lastIDs, int(f))
			}
		}
	}
	if len(lastIDs) == 0 {
		rows, _ := db.Query("SELECT link FROM ky_slider WHERE status=1")
		if rows != nil {
			for rows.Next() {
				var link string
				rows.Scan(&link)
				if m := regexp.MustCompile(`/novel/(\d+)\.html`).FindStringSubmatch(link); m != nil {
					lastIDs = append(lastIDs, atoi(m[1]))
				}
			}
			rows.Close()
		}
	}
	type cand struct {
		id, category, serialize, word, hitsDay, hitsWeek, hitsMonth, favorites int
		title, author, pic, content                                            string
		score                                                                  float64
	}
	rows, err := db.Query(`SELECT id,title,author,category,pic,content,serialize,word,hits_day,hits_week,hits_month,favorites
		FROM ky_novel WHERE status=1 AND title<>'捞尸人' AND id NOT IN (136,137,143,144,150,151) AND word>=300000`)
	if err != nil {
		clog("banner query err %v", err)
		os.Exit(1)
	}
	var pool []cand
	for rows.Next() {
		var c cand
		rows.Scan(&c.id, &c.title, &c.author, &c.category, &c.pic, &c.content, &c.serialize, &c.word, &c.hitsDay, &c.hitsWeek, &c.hitsMonth, &c.favorites)
		if runeLen(strings.TrimSpace(stripTagsAll(c.content))) < 20 {
			continue
		}
		wordCap := c.word
		if wordCap > 5000000 {
			wordCap = 5000000
		}
		// 月点击已是正常量级（起点榜同步折算），直接按热度计分
		c.score = float64(c.hitsMonth*10+c.hitsWeek*20+c.hitsDay*50+c.favorites*3000) + float64(wordCap)/100
		if c.serialize != 0 {
			c.score += 20000
		}
		pool = append(pool, c)
	}
	rows.Close()
	sort.Slice(pool, func(i, j int) bool { return pool[i].score > pool[j].score })
	if len(pool) > 30 {
		pool = pool[:30]
	}
	if len(pool) < 5 {
		fmt.Println("pool too small")
		os.Exit(1)
	}
	offset := (batchNo * 5) % len(pool)
	var picked []cand
	catCount := map[int]int{}
	for pass := 0; pass < 3 && len(picked) < 5; pass++ {
		for i := 0; i < len(pool) && len(picked) < 5; i++ {
			c := pool[(offset+i)%len(pool)]
			dup := false
			for _, p := range picked {
				if p.id == c.id {
					dup = true
				}
			}
			if dup {
				continue
			}
			if pass == 0 {
				for _, id := range lastIDs {
					if id == c.id {
						dup = true
					}
				}
				if dup {
					continue
				}
			}
			if pass < 2 && catCount[c.category] >= 2 {
				continue
			}
			picked = append(picked, c)
			catCount[c.category]++
		}
	}
	if len(picked) < 5 {
		fmt.Println("pick failed")
		os.Exit(1)
	}
	palettes := map[int][3][3]int{
		18: {{238, 234, 248}, {64, 40, 120}, {196, 52, 60}}, 19: {{232, 242, 238}, {36, 92, 84}, {196, 52, 60}},
		20: {{246, 238, 226}, {122, 76, 36}, {178, 44, 44}}, 21: {{230, 238, 248}, {32, 72, 140}, {220, 80, 40}},
		22: {{228, 236, 250}, {24, 48, 110}, {40, 140, 220}}, 23: {{236, 234, 242}, {52, 44, 84}, {150, 40, 60}},
		34: {{230, 246, 238}, {20, 110, 70}, {220, 120, 30}}, 35: {{240, 236, 246}, {92, 64, 130}, {196, 52, 60}},
	}
	outDir := filepath.Join(siteDir, "uploads", "slider", "chuxin")
	os.MkdirAll(outDir, 0755)
	stamp := time.Unix(now, 0).In(loc).Format("20060102-150405")
	type slider struct {
		title, picpath, link string
		sort                 int
	}
	var sliders []slider
	for idx, c := range picked {
		const W, H = 1120, 360
		img := image.NewRGBA(image.Rect(0, 0, W, H))
		pal, ok := palettes[c.category]
		if !ok {
			pal = palettes[18]
		}
		for x := 0; x < W; x++ {
			t := float64(x) / W
			col := color.RGBA{
				uint8(float64(pal[0][0]) + (255-float64(pal[0][0]))*t*0.4),
				uint8(float64(pal[0][1]) + (255-float64(pal[0][1]))*t*0.4),
				uint8(float64(pal[0][2]) + (255-float64(pal[0][2]))*t*0.4), 255}
			fillRect(img, x, 0, x+1, H, col)
		}
		seed := int64(0)
		for _, ch := range c.title + c.author {
			seed = seed*31 + int64(ch)
		}
		rng := newRNG(seed)
		fillEllipse(img, 930, 60, 85, 85, color.RGBA{uint8(pal[2][0]), uint8(pal[2][1]), uint8(pal[2][2]), 215})
		for layer := 0; layer < 3; layer++ {
			alpha := uint8(255 - (95 - layer*28))
			var pts [][2]int
			for x := 0; x <= W; x += 80 {
				d := x - 560
				if d < 0 {
					d = -d
				}
				pts = append(pts, [2]int{x, 250 + layer*34 + rng.Intn(52) - 26 - d/14})
			}
			pts = append(pts, [2]int{W, H}, [2]int{0, H})
			fillPolygon(img, pts, color.RGBA{uint8(pal[1][0]), uint8(pal[1][1]), uint8(pal[1][2]), alpha})
		}
		dark := color.RGBA{34, 34, 40, 255}
		accent := color.RGBA{uint8(pal[2][0]), uint8(pal[2][1]), uint8(pal[2][2]), 255}
		deep := color.RGBA{uint8(pal[1][0]), uint8(pal[1][1]), uint8(pal[1][2]), 255}
		cat := catNameMap[c.category]
		if cat == "" {
			cat = "小说"
		}
		face22 := fontFace(22, true)
		cw := textWidth(face22, cat) + 44
		fillRect(img, 86, 44, 64+cw-22, 88, accent)
		fillEllipse(img, 86, 66, 22, 22, accent)
		fillEllipse(img, 64+cw-22, 66, 22, 22, accent)
		drawText(img, face22, 86, 76, color.RGBA{255, 255, 255, 255}, cat)
		meta := "连载中"
		if c.serialize != 0 {
			meta = "已完结"
		}
		meta += fmt.Sprintf(" · %.1f万字", float64(c.word)/10000)
		drawText(img, fontFace(20, true), 64+cw+18, 76, deep, meta)
		size := 64.0
		for size > 34 && textWidth(fontFace(size, false), c.title) > 640 {
			size -= 4
		}
		drawText(img, fontFace(size, false), 64, 176, dark, c.title)
		author := c.author
		if author == "" {
			author = "佚名"
		}
		drawText(img, fontFace(28, false), 64, 222, accent, author+" 著")
		y := 268
		for _, ln := range wrapBannerText(c.content, 21, 660, 2) {
			drawText(img, fontFace(21, true), 64, y, color.RGBA{70, 70, 78, 255}, ln)
			y += 34
		}
		cx, cy, cw2, ch2 := 856, 36, 216, 288
		fillRect(img, cx+8, cy+10, cx+cw2+8, cy+ch2+10, color.RGBA{0, 0, 0, 160})
		fillRect(img, cx-6, cy-6, cx+cw2+6, cy+ch2+6, color.RGBA{255, 255, 255, 255})
		coverOK := false
		if c.pic != "" {
			if raw, err := os.ReadFile(siteDir + c.pic); err == nil {
				if cover, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
					// 简单缩放（最近邻）
					cb := cover.Bounds()
					for yy := 0; yy < ch2; yy++ {
						for xx := 0; xx < cw2; xx++ {
							sx := cb.Min.X + xx*cb.Dx()/cw2
							sy := cb.Min.Y + yy*cb.Dy()/ch2
							img.Set(cx+xx, cy+yy, cover.At(sx, sy))
						}
					}
					coverOK = true
				}
			}
		}
		if !coverOK {
			fillRect(img, cx, cy, cx+cw2, cy+ch2, deep)
			r := []rune(c.title)
			if len(r) > 6 {
				r = r[:6]
			}
			drawText(img, fontFace(30, false), cx+24, cy+150, color.RGBA{255, 255, 255, 255}, string(r))
		}
		file := fmt.Sprintf("banner-%s-%d.jpg", stamp, idx+1)
		f, _ := os.Create(filepath.Join(outDir, file))
		jpeg.Encode(f, img, &jpeg.Options{Quality: 90})
		f.Close()
		sliders = append(sliders, slider{c.title, "/uploads/slider/chuxin/" + file, fmt.Sprintf("/novel/%d.html", c.id), idx + 1})
		fmt.Printf("pick %d %s / %s score=%.0f -> %s\n", c.id, c.title, c.author, c.score, file)
	}
	tx, err := db.Begin()
	if err != nil {
		fmt.Println("DB FAIL", err)
		os.Exit(1)
	}
	tx.Exec("UPDATE ky_slider SET status=0,update_time=? WHERE status=1", now)
	for _, typ := range []int{0, 1} {
		for _, s := range sliders {
			tx.Exec("INSERT INTO ky_slider(title,type,picpath,link,sort,status,create_time,update_time) VALUES(?,?,?,?,?,1,?,?)",
				s.title, typ, s.picpath, s.link, s.sort, now, now)
		}
	}
	if err := tx.Commit(); err != nil {
		tx.Rollback()
		fmt.Println("DB FAIL", err)
		os.Exit(1)
	}
	for _, d := range []string{"runtime/cache", "runtime/temp", "runtime/data"} {
		dir := filepath.Join(siteDir, d)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	var titles []string
	var ids []int
	for _, c := range picked {
		titles = append(titles, c.title)
		ids = append(ids, c.id)
	}
	b, _ := json.MarshalIndent(map[string]any{"last_time": now, "batch_no": batchNo + 1, "last_ids": ids, "titles": titles}, "", "    ")
	os.WriteFile(stateFile, b, 0644)
	clog("banner rotated batch %d: %s", batchNo+1, strings.Join(titles, " / "))
	_ = draw.Draw
}

type simpleRNG struct{ s uint64 }

func newRNG(seed int64) *simpleRNG { return &simpleRNG{uint64(seed)*2654435761 + 1} }
func (r *simpleRNG) Intn(n int) int {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return int((r.s >> 33) % uint64(n))
}

// ---------- 磁盘日志清理 ----------
func runDiskClean() {
	logPath := chuxinDir + "/disk_clean.log"
	lf, _ := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	logf := func(format string, a ...any) {
		line := fmt.Sprintf(format+"\n", a...)
		fmt.Print(line)
		if lf != nil {
			lf.WriteString(line)
		}
	}
	statfs := func() (total, avail uint64) {
		var st syscall.Statfs_t
		syscall.Statfs("/", &st)
		return st.Blocks * uint64(st.Bsize), st.Bavail * uint64(st.Bsize)
	}
	_, availBefore := statfs()
	logf("=== %s disk_log_clean start", time.Now().In(loc).Format("2006-01-02 15:04:05"))
	day := time.Now().In(loc).Format("20060102")
	rotate := func(path string, minSize int64) {
		if fi, err := os.Stat(path); err == nil && fi.Size() > minSize {
			dst := path + "." + day
			os.Rename(path, dst)
			exec.Command("gzip", "-f", dst).Run()
			os.WriteFile(path, nil, 0640)
		}
	}
	rotate("/var/log/nginx/access.log", 1048576)
	rotate("/var/log/nginx/error.log", 1048576)
	exec.Command("nginx", "-s", "reopen").Run()
	deleteOld := func(dir, pattern string, days int) {
		matches, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, m := range matches {
			if fi, err := os.Stat(m); err == nil && time.Since(fi.ModTime()) > time.Duration(days)*24*time.Hour {
				os.Remove(m)
			}
		}
	}
	deleteOld("/var/log/nginx", "*.gz", 7)
	exec.Command("journalctl", "--vacuum-time=3d", "--vacuum-size=100M").Run()
	deleteOld("/var/log", "*.gz", 14)
	deleteOld("/var/log", "*.1", 7)
	if fi, err := os.Stat("/var/log/php7.4-fpm.log"); err == nil && fi.Size() > 10485760 {
		os.Truncate("/var/log/php7.4-fpm.log", 0)
	}
	if out, err := exec.Command("mysql", "-N", "-e", "PURGE BINARY LOGS BEFORE NOW() - INTERVAL 3 DAY;").CombinedOutput(); err != nil {
		_ = out
		logf("binlog purge skipped (binlog off or none)")
	}
	for _, pat := range []string{"/var/log/mysql/slow.log", "/var/log/mysql/general.log", "/var/lib/mysql/*.slow", "/var/lib/mysql/*-slow.log"} {
		matches, _ := filepath.Glob(pat)
		for _, m := range matches {
			rotate(m, 1048576)
		}
	}
	deleteOld("/var/log/mysql", "*.gz", 3)
	deleteOld("/var/lib/mysql", "*.gz", 3)
	exec.Command("mysql", "-N", "-e", "FLUSH LOGS;").Run()
	for _, d := range []struct {
		path string
		days int
	}{{siteDir + "/runtime/log", 3}, {siteDir + "/runtime/temp", 3}, {siteDir + "/runtime/cache", 7}} {
		filepath.Walk(d.path, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && time.Since(info.ModTime()) > time.Duration(d.days)*24*time.Hour {
				os.Remove(p)
			}
			return nil
		})
	}
	logs, _ := filepath.Glob(chuxinDir + "/*.log")
	for _, m := range logs {
		if m == logPath {
			continue
		}
		rotate(m, 5242880)
	}
	deleteOld(chuxinDir, "*.log.*.gz", 7)
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 5242880 {
		if b, err := os.ReadFile(logPath); err == nil && len(b) > 1048576 {
			os.WriteFile(logPath, b[len(b)-1048576:], 0644)
		}
	}
	total, availAfter := statfs()
	var books int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel").Scan(&books)
	var txtBytes int64
	filepath.Walk(filepath.Join(siteDir, "runtime", "txt"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			txtBytes += info.Size()
		}
		return nil
	})
	freed := int64(availAfter) - int64(availBefore)
	alert := 0
	if availAfter < 10737418240 {
		alert = 1
	}
	diskJSON := fmt.Sprintf(`{"time":"%s","total_bytes":%d,"avail_bytes":%d,"avail_gb":%.2f,"books":%d,"txt_bytes":%d,"freed_bytes":%d,"alert_low_disk":%d}`,
		time.Now().In(loc).Format("2006-01-02 15:04:05"), total, availAfter, float64(availAfter)/1073741824, books, txtBytes, freed, alert)
	os.WriteFile(chuxinDir+"/disk.json", []byte(diskJSON+"\n"), 0644)
	logf("avail_before=%d avail_after=%d freed=%d books=%d alert=%d", availBefore, availAfter, freed, books, alert)
	logf("=== %s disk_log_clean done", time.Now().In(loc).Format("2006-01-02 15:04:05"))
	if lf != nil {
		lf.Close()
	}
}

// ---------- 存量占位符清理（&bp 四连 / &nbsp; 字面残留）----------
// clean-placeholders [--apply]：默认只扫描计数；--apply 先把受影响正文
// 原文件与简介原值备份到 /opt/chuxin/backup-placeholders-<时间>/ 再批量清除。
var (
	reNbspPlaceholder = regexp.MustCompile(`(?i)&(?:amp;)*(?:nbsp;?|ensp;?|emsp;?|thinsp;?|#0*160;|#x0*a0;)`)
)

func runCleanPlaceholders(apply bool) {
	txtDir := filepath.Join(siteDir, "runtime", "txt")
	backupDir := ""
	if apply {
		backupDir = filepath.Join(chuxinDir, "backup-placeholders-"+time.Now().In(loc).Format("20060102-150405"))
		if err := os.MkdirAll(backupDir, 0755); err != nil {
			clog("clean-placeholders backup mkdir: %v", err)
			os.Exit(1)
		}
	}
	var mu sync.Mutex
	scanned, affected, cleaned, skipped := 0, 0, 0, 0
	bpCount, nbspCount := 0, 0
	books := map[string]bool{}
	var samples []string
	var manifest []string
	jobs := make(chan string, 256)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				raw, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				t, compressed := decompressText(string(raw))
				bp := countBpPlaceholders(t)
				nbsp := len(reNbspPlaceholder.FindAllString(t, -1))
				mu.Lock()
				scanned++
				if bp+nbsp > 0 {
					affected++
					bpCount += bp
					nbspCount += nbsp
					rel, _ := filepath.Rel(txtDir, p)
					books[filepath.Dir(rel)] = true
					if len(samples) < 10 {
						samples = append(samples, rel)
					}
					manifest = append(manifest, fmt.Sprintf("%s\t%d\t%d", rel, bp, nbsp))
				}
				mu.Unlock()
				if bp+nbsp == 0 || !apply {
					continue
				}
				c := stripSpacePlaceholders(t)
				if strings.TrimSpace(c) == "" && strings.TrimSpace(t) != "" {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				rel, _ := filepath.Rel(txtDir, p)
				bak := filepath.Join(backupDir, rel)
				if err := os.MkdirAll(filepath.Dir(bak), 0755); err != nil {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				if err := os.WriteFile(bak, raw, 0644); err != nil {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				out := c
				if compressed {
					out = compressText(c)
				}
				tmp := p + ".tmp-clean"
				if err := os.WriteFile(tmp, []byte(out), 0644); err != nil {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				if err := os.Rename(tmp, p); err != nil {
					os.Remove(tmp)
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				mu.Lock()
				cleaned++
				mu.Unlock()
			}
		}()
	}
	filepath.Walk(txtDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(info.Name(), ".txt") {
			return nil
		}
		jobs <- p
		return nil
	})
	close(jobs)
	wg.Wait()
	// 简介（ky_novel.content）同类残留
	introAffected, introBp, introNbsp, introCleaned := 0, 0, 0, 0
	rows, err := db.Query("SELECT id,content FROM ky_novel WHERE content LIKE '%&bp%' OR content LIKE '%nbsp%' OR content LIKE '%&#160%' OR content LIKE '%ensp%' OR content LIKE '%emsp%'")
	if err == nil {
		type introRow struct {
			ID      int64  `json:"id"`
			Content string `json:"content"`
		}
		var intros []introRow
		for rows.Next() {
			var r introRow
			if rows.Scan(&r.ID, &r.Content) == nil {
				bp := countBpPlaceholders(r.Content)
				nbsp := len(reNbspPlaceholder.FindAllString(r.Content, -1))
				if bp+nbsp > 0 {
					introAffected++
					introBp += bp
					introNbsp += nbsp
					intros = append(intros, r)
				}
			}
		}
		rows.Close()
		if apply && len(intros) > 0 {
			if b, err := json.Marshal(intros); err == nil {
				os.WriteFile(filepath.Join(backupDir, "intro-backup.json"), b, 0644)
			}
			for _, r := range intros {
				if _, err := db.Exec("UPDATE ky_novel SET content=? WHERE id=?", stripSpacePlaceholders(r.Content), r.ID); err == nil {
					introCleaned++
				}
			}
		}
	}
	if apply {
		sort.Strings(manifest)
		os.WriteFile(filepath.Join(backupDir, "manifest.tsv"),
			[]byte("rel_path\tbp\tnbsp\n"+strings.Join(manifest, "\n")+"\n"), 0644)
	}
	summary, _ := json.MarshalIndent(map[string]any{
		"apply": apply, "scanned_files": scanned, "affected_files": affected,
		"affected_books": len(books), "bp_occurrences": bpCount, "nbsp_occurrences": nbspCount,
		"cleaned_files": cleaned, "skipped_files": skipped,
		"intro_affected": introAffected, "intro_bp": introBp, "intro_nbsp": introNbsp,
		"intro_cleaned": introCleaned, "backup_dir": backupDir, "samples": samples,
	}, "", "    ")
	fmt.Println(string(summary))
}

// ---------- 子命令分发（与原 PHP 脚本参数一致）----------
func runCollectCommand(args []string) {
	if args[0] == "mail-test" { // mail-test <收件邮箱>，不连库
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: chuxin-go mail-test <email>")
			os.Exit(2)
		}
		if err := sendMail(args[1], "初心小说站发信测试", "这是一封初心小说站的发信测试邮件。\n\n发件邮箱 admin@cxshare.cv 已配置为小说站发信邮箱，注册验证码将由此发出。\n\n——初心小说站 book.198918.xyz"); err != nil {
			fmt.Fprintln(os.Stderr, "mail-test failed:", err)
			os.Exit(1)
		}
		fmt.Println("mail-test ok:", args[1])
		return
	}
	if args[0] == "make-cover" { // make-cover <path> <title> <author> [catID]，不连库
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: chuxin-go make-cover <path> <title> <author> [catID]")
			os.Exit(2)
		}
		catID := 18
		if len(args) > 4 {
			if n, err := strconvAtoi(args[4]); err == nil {
				catID = n
			}
		}
		if !makeCover(args[1], args[2], args[3], catID) {
			fmt.Fprintln(os.Stderr, "make-cover failed")
			os.Exit(1)
		}
		fmt.Println("cover ok:", args[1])
		return
	}
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = dsnFromConfig()
	}
	var err error
	db, err = sqlOpen(dsn)
	if err != nil {
		clog("db open: %v", err)
		os.Exit(1)
	}
	if err := db.Ping(); err != nil {
		clog("db ping: %v", err)
		os.Exit(1)
	}
	ensureBuiltinCollectRules()
	arg := func(i, def int) int {
		if i < len(args) {
			if n, err := strconvAtoi(args[i]); err == nil {
				return n
			}
		}
		return def
	}
	switch args[0] {
	case "collect-txt808": // 原 collect_txt808.php <limitNew> [maxPages]
		collectTxt808(arg(1, 25), arg(2, 10))
	case "collect-empire": // 原 collect_empire.php <sjks|qbtr> <limitNew> [maxPages]
		src := "sjks"
		if len(args) > 1 {
			src = args[1]
		}
		collectEmpire(src, arg(2, 6), arg(3, 3))
	case "collect-txtsite": // 破万卷/八零电子书 <powan|txt80> <limitNew> [maxPages]
		src := "powan"
		if len(args) > 1 {
			src = args[1]
		}
		collectTxtSite(src, arg(2, 5), arg(3, 3))
	case "collect-sudugu": // 原 auto_collect.php <zuixin|wanjie> <limitNew>
		mode := "zuixin"
		if len(args) > 1 {
			mode = args[1]
		}
		collectSudugu(mode, arg(2, 30))
	case "sudugu-backfill": // 原 sudugu_backfill.php [limitBooks]
		suduguBackfill(arg(1, 50))
	case "sudugu-repair": // 存量补全 [bookID|all] [--dry-run]
		repairArg, dryRun := "all", false
		for _, a := range args[1:] {
			if a == "--dry-run" {
				dryRun = true
			} else {
				repairArg = a
			}
		}
		suduguRepair(repairArg, dryRun)
	case "validate":
		runValidate()
	case "clean-placeholders": // 存量 &bp/&nbsp; 残留：默认扫描计数，--apply 备份后清理
		apply := false
		for _, a := range args[1:] {
			if a == "--apply" {
				apply = true
			}
		}
		runCleanPlaceholders(apply)
	case "qidian-rank":
		runQidianRank()
	case "fix-words": // 按章节目录 word 求和回填 ky_novel.word（条目 word 为0时读正文数）
		runFixWords()
	case "fix-hits": // 非榜单书点击/推荐票正常化（0或离谱大数改小量级带尾数）
		runFixHits()
	case "banner":
		force := false
		for _, a := range args[1:] {
			if a == "--force" {
				force = true
			}
		}
		runBanner(force)
	case "disk-clean":
		runDiskClean()
	case "cos-check":
		runCosCheck()
	case "cos-migrate": // 按书打包迁 COS [limit] [--delete] [--id N]
		runCosMigrate(args[1:])
	case "regen-covers": // 重做生成封面（pic 为 /uploads/novel/<id>.jpg 且文件为今日恢复批次）
		rows, err := db.Query("SELECT id,title,author,category,pic FROM ky_novel WHERE pic LIKE '/uploads/novel/%.jpg' AND pic NOT LIKE '/uploads/novel/%/%'")
		if err != nil {
			clog("regen-covers query: %v", err)
			os.Exit(1)
		}
		type bk struct {
			id, cat            int
			title, author, pic string
		}
		var books []bk
		for rows.Next() {
			var b bk
			if rows.Scan(&b.id, &b.title, &b.author, &b.cat, &b.pic) == nil {
				books = append(books, b)
			}
		}
		rows.Close()
		cutoff := time.Date(2026, 12, 21, 10, 30, 0, 0, loc)
		done, skip := 0, 0
		for _, b := range books {
			path := filepath.Join(siteDir, b.pic)
			st, err := os.Stat(path)
			if err != nil || st.ModTime().Before(cutoff) {
				skip++
				continue
			}
			if makeCover(path, b.title, b.author, b.cat) {
				done++
			} else {
				skip++
			}
		}
		fmt.Printf("regen-covers done=%d skip=%d total=%d\n", done, skip, len(books))
	case "recommend-top": // 全网/起点排行榜靠前且站内有的书加首页推荐位（position 位 4，后台原有推荐位）；本轮同步名单在 qidian_synced.json
		n := arg(1, 8)
		where := "hits_month>90000" // 旧版存量标记兜底
		if raw, err := os.ReadFile(chuxinDir + "/qidian_synced.json"); err == nil {
			var synced struct {
				IDs []int64 `json:"ids"`
			}
			if json.Unmarshal(raw, &synced) == nil && len(synced.IDs) > 0 {
				parts := make([]string, len(synced.IDs))
				for i, sid := range synced.IDs {
					parts[i] = strconv.FormatInt(sid, 10)
				}
				where = "id IN (" + strings.Join(parts, ",") + ")"
			}
		}
		rows, err := db.Query("SELECT id,title,author,hits FROM ky_novel WHERE status=1 AND "+where+" AND title<>'捞尸人' AND id NOT IN (136,137,143,144,150,151) ORDER BY hits DESC, recommend DESC, id ASC LIMIT ?", n)
		if err != nil {
			clog("recommend-top query: %v", err)
			os.Exit(1)
		}
		type bk struct {
			id, hits      int
			title, author string
		}
		var books []bk
		for rows.Next() {
			var b bk
			if rows.Scan(&b.id, &b.title, &b.author, &b.hits) == nil {
				books = append(books, b)
			}
		}
		rows.Close()
		db.Exec("UPDATE ky_novel SET position=position & ~4 WHERE position & 4")
		for _, b := range books {
			db.Exec("UPDATE ky_novel SET position=position | 4 WHERE id=?", b.id)
			fmt.Printf("recommend id=%d %s / %s hits=%d\n", b.id, b.title, b.author, b.hits)
		}
		fmt.Printf("recommend-top done=%d\n", len(books))
	default:
		fmt.Fprintf(os.Stderr, "unknown command %s\nusage: chuxin-go [collect-txt808|collect-empire|collect-sudugu|sudugu-backfill|validate|qidian-rank|banner|disk-clean] ...\n", args[0])
		os.Exit(2)
	}
}

func sqlOpen(dsn string) (*sql.DB, error) {
	d, err := sql.Open("mysql", dsn)
	if err == nil {
		d.SetMaxOpenConns(20)
	}
	return d, err
}
func strconvAtoi(s string) (int, error) { return strconv.Atoi(s) }
