package main

// 80电子书 / 手机看书 / 全本同人 采集（collect_txt808.php / collect_empire.php 对齐）

import (
	"bytes"
	"html"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------- 80电子书 ----------
func collectTxt808(limitNew, maxPages int) {
	touchCollectRule("txt808")
	stateFile := chuxinDir + "/state_txt808.json"
	catMap := map[string]int{"xuanhuan": 18, "wuxia": 19, "dushi": 21, "junshi": 20, "wangyou": 34, "kehuan": 22, "qita": 35}
	newN, skip, errN, seen, pagesDone := 0, 0, 0, 0, 0
	for newN < limitNew && pagesDone < maxPages {
		var page int
		withStateLock(stateFile, func(st map[string]any) map[string]any {
			page = stateInt(st, "next_boy_page", 1)
			st["next_boy_page"] = page + 1
			return st
		})
		pagesDone++
		listURL := "https://www.txt808.cc/boy/"
		if page > 1 {
			listURL = "https://www.txt808.cc/boy/index_" + strconv.Itoa(page) + ".html"
		}
		htmlB, ok := fetchURL(listURL, "", "", 30, 200)
		if !ok {
			clog("list fetch fail %s", listURL)
			errN++
			time.Sleep(5 * time.Second)
			continue
		}
		re := regexp.MustCompile(`href="(/([a-z]+)/txt(\d+)\.html)"`)
		books := map[string]string{}
		var order []string
		for _, m := range re.FindAllStringSubmatch(string(htmlB), -1) {
			if _, ok := catMap[m[2]]; ok {
				if _, dup := books[m[1]]; !dup {
					order = append(order, m[1])
				}
				books[m[1]] = m[2]
			}
		}
		clog("page %d books=%d", page, len(books))
		for _, path := range order {
			if newN >= limitNew {
				break
			}
			catSlug := books[path]
			seen++
			reurl := "https://www.txt808.cc" + path
			if novelExists(reurl, "", "") {
				skip++
				continue
			}
			okBook := func() bool {
				detailB, ok := fetchURL(reurl, "", "", 30, 200)
				if !ok {
					errN++
					clog("ERR detail %s", reurl)
					time.Sleep(2 * time.Second)
					return false
				}
				detail := string(detailB)
				am := regexp.MustCompile(`小说作者：<a[^>]+title="([^"]+)"`).FindStringSubmatch(detail)
				if am == nil {
					am = regexp.MustCompile(`小说作者：\s*([^<\s]+)`).FindStringSubmatch(detail)
				}
				if am == nil {
					skip++
					clog("skip no author %s", reurl)
					return false
				}
				author := strings.TrimSpace(am[1])
				tm := regexp.MustCompile(`<title>([^<]+?)TXT下载`).FindStringSubmatch(detail)
				if tm == nil {
					skip++
					return false
				}
				title := strings.TrimSpace(decU(tm[1]))
				if regexp.MustCompile(`(言情|耽美|BL|同人)`).MatchString(detail) &&
					regexp.MustCompile(`小说分类：\s*(女生|耽美)`).MatchString(detail) {
					skip++
					return false
				}
				if novelExists("", title, author) {
					skip++
					clog("skip dup %s / %s", title, author)
					return false
				}
				serialize := 0
				if regexp.MustCompile(`小说状态：(<[^>]+>)?\s*完结`).MatchString(detail) {
					serialize = 1
				}
				intro := ""
				if im := regexp.MustCompile(`<meta name="description" content="([^"]+)"`).FindStringSubmatch(detail); im != nil {
					intro = cleanText(im[1], "")
					intro = regexp.MustCompile(`(?s)\s+[^\s，。！？]{2,30}(,|，)(奇书网|八零电子书|80电子书).*$`).ReplaceAllString(intro, "")
					intro = strings.TrimSpace(regexp.MustCompile(`[ \t]+`).ReplaceAllString(intro, " "))
				}
				if runeLen(intro) < 10 {
					if im := regexp.MustCompile(`(?s)<div class="cont">(.*?)</div>`).FindStringSubmatch(detail); im != nil {
						intro = cleanText(im[1], "")
					}
				}
				if introBad(intro) {
					intro = fixIntro(title, author, intro)
				}
				coverURL := ""
				if cm := regexp.MustCompile(`<img class="pics3" src="([^"]+)"`).FindStringSubmatch(detail); cm != nil {
					coverURL = cm[1]
				}
				dm := regexp.MustCompile(`href="(/down/txt[^"]+\.html)"`).FindStringSubmatch(detail)
				if dm == nil {
					skip++
					clog("skip no down %s", title)
					return false
				}
				downB, ok := fetchURL("https://www.txt808.cc"+dm[1], "", "", 30, 200)
				if !ok {
					errN++
					return false
				}
				xm := regexp.MustCompile(`href="(https://down\.txt8080\.cc/[^"]+\.txt)"`).FindStringSubmatch(string(downB))
				if xm == nil {
					xm = regexp.MustCompile(`href="(https://down\.8080txt\.com/[^"]+\.txt)"`).FindStringSubmatch(string(downB))
				}
				if xm == nil {
					skip++
					clog("skip no txt %s", title)
					return false
				}
				txtURL := html.UnescapeString(xm[1])
				if u, err := url.Parse(txtURL); err == nil {
					parts := strings.Split(u.Path, "/")
					for i, p := range parts {
						parts[i] = url.PathEscape(p)
					}
					txtURL = u.Scheme + "://" + u.Host + strings.Join(parts, "/")
				}
				raw, ok := fetchURL(txtURL, "", "", 60, 200)
				if !ok || len(raw) < 20000 {
					errN++
					clog("ERR txt small %s %d", title, len(raw))
					time.Sleep(2 * time.Second)
					return false
				}
				chapters := splitChapters(toUTF8(raw), "")
				if len(chapters) < 20 {
					skip++
					clog("skip chapters=%d %s", len(chapters), title)
					return false
				}
				dir, fn, pic := coverPathFor(reurl)
				gotPic := false
				if coverURL != "" {
					if img, ok := fetchURL(coverURL, "", "", 20, 200); ok && len(img) > 1000 {
						gotPic = saveCoverImage(img, dir, fn, true)
					}
				}
				if !gotPic {
					makeCover(filepath.Join(dir, fn), title, author, catMap[catSlug])
				}
				words := 0
				for _, c := range chapters {
					words += runeLen(c.Body)
				}
				if _, err := insertBook(catMap[catSlug], title, author, pic, intro, reurl, serialize, chapters, builtinCollectID("txt808")); err != nil {
					errN++
					clog("ERR %s %v", reurl, err)
					return false
				}
				newN++
				clog("NEW %s / %s chapters=%d words=%d cat=%s", title, author, len(chapters), words, catNameMap[catMap[catSlug]])
				return true
			}()
			_ = okBook
			sleepRand(8, 15)
		}
		time.Sleep(5 * time.Second)
	}
	var total int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel").Scan(&total)
	clog("DONE seen=%d new=%d skip=%d err=%d total=%d pages=%d", seen, newN, skip, errN, total, pagesDone)
}

// ---------- 手机看书 / 全本同人 ----------
type empireCfg struct {
	base, state, adwords string
	cats                 map[string]int
	catOrder             []string
}

func collectEmpire(source string, limitNew, maxPages int) {
	sources := map[string]empireCfg{
		"sjks": {base: "https://www.sjks88.com", state: chuxinDir + "/state_sjks.json",
			adwords:  "手机看书|sjks88|手机小说",
			catOrder: []string{"xuanhuan", "wuxia", "xiuzhen", "ds", "guanchang", "lishi", "Direct6", "Direct5", "kehuan", "wangyou", "Suspense", "chuanyue", "Direct2", "Direct3"},
			cats:     map[string]int{"xuanhuan": 18, "wuxia": 19, "xiuzhen": 19, "ds": 21, "guanchang": 21, "lishi": 20, "Direct6": 20, "Direct5": 20, "kehuan": 22, "wangyou": 34, "Suspense": 23, "chuanyue": 20, "Direct2": 18, "Direct3": 18}},
		"qbtr": {base: "https://www.qbtr.org", state: chuxinDir + "/state_qbtr.json",
			adwords: "全本同人|qbtr|精校全本", catOrder: []string{"changgui"}, cats: map[string]int{"changgui": 35}},
	}
	cfg, ok := sources[source]
	if !ok {
		clog("unknown source %s", source)
		os.Exit(1)
	}
	touchCollectRule(source)
	proxy := os.Getenv("CHUXIN_PROXY")
	newN, skip, errN, seen, pagesDone := 0, 0, 0, 0, 0
	for newN < limitNew && pagesDone < maxPages {
		var slug string
		var page int
		withStateLock(cfg.state, func(st map[string]any) map[string]any {
			idx := stateInt(st, "cat_idx", 0) % len(cfg.catOrder)
			slug = cfg.catOrder[idx]
			pages, _ := st["pages"].(map[string]any)
			if pages == nil {
				pages = map[string]any{}
			}
			page = stateInt(pages, slug, 1)
			pages[slug] = page + 1
			st["pages"] = pages
			st["cat_idx"] = idx + 1
			return st
		})
		pagesDone++
		listURL := cfg.base + "/" + slug + "/"
		if page > 1 {
			listURL += "index_" + strconv.Itoa(page) + ".html"
		}
		htmlB, ok := fetchURL(listURL, "", proxy, 30, 200)
		if !ok {
			clog("list fetch fail %s", listURL)
			errN++
			withStateLock(cfg.state, func(st map[string]any) map[string]any {
				pages, _ := st["pages"].(map[string]any)
				if pages != nil {
					pages[slug] = 1
					st["pages"] = pages
				}
				return st
			})
			continue
		}
		pageHTML := toUTF8(htmlB)
		idRe := regexp.MustCompile(`href="/` + regexp.QuoteMeta(slug) + `/(\d+)\.html"`)
		var ids []string
		seenID := map[string]bool{}
		for _, m := range idRe.FindAllStringSubmatch(pageHTML, -1) {
			if !seenID[m[1]] {
				seenID[m[1]] = true
				ids = append(ids, m[1])
			}
		}
		listMeta := map[string][2]string{}
		metaRe := regexp.MustCompile(`href="/` + regexp.QuoteMeta(slug) + `/(\d+)\.html"[^>]*>\s*<b>([^<]+)</b>\s*<div class="bookWriter"><span>作者[:：]([^<]+)</span>`)
		suffixRe := regexp.MustCompile(`\s*[(（](?:全本|完本|\d+\s*-\s*\d+)[)）]\s*$`)
		for _, m := range metaRe.FindAllStringSubmatch(pageHTML, -1) {
			listMeta[m[1]] = [2]string{suffixRe.ReplaceAllString(strings.TrimSpace(m[2]), ""), strings.TrimSpace(m[3])}
		}
		clog("%s %s page %d books=%d", source, slug, page, len(ids))
		for _, id := range ids {
			if newN >= limitNew {
				break
			}
			seen++
			reurl := cfg.base + "/" + slug + "/" + id + ".html"
			if novelExists(reurl, "", "") {
				skip++
				continue
			}
			if meta, ok := listMeta[id]; ok && novelExists("", meta[0], meta[1]) {
				skip++
				continue
			}
			func() {
				detailB, ok := fetchURL(reurl, listURL, proxy, 30, 200)
				if !ok {
					errN++
					clog("ERR detail %s", reurl)
					return
				}
				detail := toUTF8(detailB)
				title, author := "", ""
				if tm := regexp.MustCompile(`<h1[^>]*>\s*([^<\n]+)`).FindStringSubmatch(detail); tm != nil {
					title = strings.TrimSpace(tm[1])
				}
				if title == "" {
					if tm := regexp.MustCompile(`<title>([^<(（]+?)(?:全文阅读|\(|（|_)`).FindStringSubmatch(detail); tm != nil {
						title = strings.TrimSpace(tm[1])
					}
				}
				if am := regexp.MustCompile(`作者[:：]\s*(?:<[^>]+>)?\s*([^<\s]+)`).FindStringSubmatch(detail); am != nil {
					author = strings.TrimSpace(am[1])
				}
				title = suffixRe.ReplaceAllString(decU(title), "")
				author = decU(author)
				if title == "" || author == "" {
					skip++
					clog("skip no title/author %s", reurl)
					return
				}
				if regexp.MustCompile(`(言情|耽美|百合)`).MatchString(title) {
					skip++
					return
				}
				if novelExists("", title, author) {
					skip++
					clog("skip dup %s / %s", title, author)
					return
				}
				serialize := 0
				if regexp.MustCompile(`(完结|全本|完本)`).MatchString(detail) {
					serialize = 1
				}
				intro := ""
				if im := regexp.MustCompile(`(?s)<div class="desc">(.*?)</div>`).FindStringSubmatch(detail); im != nil {
					intro = cleanText(im[1], cfg.adwords)
				}
				if intro == "" {
					if im := regexp.MustCompile(`<meta name="description" content="([^"]+)"`).FindStringSubmatch(detail); im != nil {
						intro = cleanText(im[1], cfg.adwords)
					}
				}
				if introBad(intro) {
					intro = fixIntro(title, author, intro)
				}
				dm := regexp.MustCompile(`href="([^"]*(?:DownSys|/txt/)[^"]*\.html)"`).FindStringSubmatch(detail)
				if dm == nil {
					skip++
					clog("skip no down %s", title)
					return
				}
				downURL := dm[1]
				if !strings.HasPrefix(downURL, "http") {
					downURL = cfg.base + "/" + strings.TrimLeft(downURL, "/")
				}
				downB, ok := fetchURL(downURL, reurl, proxy, 30, 200)
				if !ok {
					errN++
					return
				}
				xm := regexp.MustCompile(`href="([^"]*doaction\.php\?enews=DownSoft[^"]+)"`).FindStringSubmatch(toUTF8(downB))
				if xm == nil {
					skip++
					clog("skip no txtlink %s", title)
					return
				}
				txtPath := html.UnescapeString(xm[1])
				if !strings.HasPrefix(txtPath, "http") {
					txtPath = regexp.MustCompile(`^[a-z]+(\.\./)`).ReplaceAllString(txtPath, "$1")
					if strings.HasPrefix(txtPath, "../") {
						txtPath = "/e/DownSys/" + txtPath[3:]
					}
				}
				txtURL := txtPath
				if !strings.HasPrefix(txtURL, "http") {
					txtURL = cfg.base + "/" + strings.TrimLeft(txtURL, "/")
				}
				raw, ok := fetchURL(txtURL, downURL, proxy, 60, 200)
				if !ok || len(raw) < 20000 {
					errN++
					clog("ERR txt small %s %d", title, len(raw))
					return
				}
				if bytes.HasPrefix(raw, []byte("PK")) {
					skip++
					clog("skip zip %s", title)
					return
				}
				chapters := splitChapters(toUTF8(raw), cfg.adwords)
				if len(chapters) < 20 {
					skip++
					clog("skip chapters=%d %s", len(chapters), title)
					return
				}
				dir, fn, pic := coverPathFor(reurl)
				if _, err := os.Stat(filepath.Join(dir, fn)); err != nil {
					got := false
					imgRe := regexp.MustCompile(`(?i)<img[^>]+src="([^"]+\.(?:jpg|jpeg|png|webp)[^"]*)"`)
					for _, im := range imgRe.FindAllStringSubmatch(detail, -1) {
						cu := im[1]
						if regexp.MustCompile(`(?i)(logo|banner|icon|avatar|qrcode|weixin|ads?\b)`).MatchString(cu) {
							continue
						}
						cu = html.UnescapeString(cu)
						if !strings.HasPrefix(cu, "http") {
							cu = cfg.base + "/" + strings.TrimLeft(cu, "/")
						}
						imgB, ok := fetchURL(cu, reurl, proxy, 20, 200)
						if ok && len(imgB) > 8000 {
							if im2, _, err := image.Decode(bytes.NewReader(imgB)); err == nil && im2.Bounds().Dx() >= 200 {
								got = saveCoverImage(imgB, dir, fn, false)
								if got {
									break
								}
							}
						}
					}
					if !got {
						makeCover(filepath.Join(dir, fn), title, author, cfg.cats[slug])
					}
				}
				words := 0
				for _, c := range chapters {
					words += runeLen(c.Body)
				}
				if _, err := insertBook(cfg.cats[slug], title, author, pic, intro, reurl, serialize, chapters, builtinCollectID(source)); err != nil {
					errN++
					clog("ERR %s %v", reurl, err)
					return
				}
				newN++
				clog("NEW [%s] %s / %s chapters=%d words=%d cat=%s", source, title, author, len(chapters), words, catNameMap[cfg.cats[slug]])
			}()
			sleepRand(8, 15)
		}
	}
	var total int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel").Scan(&total)
	clog("DONE source=%s seen=%d new=%d skip=%d err=%d total=%d pages=%d", source, seen, newN, skip, errN, total, pagesDone)
}
