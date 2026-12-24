package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func adminJSONData(w http.ResponseWriter, code int, msg, url string, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{"code": code, "msg": msg, "url": url, "data": data})
}

// ---------- chapters ----------
func chapterRows(novelID int64) (int64, []Row, []Chapter) {
	var rowID int64
	db.QueryRow("SELECT id FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&rowID)
	chs := chapters(int(novelID), 0)
	// chapters() caches by update_time; force fresh by clearing
	chapMu.Lock()
	delete(chapCach, int(novelID))
	chapMu.Unlock()
	chs = chapters(int(novelID), 0)
	var list []Row
	for _, c := range chs {
		list = append(list, Row{"key": c.Key, "title": c.Title, "word": c.Word, "update_time": c.UpdateTime, "path": c.Path, "auto": c.Auto})
	}
	return rowID, list, chs
}

func saveChapters(novelID int64, chs []Chapter) error {
	// ordered JSON like original
	var b strings.Builder
	b.WriteString("{")
	for i, c := range chs {
		if i > 0 {
			b.WriteString(",")
		}
		kb, _ := json.Marshal(c.Key)
		vb, _ := json.Marshal(map[string]interface{}{
			"title": c.Title, "intro": "", "update_time": c.UpdateTime,
			"issued": 1, "word": c.Word, "reurl": "", "auto": c.Auto, "path": c.Path,
		})
		b.Write(kb)
		b.WriteString(":")
		b.Write(vb)
	}
	b.WriteString("}")
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write([]byte(b.String()))
	zw.Close()
	enc := base64.StdEncoding.EncodeToString(buf.Bytes())
	updated := ""
	if len(chs) > 0 {
		last := chs[len(chs)-1]
		ub, _ := json.Marshal(map[string]interface{}{"id": last.Key, "title": last.Title, "update_time": last.UpdateTime, "count": len(chs)})
		updated = string(ub)
	}
	var rowID int64
	db.QueryRow("SELECT id FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&rowID)
	if rowID > 0 {
		_, err := db.Exec("UPDATE ky_novel_chapter SET chapter=?,updated=? WHERE id=?", enc, updated, rowID)
		if err != nil {
			return err
		}
	} else {
		_, err := db.Exec("INSERT INTO ky_novel_chapter(novel_id,chapter,status,updated) VALUES(?,?,1,?)", novelID, enc, updated)
		if err != nil {
			return err
		}
	}
	db.Exec("UPDATE ky_novel SET update_time=? WHERE id=?", timeNow(), novelID)
	chapMu.Lock()
	delete(chapCach, int(novelID))
	chapMu.Unlock()
	return nil
}

func chapterContent(c Chapter) string {
	p := filepath.Join(siteDir, "runtime", "txt", c.Path)
	raw, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	if dec, err := decodeZlibB64(string(raw)); err == nil {
		return string(dec)
	}
	return string(raw)
}
func writeChapterContent(novelID int64, key, content string) string {
	content = stripSpacePlaceholders(content)
	dir := filepath.Join(siteDir, "runtime", "txt", strconv.FormatInt(novelID, 10))
	os.MkdirAll(dir, 0755)
	rel := fmt.Sprintf("%d/%s.txt", novelID, key)
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write([]byte(content))
	zw.Close()
	os.WriteFile(filepath.Join(siteDir, "runtime", "txt", rel),
		[]byte(base64.StdEncoding.EncodeToString(buf.Bytes())), 0644)
	return rel
}

func adminChapter(w http.ResponseWriter, r *http.Request, action string) {
	data := thinkData(r)
	novelID := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "index":
		rowID, list, _ := chapterRows(novelID)
		// template ranges list with $key = chapter key: use map? Go range
		// over slice gives index; original key is chapter key. Provide
		// ordered map via list of rows and patch: key field used in view
		// as $key, so build map with numeric-string keys won't preserve
		// order. Instead list rows carry key and view was adjusted.
		data["list"] = list
		data["id"] = rowID
		data["novel_id"] = novelID
		data["meta_title"] = "章节列表"
		renderOrig(w, "novel_chapter/index", data)
	case "chapter":
		key := r.URL.Query().Get("key")
		_, _, chs := chapterRows(novelID)
		// id param may be chapter row id; resolve novel from it if needed
		if len(chs) == 0 {
			var nid int64
			db.QueryRow("SELECT novel_id FROM ky_novel_chapter WHERE id=?", novelID).Scan(&nid)
			if nid > 0 {
				novelID = nid
				_, _, chs = chapterRows(novelID)
			}
		}
		for _, c := range chs {
			if c.Key == key {
				adminJSONData(w, 1, "章节获取成功！", "", map[string]interface{}{
					"key": c.Key, "title": c.Title, "content": chapterContent(c), "intro": "",
				})
				return
			}
		}
		adminError(w, "章节不存在")
	case "edit":
		r.ParseForm()
		nid := int64(atoi(r.FormValue("novel_id")))
		if nid == 0 {
			nid = novelID
		}
		key := r.FormValue("key")
		title := r.FormValue("title")
		content := r.FormValue("content")
		_, _, chs := chapterRows(nid)
		word := utf8.RuneCountInString(stripTags(content))
		if key == "" {
			key = fmt.Sprintf("%x", time.Now().UnixNano())
			rel := writeChapterContent(nid, key, content)
			chs = append(chs, Chapter{Key: key, Title: title, Path: rel, UpdateTime: timeNow(), Word: word, Auto: 0})
			saveChapters(nid, chs)
			adminJSONData(w, 1, "章节添加成功！", "", map[string]interface{}{"id": nid, "key": key})
			return
		}
		for i, c := range chs {
			if c.Key == key {
				rel := writeChapterContent(nid, key, content)
				chs[i].Title = title
				chs[i].Path = rel
				chs[i].Word = word
				chs[i].Auto = 0
				chs[i].UpdateTime = timeNow()
			}
		}
		saveChapters(nid, chs)
		if r.FormValue("issued") == "1" {
			adminJSONData(w, 1, "章节发布成功！", "", map[string]interface{}{"issued": 1})
		} else {
			adminJSONData(w, 1, "章节保存成功！", "", map[string]interface{}{"id": nid, "key": key})
		}
	case "del":
		r.ParseForm()
		nid := novelID
		var rowNovel int64
		db.QueryRow("SELECT novel_id FROM ky_novel_chapter WHERE id=?", nid).Scan(&rowNovel)
		if rowNovel > 0 {
			nid = rowNovel
		}
		keys := map[string]bool{}
		for _, v := range r.Form["key[]"] {
			keys[v] = true
		}
		if k := r.URL.Query().Get("key"); k != "" {
			keys[k] = true
		}
		if len(keys) == 0 {
			adminError(w, "请选择要操作的数据!")
			return
		}
		_, _, chs := chapterRows(nid)
		var kept []Chapter
		for _, c := range chs {
			if !keys[c.Key] {
				kept = append(kept, c)
			}
		}
		saveChapters(nid, kept)
		adminSuccess(w, "删除成功", "")
	case "import":
		if r.Method == http.MethodPost {
			r.ParseMultipartForm(64 << 20)
			nid := int64(atoi(r.FormValue("novel_id")))
			if nid == 0 {
				nid = int64(atoi(r.URL.Query().Get("novel_id")))
			}
			sep := r.FormValue("split")
			if sep == "" {
				sep = r.FormValue("separator")
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				adminError(w, "请上传TXT文件")
				return
			}
			defer file.Close()
			raw, _ := io.ReadAll(file)
			text := string(raw)
			var parts []bookChapter
			if sep != "" {
				for _, seg := range strings.Split(text, sep) {
					seg = strings.TrimSpace(seg)
					if seg == "" {
						continue
					}
					lines := strings.SplitN(seg, "\n", 2)
					title := strings.TrimSpace(lines[0])
					body := seg
					if len(lines) > 1 {
						body = lines[1]
					}
					parts = append(parts, bookChapter{Title: title, Body: body})
				}
			} else {
				parts = sdgParseTxt(raw)
			}
			if r.FormValue("test") == "1" && len(parts) > 0 {
				adminJSONData(w, 1, "章节测试！", "", map[string]interface{}{
					"title": parts[0].Title, "content": parts[0].Body,
				})
				return
			}
			_, _, chs := chapterRows(nid)
			for _, p := range parts {
				key := fmt.Sprintf("%x", time.Now().UnixNano())
				time.Sleep(time.Microsecond)
				rel := writeChapterContent(nid, key, p.Body)
				chs = append(chs, Chapter{Key: key, Title: p.Title, Path: rel,
					UpdateTime: timeNow(), Word: utf8.RuneCountInString(p.Body), Auto: 0})
			}
			saveChapters(nid, chs)
			adminSuccess(w, "章节导入成功！", "")
			return
		}
		data["meta_title"] = "章节导入"
		renderOrig(w, "novel_chapter/import", data)
	default:
		http.NotFound(w, r)
	}
}

// ---------- collect ----------
func collectFieldData() Row {
	cats := categoryTree(0, false)
	catMap := map[string]interface{}{}
	for _, c := range cats {
		catMap[strconv.FormatInt(toInt(c["id"]), 10)] = c["title"]
	}
	return Row{
		"field": Row{
			"novel": map[string]string{"category": "栏目", "title": "名称", "author": "作者",
				"serialize": "连载", "pic": "图片", "content": "介绍", "tag": "标签",
				"chapter_title": "章节名称", "chapter_content": "章节内容"},
			"news": map[string]string{"category": "栏目", "title": "名称", "pic": "图片", "content": "内容"},
		},
		"category": catMap,
	}
}

func adminCollectAction(w http.ResponseWriter, r *http.Request, action string, data Row) {
	id := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "terms":
		if r.Method == http.MethodPost {
			adminSuccess(w, "同意", "/admin/collect/index.html")
			return
		}
		data["meta_title"] = "免责声明"
		renderOrig(w, "collect/terms", data)
	case "source", "relation", "field_category", "field_replace":
		data["index"] = r.URL.Query().Get("index")
		data["reindex"] = ""
		if parts := strings.Split(r.URL.Query().Get("index"), ","); len(parts) > 1 {
			data["index"] = parts[0]
			data["reindex"] = parts[1]
		}
		data["meta_title"] = map[string]string{
			"source": "添加列表采集", "relation": "添加关联采集",
			"field_category": "栏目转换", "field_replace": "内容替换"}[action]
		data["category"] = categoryTree(0, false)
		renderOrig(w, "collect/"+action, data)
	case "del_data":
		if id == 0 {
			adminError(w, "请选择要操作的数据!")
			return
		}
		rows := queryRows("SELECT novel_id FROM ky_novel_chapter WHERE collect_id=?", id)
		for _, row := range rows {
			nid := toInt(row["novel_id"])
			db.Exec("DELETE FROM ky_novel WHERE id=?", nid)
			db.Exec("DELETE FROM ky_novel_chapter WHERE novel_id=?", nid)
			db.Exec("DELETE FROM ky_bookshelf WHERE novel_id=?", nid)
		}
		adminSuccess(w, "删除数据成功", "")
	case "test":
		if r.Method == http.MethodPost {
			r.ParseForm()
			adminCollectTest(w, r)
			return
		}
		data["meta_title"] = "规则测试"
		renderOrig(w, "collect/test", data)
	case "alone":
		if r.Method == http.MethodPost {
			r.ParseForm()
			ruleID := atoi(r.FormValue("id"))
			rawurl := r.FormValue("url")
			if bc := builtinByRuleID(int64(ruleID)); bc != nil {
				adminJSONData(w, 1, "该源为整站批量采集，不支持单本地址采集，请在采集规则列表点「采集」", "",
					map[string]interface{}{"url": rawurl, "title": bc.title, "status": "error"})
				return
			}
			ci, err := loadGatherInfo(ruleID)
			if err != nil {
				adminError(w, "采集规则不存在")
				return
			}
			gb := fieldContent(ci, rawurl)
			if gb == nil || gb.Title == "" {
				adminJSONData(w, 1, "采集失败", "", map[string]interface{}{
					"url": rawurl, "title": "", "status": "error"})
				return
			}
			severData(ci, gb)
			adminJSONData(w, 1, "采集成功", "", map[string]interface{}{
				"url": rawurl, "title": gb.Title, "status": "ok"})
			return
		}
		data["id"] = id
		data["meta_title"] = "单本采集"
		renderOrig(w, "collect/alone", data)
	case "collect":
		data["meta_title"] = "采集进度"
		renderOrig(w, "collect/collect", data)
	case "collect_continuation":
		adminJSONData(w, 1, "继续采集", fmt.Sprintf("/admin/collect/collect.html?id=%d", id),
			map[string]interface{}{"url": fmt.Sprintf("/admin/collect/collect.html?id=%d", id)})
	case "collect_thread":
		// 写死采集器（破万卷/八零电子书/80电子书/手机看书/全本同人）分发到各自采集器，
		// 不走通用规则引擎；速读谷 id1=完结/id2=最新分发 collectSudugu；
		// 其余规则走原通用引擎 collectByRule。
		if bc := builtinByRuleID(id); bc != nil {
			runBuiltinCollector(bc)
			adminJSONData(w, 1, "采集完成！", "", map[string]interface{}{"state": "finish"})
			return
		}
		if id == 1 || id == 2 {
			mode := "zuixin"
			if id == 1 {
				mode = "wanjie"
			}
			go collectSudugu(mode, 5)
			adminJSONData(w, 1, "采集完成！", "", map[string]interface{}{"state": "finish"})
			return
		}
		ci, err := loadGatherInfo(int(id))
		if err != nil {
			adminJSONData(w, 1, "采集完成！", "", map[string]interface{}{"state": "finish"})
			return
		}
		_ = ci
		go func(ruleID int64) {
			collectByRule(int(ruleID))
		}(id)
		adminJSONData(w, 1, "采集完成！", "", map[string]interface{}{"state": "finish"})
	default:
		http.NotFound(w, r)
	}
}

func collectByRule(ruleID int) {
	ci, err := loadGatherInfo(ruleID)
	if err != nil {
		return
	}
	db.Exec("UPDATE ky_collect SET collect_time=? WHERE id=?", timeNow(), ruleID)
	// source_url may contain list urls separated by newline
	var src string
	db.QueryRow("SELECT source_url FROM ky_collect WHERE id=?", ruleID).Scan(&src)
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var urls []string
		json.Unmarshal([]byte(line), &urls)
		if len(urls) == 0 {
			urls = []string{line}
		}
		for _, u := range urls {
			if gb := fieldContent(ci, u); gb != nil && gb.Title != "" {
				severData(ci, gb)
			}
		}
	}
}

func adminCollectTest(w http.ResponseWriter, r *http.Request) {
	// test page posts rule fields + url; fetch and extract title field
	rawurl := r.FormValue("url")
	if rawurl == "" {
		rawurl = r.FormValue("test_url")
	}
	ruleID := atoi(r.FormValue("id"))
	if bc := builtinByRuleID(int64(ruleID)); bc != nil {
		adminError(w, "该源为内置整站采集器（"+bc.title+"），无通用规则可测试，请在采集规则列表点「采集」")
		return
	}
	if ruleID > 0 {
		if ci, err := loadGatherInfo(ruleID); err == nil {
			gb := fieldContent(ci, rawurl)
			if gb != nil {
				adminJSONData(w, 1, "测试成功", "", map[string]interface{}{
					"title": gb.Title, "author": gb.Author, "chapter_count": len(gb.Chapters)})
				return
			}
		}
	}
	adminError(w, "测试失败，未提取到内容")
}

// ---------- database ----------
func backupDir() string {
	p := configVal("data_backup_path")
	p = strings.TrimPrefix(p, "./")
	if p == "" {
		p = "public/database/"
	}
	dir := filepath.Join(siteDir, p)
	os.MkdirAll(dir, 0755)
	return dir
}

func adminDatabase(w http.ResponseWriter, r *http.Request, action string) {
	data := thinkData(r)
	switch action {
	case "index":
		typ := r.URL.Query().Get("type")
		if typ == "import" {
			data["meta_title"] = "还原数据"
			var list []Row
			entries, _ := os.ReadDir(backupDir())
			seen := map[string]bool{}
			for _, e := range entries {
				name := e.Name()
				if !strings.HasSuffix(name, ".sql.gz") && !strings.HasSuffix(name, ".sql") {
					continue
				}
				// group by timestamp prefix like original
				key := name
				if m := regexp.MustCompile(`^(\d{8}-\d{6})`).FindString(name); m != "" {
					key = m
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				info, _ := e.Info()
				list = append(list, Row{"filename": name, "time": key,
					"size": info.Size(), "create_time": info.ModTime().Unix()})
			}
			sort.Slice(list, func(i, j int) bool { return toStr(list[i]["filename"]) > toStr(list[j]["filename"]) })
			data["list"] = list
			renderOrig(w, "database/import", data)
			return
		}
		data["meta_title"] = "备份数据"
		data["list"] = queryRows("SELECT table_name AS name, table_rows AS `rows`, data_length, create_time FROM information_schema.tables WHERE table_schema=DATABASE() ORDER BY table_name")
		renderOrig(w, "database/export", data)
	case "optimize", "repair":
		r.ParseForm()
		tables := r.Form["tables[]"]
		if len(tables) == 0 {
			tables = r.Form["tables"]
		}
		if len(tables) == 0 {
			adminError(w, "请指定要操作的表！")
			return
		}
		verb := "OPTIMIZE"
		if action == "repair" {
			verb = "REPAIR"
		}
		for _, t := range tables {
			if regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(t) {
				db.Exec(verb + " TABLE `" + t + "`")
			}
		}
		adminSuccess(w, "数据表"+map[string]string{"optimize": "优化", "repair": "修复"}[action]+"完成！", "")
	case "export":
		r.ParseForm()
		tables := r.Form["tables[]"]
		if len(tables) == 0 {
			tables = r.Form["tables"]
		}
		if len(tables) == 0 {
			adminError(w, "请指定要备份的表！")
			return
		}
		stamp := time.Now().In(loc).Format("20060102-150405")
		fname := stamp + "-1.sql.gz"
		f, err := os.Create(filepath.Join(backupDir(), fname))
		if err != nil {
			adminError(w, "备份目录不存在或不可写，请检查后重试！")
			return
		}
		gz := gzip.NewWriter(f)
		for _, t := range tables {
			if !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(t) {
				continue
			}
			var createSQL string
			var tbl string
			db.QueryRow("SHOW CREATE TABLE `"+t+"`").Scan(&tbl, &createSQL)
			fmt.Fprintf(gz, "DROP TABLE IF EXISTS `%s`;\n%s;\n", t, createSQL)
			rows := queryRows("SELECT * FROM `" + t + "`")
			for _, row := range rows {
				cols := make([]string, 0, len(row))
				for k := range row {
					cols = append(cols, k)
				}
				sort.Strings(cols)
				vals := make([]string, len(cols))
				for i, c := range cols {
					v := row[c]
					if v == nil {
						vals[i] = "NULL"
					} else if n, ok := v.(int64); ok {
						vals[i] = strconv.FormatInt(n, 10)
					} else {
						vals[i] = "'" + strings.ReplaceAll(strings.ReplaceAll(toStr(v), "\\", "\\\\"), "'", "\\'") + "'"
					}
				}
				fmt.Fprintf(gz, "INSERT INTO `%s`(`%s`) VALUES(%s);\n", t, strings.Join(cols, "`,`"), strings.Join(vals, ","))
			}
		}
		gz.Close()
		f.Close()
		adminJSONData(w, 1, "备份完成！", "", map[string]interface{}{"tab": map[string]interface{}{"id": stamp}})
	case "import":
		// restore selected backup file (admin only, original function)
		name := filepath.Base(r.URL.Query().Get("time"))
		if name == "" || name == "." {
			r.ParseForm()
			name = filepath.Base(r.FormValue("time"))
		}
		path := filepath.Join(backupDir(), name)
		if _, err := os.Stat(path); err != nil {
			// try prefix match
			entries, _ := os.ReadDir(backupDir())
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), name) {
					path = filepath.Join(backupDir(), e.Name())
					break
				}
			}
		}
		f, err := os.Open(path)
		if err != nil {
			adminError(w, "备份文件可能已经损坏，请检查！")
			return
		}
		defer f.Close()
		var reader io.Reader = f
		if strings.HasSuffix(path, ".gz") {
			gz, err := gzip.NewReader(f)
			if err != nil {
				adminError(w, "备份文件可能已经损坏，请检查！")
				return
			}
			reader = gz
		}
		raw, _ := io.ReadAll(reader)
		for _, stmt := range strings.Split(string(raw), ";\n") {
			stmt = strings.TrimSpace(stmt)
			if stmt != "" {
				db.Exec(stmt)
			}
		}
		adminSuccess(w, "还原完成！", "")
	case "del":
		name := filepath.Base(r.URL.Query().Get("time"))
		entries, _ := os.ReadDir(backupDir())
		deleted := false
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), name) && name != "" {
				os.Remove(filepath.Join(backupDir(), e.Name()))
				deleted = true
			}
		}
		if deleted {
			adminSuccess(w, "备份文件删除成功！", "")
		} else {
			adminError(w, "参数错误！")
		}
	default:
		http.NotFound(w, r)
	}
}

// ---------- tool ----------
func adminTool(w http.ResponseWriter, r *http.Request, action string) {
	data := thinkData(r)
	switch action {
	case "datadel":
		if typ := r.URL.Query().Get("type"); typ != "" && r.URL.Query().Get("confirm") == "1" {
			switch typ {
			case "novel":
				db.Exec("DELETE FROM ky_novel")
				db.Exec("DELETE FROM ky_novel_chapter")
				db.Exec("DELETE FROM ky_bookshelf")
			case "news":
				db.Exec("DELETE FROM ky_news")
			case "user":
				db.Exec("DELETE FROM ky_user")
			}
			adminSuccess(w, "清空成功！", "")
			return
		}
		data["meta_title"] = "数据清除"
		renderOrig(w, "tool/datadel", data)
	case "datato":
		if r.Method == http.MethodPost {
			data["meta_title"] = "数据转换"
			renderOrig(w, "tool/datato_progress", data)
			return
		}
		data["meta_title"] = "数据转换"
		renderOrig(w, "tool/datato", data)
	case "data_to_progress":
		// chapters already stored as files in Go version; nothing to convert
		adminJSONData(w, 1, "转换完成", "", map[string]interface{}{"complete": true, "chapter_count": 0, "page": 1})
	case "duplication":
		if typ := r.URL.Query().Get("type"); typ != "" {
			data["meta_title"] = "数据去重"
			data["url"] = "/admin/tool/duplication_progress.html?type=" + typ
			renderOrig(w, "tool/progress", data)
			return
		}
		data["meta_title"] = "数据去重"
		renderOrig(w, "tool/duplication", data)
	case "duplication_progress":
		typ := r.URL.Query().Get("type")
		if typ == "news" {
			db.Exec("DELETE n1 FROM ky_news n1 JOIN ky_news n2 ON n1.title=n2.title AND n1.id>n2.id")
		} else {
			db.Exec("DELETE n1 FROM ky_novel n1 JOIN ky_novel n2 ON n1.title=n2.title AND n1.author=n2.author AND n1.id>n2.id")
		}
		adminJSONData(w, 1, "转换完成", "", map[string]interface{}{"complete": true, "count": 1, "page": 1})
	case "sitemap":
		if r.Method == http.MethodPost {
			data["meta_title"] = "sitemap生成"
			renderOrig(w, "tool/sitemap_progress", data)
			return
		}
		data["meta_title"] = "sitemap生成"
		renderOrig(w, "tool/sitemap", data)
	case "sitemap_progress":
		pageNum := atoi(r.URL.Query().Get("page_num"))
		if pageNum <= 0 {
			pageNum = 500
		}
		if pageNum > 50000 {
			pageNum = 50000
		}
		typ := r.URL.Query().Get("type")
		rows := queryRows("SELECT id FROM ky_novel WHERE status=1 ORDER BY id ASC LIMIT ?", pageNum)
		host := "https://" + r.Host
		fname := "sitemap.xml"
		if typ == "txt" {
			fname = "sitemap.txt"
		}
		var b strings.Builder
		if typ == "txt" {
			b.WriteString(host + "/\n")
			for _, row := range rows {
				fmt.Fprintf(&b, "%s/novel/%d.html\n", host, toInt(row["id"]))
			}
		} else {
			b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
			fmt.Fprintf(&b, "<url><loc>%s/</loc></url>", host)
			for _, row := range rows {
				fmt.Fprintf(&b, "<url><loc>%s/novel/%d.html</loc></url>", host, toInt(row["id"]))
			}
			b.WriteString("</urlset>")
		}
		os.WriteFile(filepath.Join(siteDir, fname), []byte(b.String()), 0644)
		adminJSONData(w, 1, "生成完成", "", map[string]interface{}{
			"complete": true, "page_count": 1, "page": 1, "filename": "/" + fname})
	case "sqlexecute":
		if r.Method == http.MethodPost {
			r.ParseForm()
			sqlText := strings.ReplaceAll(r.FormValue("sql"), "{pre}", "ky_")
			if strings.TrimSpace(sqlText) == "" {
				adminError(w, "请输入sql语句")
				return
			}
			if _, err := db.Exec(sqlText); err != nil {
				// SELECT via Query
				if rows, qerr := db.Query(sqlText); qerr == nil {
					rows.Close()
				} else {
					adminError(w, err.Error())
					return
				}
			}
			adminSuccess(w, "执行完成", "")
			return
		}
		data["meta_title"] = "SQL语句执行"
		renderOrig(w, "tool/sqlexecute", data)
	default:
		http.NotFound(w, r)
	}
}

// ---------- template ----------
func templateDir() string { return filepath.Join(siteDir, "template", "home") }

func adminTemplateAdd(w http.ResponseWriter, r *http.Request, data Row) {
	data["meta_title"] = "模版添加"
	renderOrig(w, "template/add", data)
}
func adminTemplateDel(w http.ResponseWriter, r *http.Request) {
	if err := delRows("template", r); err != nil {
		adminError(w, err.Error())
		return
	}
	adminSuccess(w, "删除成功", "")
}
func adminTemplateAction(w http.ResponseWriter, r *http.Request, action string, data Row) {
	id := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "tag":
		data["meta_title"] = "模版标签向导"
		renderOrig(w, "template/tag", data)
	case "set_default":
		if r.Method == http.MethodPost || r.URL.Query().Get("confirm") != "" {
			row := getRow("template", id)
			db.Exec("UPDATE ky_template SET `default`=0 WHERE mold=?", toStr(row["mold"]))
			db.Exec("UPDATE ky_template SET `default`=1 WHERE id=?", id)
			adminSuccess(w, "设置默认模版成功！", "/admin/template/index.html")
			return
		}
		data["info"] = getRow("template", id)
		data["meta_title"] = "设置默认模版"
		renderOrig(w, "template/set_default", data)
	case "lists", "select_template":
		path := r.URL.Query().Get("path")
		base := templateDir()
		dir := base
		if path != "" {
			clean := filepath.Clean("/" + path)
			dir = filepath.Join(siteDir, clean)
			if !strings.HasPrefix(dir, siteDir) {
				dir = base
			}
		}
		entries, _ := os.ReadDir(dir)
		var list []Row
		for _, e := range entries {
			rel, _ := filepath.Rel(siteDir, filepath.Join(dir, e.Name()))
			info, _ := e.Info()
			ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(e.Name())), ".")
			isFile := 0
			ttype := "目录"
			if !e.IsDir() {
				isFile = 1
				ttype = "文件"
			}
			var size, mtime int64
			if info != nil {
				size = info.Size()
				mtime = info.ModTime().Unix()
			}
			list = append(list, Row{"name": e.Name(), "filename": e.Name(), "path": "/" + rel,
				"is_dir": e.IsDir(), "isFile": isFile, "ext": ext, "extensions": ext,
				"template_type": ttype, "size": size, "mtime": mtime,
				"type": map[bool]string{true: "dir", false: "file"}[e.IsDir()]})
		}
		data["list"] = list
		data["top_dir"] = filepath.Dir(path)
		data["meta_title"] = "模版管理"
		if action == "select_template" {
			data["meta_title"] = "模版选择"
			// list templates for picker
			data["list"] = queryRows("SELECT * FROM ky_template ORDER BY id ASC")
			renderOrig(w, "template/select_template", data)
			return
		}
		renderOrig(w, "template/lists", data)
	case "edit":
		if r.Method == http.MethodPost {
			r.ParseForm()
			path := r.FormValue("path")
			clean := filepath.Clean("/" + path)
			full := filepath.Join(siteDir, clean)
			if !strings.HasPrefix(full, filepath.Join(siteDir, "template")) {
				adminError(w, "路径错误")
				return
			}
			os.WriteFile(full, []byte(r.FormValue("content")), 0644)
			adminSuccess(w, "模版文件修改成功！", "/admin/template/index.html")
			return
		}
		path := r.URL.Query().Get("path")
		clean := filepath.Clean("/" + path)
		full := filepath.Join(siteDir, clean)
		content := ""
		if strings.HasPrefix(full, filepath.Join(siteDir, "template")) {
			if b, err := os.ReadFile(full); err == nil {
				content = string(b)
			}
		}
		data["path"] = path
		data["content"] = content
		data["meta_title"] = "修改模版文件"
		renderOrig(w, "template/edit", data)
	}
}

// template add POST handled in generic add? intercept in adminModule:
// add view posts to template/add; generic saveRow inserts ky_template.

// ---------- addons ----------
func adminAddonsAction(w http.ResponseWriter, r *http.Request, action string, data Row) {
	id := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "config":
		row := getRow("addons", id)
		if r.Method == http.MethodPost {
			r.ParseForm()
			cfg := map[string]string{}
			for k, vs := range r.Form {
				if strings.HasPrefix(k, "config[") && strings.HasSuffix(k, "]") {
					cfg[k[7:len(k)-1]] = strings.Join(vs, ",")
				}
			}
			b, _ := json.Marshal(cfg)
			db.Exec("UPDATE ky_addons SET config=? WHERE id=?", string(b), id)
			adminSuccess(w, "保存成功", "")
			return
		}
		// SendEmail config form (original addon config.php fields)
		saved := map[string]string{}
		json.Unmarshal([]byte(toStr(row["config"])), &saved)
		fields := []struct{ Key, Title, Type string }{
			{"host", "SMTP服务器", "text"}, {"port", "端口", "text"},
			{"username", "邮箱账号", "text"}, {"password", "邮箱密码", "password"},
			{"from", "发件人", "text"},
		}
		config := Row{}
		for _, f := range fields {
			config[f.Key] = Row{"title": f.Title, "type": f.Type, "value": saved[f.Key], "tip": ""}
		}
		row["config"] = config
		data["data"] = row
		data["meta_title"] = "设置插件-" + toStr(row["title"])
		renderOrig(w, "addons/config", data)
	case "uninstall":
		db.Exec("DELETE FROM ky_addons WHERE id=?", id)
		adminSuccess(w, "卸载插件成功", "")
	case "install":
		adminError(w, "插件不存在")
	}
}

// ---------- upload / ueditor ----------
func adminUpload(w http.ResponseWriter, r *http.Request, action string) {
	if action == "sublevel_upload" {
		adminUploadChunk(w, r)
		return
	}
	r.ParseMultipartForm(64 << 20)
	file, header, err := r.FormFile("file")
	if err != nil {
		// layui upload field name may vary
		for _, fhs := range r.MultipartForm.File {
			if len(fhs) > 0 {
				header = fhs[0]
				file, err = header.Open()
				break
			}
		}
		if err != nil || file == nil {
			adminError(w, "没有文件")
			return
		}
	}
	defer file.Close()
	sub := filepath.Base(r.FormValue("path"))
	if sub == "." || sub == "/" {
		sub = "admin"
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true}
	if action == "file" {
		allowed = map[string]bool{".txt": true, ".html": true, ".zip": true, ".mp3": true, ".mp4": true, ".apk": true}
	}
	if !allowed[ext] {
		adminError(w, "文件类型不允许")
		return
	}
	dir := filepath.Join(siteDir, "uploads", sub, time.Now().In(loc).Format("20060102"))
	os.MkdirAll(dir, 0755)
	name := fmt.Sprintf("%x%s", time.Now().UnixNano(), ext)
	out, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		adminError(w, err.Error())
		return
	}
	io.Copy(out, file)
	out.Close()
	rel := "/uploads/" + sub + "/" + time.Now().In(loc).Format("20060102") + "/" + name
	adminJSONData(w, 1, "上传成功！", "", map[string]interface{}{"path": rel})
}

func adminUploadChunk(w http.ResponseWriter, r *http.Request) {
	// chunked upload used by chapter TXT import; accept whole file too
	adminUpload(w, r, "file")
}

func adminUeditor(w http.ResponseWriter, r *http.Request, action string) {
	act := r.URL.Query().Get("action")
	if act == "config" || action == "index" && act == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"imageActionName": "uploadimage", "imageFieldName": "upfile",
			"imageMaxSize": 2048000, "imageAllowFiles": []string{".png", ".jpg", ".jpeg", ".gif", ".bmp"},
			"videoActionName": "uploadvideo", "videoFieldName": "upfile",
			"videoMaxSize": 102400000, "videoAllowFiles": []string{".mp4"},
		})
		return
	}
	// uploadimage / uploadvideo
	r.ParseMultipartForm(128 << 20)
	file, header, err := r.FormFile("upfile")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]string{"state": "没有文件"})
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	dir := filepath.Join(siteDir, "uploads", "ueditor", time.Now().In(loc).Format("20060102"))
	os.MkdirAll(dir, 0755)
	name := fmt.Sprintf("%x%s", time.Now().UnixNano(), ext)
	out, _ := os.Create(filepath.Join(dir, name))
	io.Copy(out, file)
	out.Close()
	json.NewEncoder(w).Encode(map[string]string{
		"state": "SUCCESS", "url": "/uploads/ueditor/" + time.Now().In(loc).Format("20060102") + "/" + name,
		"title": header.Filename, "original": header.Filename,
	})
}

var _ = sort.Strings
