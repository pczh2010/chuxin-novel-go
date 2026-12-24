package main

// 破万卷 / 八零电子书(txt80) 采集（2026-12-22 新增两源）
// 选源口径：男频分类、全本/完结、整本 TXT 下载；排除女生言情/耽美同人分类。
// 限速与既有源一致：fetchURL 每请求随机间隔 4-8 秒、每本再间隔 8-15 秒，
// cron 每小时每源最多 5 本；出口由 cron 的 CHUXIN_PROXY 分配（多出口分摊）。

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

type txtSiteCfg struct {
	name, base, state, adwords string
	cats                       map[string]int
	catOrder                   []string
	// 列表页书目链接：捕获组 1=相对路径 2=链接文字（含全本/章节范围标记）
	listRe *regexp.Regexp
	// 详情页下载页链接
	downPageRe *regexp.Regexp
	// 下载页直链 TXT
	txtRe *regexp.Regexp
}

func txtSiteSources() map[string]txtSiteCfg {
	return map[string]txtSiteCfg{
		// 破万卷 powanjuan.cc：玄幻/武侠修真/都市/科幻/游戏/悬疑/军事历史，
		// 不收同人分类；列表标题带 (全本) 才收，(1-N) 连载跳过。
		"powan": {
			name: "破万卷", base: "https://www.powanjuan.cc", state: chuxinDir + "/state_powan.json",
			adwords:  "破万卷|powanjuan",
			catOrder: []string{"wxxz", "wxxz2", "dsyq", "khjj", "yxjj", "ghxy", "jsls"},
			cats:     map[string]int{"wxxz": 18, "wxxz2": 19, "dsyq": 21, "khjj": 22, "yxjj": 34, "ghxy": 23, "jsls": 20},
			listRe:   regexp.MustCompile(`href="(/[a-z0-9]+/\d+\.html)"[^>]*>([^<]+)</a>`),
			downPageRe: regexp.MustCompile(`href="(/download/[^"]+\.html)"`),
			txtRe:      regexp.MustCompile(`href="([^"]*doaction\.php\?enews=DownSoft[^"]+)"`),
		},
		// 八零电子书 txt80.cc（与 80电子书 txt808 为不同站）：全集完结 TXT，
		// 不收女生言情/耽美同人/文学名著分类。
		"txt80": {
			name: "八零电子书", base: "https://www.txt80.cc", state: chuxinDir + "/state_txt80.json",
			adwords:  "八零电子书|txt80|TXT八零",
			catOrder: []string{"xuanhuan", "wuxia", "dushi", "junshi", "kehuan", "wangyou", "qita"},
			cats:     map[string]int{"xuanhuan": 18, "wuxia": 19, "dushi": 21, "junshi": 20, "kehuan": 22, "wangyou": 34, "qita": 35},
			listRe:   regexp.MustCompile(`href="(/[a-z]+/txt\d+\.html)"[^>]*>([^<]+)</a>`),
			downPageRe: regexp.MustCompile(`href="(/down/txt[^"]+\.html)"`),
			txtRe:      regexp.MustCompile(`href="\s*(https?://d\.txt80\.(?:la|com)/[^"]+\.txt)\s*"`),
		},
	}
}

var reFemaleSkip = regexp.MustCompile(`(言情|耽美|百合|女频|总裁夫人|闪婚|萌宝|重生之嫡女|庶女|王妃|皇后|宫斗|宅斗)`)
var reTitleSuffix = regexp.MustCompile(`\s*[(（](?:全本|完本|全集|完结|\d+\s*-\s*\d+)[)）]\s*$`)

func collectTxtSite(source string, limitNew, maxPages int) {
	cfg, ok := txtSiteSources()[source]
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
			clog("[%s] list fetch fail %s", source, listURL)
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
		type item struct{ path, label string }
		var items []item
		seenPath := map[string]bool{}
		for _, m := range cfg.listRe.FindAllStringSubmatch(pageHTML, -1) {
			if !strings.HasPrefix(m[1], "/"+slug+"/") || seenPath[m[1]] {
				continue
			}
			seenPath[m[1]] = true
			items = append(items, item{m[1], strings.TrimSpace(html.UnescapeString(m[2]))})
		}
		clog("[%s] %s page %d books=%d", source, slug, page, len(items))
		for _, it := range items {
			if newN >= limitNew {
				break
			}
			// 破万卷只收全本：列表标记 (1-N) 为连载/未完，跳过不抓详情
			if source == "powan" && !strings.Contains(it.label, "全本") && !strings.Contains(it.label, "完本") {
				skip++
				continue
			}
			seen++
			reurl := cfg.base + it.path
			if novelExists(reurl, "", "") {
				skip++
				continue
			}
			func() {
				detailB, ok := fetchURL(reurl, listURL, proxy, 30, 200)
				if !ok {
					errN++
					clog("[%s] ERR detail %s", source, reurl)
					return
				}
				detail := toUTF8(detailB)
				title, author := parseTxtSiteMeta(source, detail, it.label)
				if title == "" || author == "" {
					skip++
					clog("[%s] skip no title/author %s", source, reurl)
					return
				}
				if reFemaleSkip.MatchString(title) {
					skip++
					clog("[%s] skip female %s", source, title)
					return
				}
				if novelExists("", title, author) {
					skip++
					clog("[%s] skip dup %s / %s", source, title, author)
					return
				}
				// 只收完结/全本
				if source == "txt80" && !regexp.MustCompile(`小说状态：\s*(<[^>]+>)?\s*(完结|已完结)`).MatchString(detail) {
					skip++
					clog("[%s] skip not complete %s", source, title)
					return
				}
				intro := parseTxtSiteIntro(source, detail, cfg.adwords)
				if introBad(intro) {
					intro = fixIntro(title, author, intro)
				}
				dm := cfg.downPageRe.FindStringSubmatch(detail)
				if dm == nil {
					skip++
					clog("[%s] skip no downpage %s", source, title)
					return
				}
				downURL := cfg.base + dm[1]
				downB, ok := fetchURL(downURL, reurl, proxy, 30, 200)
				if !ok {
					errN++
					return
				}
				xm := cfg.txtRe.FindStringSubmatch(toUTF8(downB))
				if xm == nil {
					skip++
					clog("[%s] skip no txtlink %s", source, title)
					return
				}
				txtURL := strings.TrimSpace(html.UnescapeString(xm[1]))
				txtURL = strings.ReplaceAll(strings.ReplaceAll(txtURL, "\r", ""), "\n", "")
				if !strings.HasPrefix(txtURL, "http") {
					// 破万卷 ../e/DownSys/doaction.php?... 相对下载页
					txtURL = cfg.base + "/e/DownSys/" + strings.TrimPrefix(txtURL, "../e/DownSys/")
					txtURL = strings.Replace(txtURL, "/e/DownSys/../e/DownSys/", "/e/DownSys/", 1)
				}
				if u, err := url.Parse(txtURL); err == nil {
					parts := strings.Split(u.Path, "/")
					for i, p := range parts {
						parts[i] = url.PathEscape(p)
					}
					txtURL = u.Scheme + "://" + u.Host + strings.Join(parts, "/")
					if u.RawQuery != "" {
						txtURL += "?" + u.RawQuery
					}
				}
				raw, ok := fetchURL(txtURL, downURL, proxy, 90, 200)
				if !ok || len(raw) < 50000 {
					errN++
					clog("[%s] ERR txt small %s %d", source, title, len(raw))
					return
				}
				if bytes.HasPrefix(raw, []byte("PK")) {
					skip++
					clog("[%s] skip zip %s", source, title)
					return
				}
				chapters := splitChapters(toUTF8(raw), cfg.adwords)
				words := 0
				for _, c := range chapters {
					words += runeLen(c.Body)
				}
				// 质量门槛：章节与字数双验，防残本/空壳入库
				if len(chapters) < 30 || words < 100000 {
					skip++
					clog("[%s] skip chapters=%d words=%d %s", source, len(chapters), words, title)
					return
				}
				dir, fn, pic := coverPathFor(reurl)
				if _, err := os.Stat(filepath.Join(dir, fn)); err != nil {
					got := false
					imgRe := regexp.MustCompile(`(?i)<img[^>]+src="([^"]+\.(?:jpg|jpeg|png|webp)[^"]*)"`)
					for _, im := range imgRe.FindAllStringSubmatch(detail, -1) {
						cu := html.UnescapeString(im[1])
						if regexp.MustCompile(`(?i)(logo|banner|icon|avatar|qrcode|weixin|ShowKey)`).MatchString(cu) {
							continue
						}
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
				if _, err := insertBook(cfg.cats[slug], title, author, pic, intro, reurl, 1, chapters, builtinCollectID(source)); err != nil {
					errN++
					clog("[%s] ERR %s %v", source, reurl, err)
					return
				}
				newN++
				clog("NEW [%s] %s / %s chapters=%d words=%d cat=%s", source, title, author, len(chapters), words, catNameMap[cfg.cats[slug]])
			}()
			sleepRand(8, 15)
		}
		time.Sleep(3 * time.Second)
	}
	var total int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel").Scan(&total)
	clog("DONE source=%s seen=%d new=%d skip=%d err=%d total=%d pages=%d", source, seen, newN, skip, errN, total, pagesDone)
}

func parseTxtSiteMeta(source, detail, label string) (title, author string) {
	if source == "powan" {
		if tm := regexp.MustCompile(`<title>([^<]+?)全文阅读`).FindStringSubmatch(detail); tm != nil {
			title = strings.TrimSpace(tm[1])
		}
		if am := regexp.MustCompile(`作者：\s*(?:<[^>]+>)?\s*([^<\s]+)`).FindStringSubmatch(detail); am != nil {
			author = strings.TrimSpace(am[1])
		}
	} else {
		if tm := regexp.MustCompile(`《([^》]+)》小说全本TXT下载`).FindStringSubmatch(detail); tm != nil {
			title = strings.TrimSpace(tm[1])
		}
		if title == "" {
			if tm := regexp.MustCompile(`<title>([^<]+?)TXT下载`).FindStringSubmatch(detail); tm != nil {
				title = strings.TrimSpace(tm[1])
			}
		}
		if am := regexp.MustCompile(`小说作者：\s*(?:<[^>]+>)?\s*([^<\s]+)`).FindStringSubmatch(detail); am != nil {
			author = strings.TrimSpace(am[1])
		}
	}
	if title == "" && label != "" {
		title = strings.Trim(label, "《》")
		title = strings.TrimSuffix(title, "TXT下载")
	}
	title = reTitleSuffix.ReplaceAllString(decU(strings.TrimSpace(title)), "")
	author = decU(strings.TrimSpace(author))
	return
}

func parseTxtSiteIntro(source, detail, adwords string) string {
	intro := ""
	if source == "powan" {
		if im := regexp.MustCompile(`(?s)时间：[^<]+</[^>]+>(.*?)在线阅读`).FindStringSubmatch(detail); im != nil {
			intro = cleanText(im[1], adwords)
		}
		if intro == "" {
			if im := regexp.MustCompile(`(?s)内容简介：(.*?)</div>`).FindStringSubmatch(detail); im != nil {
				intro = cleanText(im[1], adwords)
			}
		}
	} else {
		if im := regexp.MustCompile(`(?s)内容简介\s*</[^>]+>(.*?)声明：`).FindStringSubmatch(detail); im != nil {
			intro = cleanText(im[1], adwords)
		}
		if intro == "" {
			if im := regexp.MustCompile(`(?s)内容简介：(.*?)声明：`).FindStringSubmatch(detail); im != nil {
				intro = cleanText(im[1], adwords)
			}
		}
	}
	if runeLen(intro) < 20 {
		if im := regexp.MustCompile(`<meta name="description" content="([^"]+)"`).FindStringSubmatch(detail); im != nil {
			if m := cleanText(im[1], adwords); runeLen(m) > runeLen(intro) {
				intro = m
			}
		}
	}
	intro = regexp.MustCompile(`(?s)\s*PS：.*$`).ReplaceAllString(intro, "")
	return strings.TrimSpace(intro)
}
