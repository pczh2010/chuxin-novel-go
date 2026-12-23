package main

// Original KyxsCMS admin, ported to Go: views in admin_views/ are the
// original ThinkPHP views with only template syntax translated
// (tools/convert_admin_views.py); layout, positions and interactions
// are unchanged. Dead modules (union / collect-union / markets /
// upgrade / ad) are removed; everything else follows the original
// controllers/models.

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

//go:embed admin_views
var adminViewsFS embed.FS

var adminTmpls = map[string]*template.Template{}

type Row map[string]interface{}

func toInt(v interface{}) int64 {
	switch t := v.(type) {
	case int:
		return int64(t)
	case int64:
		return t
	case float64:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	case []byte:
		n, _ := strconv.ParseInt(strings.TrimSpace(string(t)), 10, 64)
		return n
	}
	return 0
}
func toStr(v interface{}) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return fmt.Sprintf("%v", v)
}

func queryRows(q string, args ...interface{}) []Row {
	rows, err := db.Query(q, args...)
	if err != nil {
		log.Println("admin query:", err, q)
		return nil
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []Row
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}
		r := Row{}
		for i, c := range cols {
			switch v := vals[i].(type) {
			case []byte:
				// numeric columns come back as []byte with some drivers;
				// keep string, templates compare via eq with int for
				// known status fields handled by normalizeRow.
				r[c] = string(v)
			default:
				r[c] = v
			}
		}
		normalizeRow(r)
		out = append(out, r)
	}
	return out
}

// int-like fields templates compare with integer literals
var intFields = map[string]bool{
	"id": true, "pid": true, "status": true, "sort": true, "type": true,
	"category": true, "serialize": true, "position": true, "hits": true,
	"hits_day": true, "hits_week": true, "hits_month": true, "word": true,
	"create_time": true, "update_time": true, "collect_time": true,
	"login": true, "last_login_time": true, "login_time": true, "exp": true,
	"integral": true, "recommend": true, "up": true, "down": true,
	"favorites": true, "rating_count": true, "sole": true, "uid": true,
	"mid": true, "member_id": true, "time": true, "hide": true,
	"group": true, "display": true, "exp_min": true, "exp_max": true,
	"novel_id": true, "collect_id": true, "default": true, "mold": false,
	"comment_count": true, "chapter_count": true, "url_complete": true,
	"url_reverse": true, "pic_local": true, "category_way": true,
	"category_fixed": true, "update": true, "has_hook": true,
	"exclusive": true, "nav_display": true, "sex": true,
}

func normalizeRow(r Row) {
	for k, v := range r {
		if intFields[k] {
			if s, ok := v.(string); ok {
				if n, err := strconv.ParseInt(s, 10, 64); err == nil {
					r[k] = n
				}
			}
		}
	}
}

func getRow(table string, id int64) Row {
	rs := queryRows(fmt.Sprintf("SELECT * FROM ky_%s WHERE id=?", table), id)
	if len(rs) == 0 {
		return Row{}
	}
	return rs[0]
}

func configVal(name string) string {
	var v string
	db.QueryRow("SELECT value FROM ky_config WHERE name=?", name).Scan(&v)
	return v
}
func listRows() int {
	n := atoi(configVal("list_rows"))
	if n <= 0 {
		n = 20
	}
	return n
}

// parse_config_attr: "1:列表推荐\n2:频道推荐" -> ordered map[int]string
func parseConfigAttr(s string) map[int]string {
	out := map[int]string{}
	for _, line := range strings.Split(strings.ReplaceAll(s, "\\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if i := strings.Index(line, ":"); i > 0 {
			if k, err := strconv.Atoi(strings.TrimSpace(line[:i])); err == nil {
				out[k] = strings.TrimSpace(line[i+1:])
				continue
			}
		}
		out[len(out)+1] = line
	}
	return out
}
func parseConfigAttrStr(s string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(s, "\\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if i := strings.Index(line, ":"); i > 0 {
			out[strings.TrimSpace(line[:i])] = strings.TrimSpace(line[i+1:])
		} else {
			out[line] = line
		}
	}
	return out
}

func normalizeCtrl(c string) string {
	switch c {
	case "NovelChapter":
		return "novel_chapter"
	case "UserGroup":
		return "user_group"
	}
	return strings.ToLower(c)
}

func adminURL(path string, pairs ...interface{}) string {
	if i := strings.Index(path, "/"); i > 0 {
		path = normalizeCtrl(path[:i]) + path[i:]
	}
	// Think url(): admin/novel/index -> /admin/novel/index.html
	// home/index/index -> / ; home/novel/index?id= -> /novel/id.html
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Set(toStr(pairs[i]), toStr(pairs[i+1]))
	}
	var u string
	switch {
	case path == "home/index/index":
		u = "/"
	case path == "home/novel/index":
		u = "/novel/" + q.Get("id") + ".html"
		q.Del("id")
	case path == "home/news/index":
		u = "/news/" + q.Get("id") + ".html"
		q.Del("id")
	case strings.HasPrefix(path, "admin/"):
		u = "/" + path + ".html"
	default:
		u = "/admin/" + path + ".html"
	}
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}
func urlVal(v interface{}) string {
	s := toStr(v)
	if s == "" {
		return "#"
	}
	if strings.HasPrefix(s, "http") || strings.HasPrefix(s, "/") {
		return s
	}
	// admin/config/index?id=8
	path, query, _ := strings.Cut(s, "?")
	u := "/" + path + ".html"
	if query != "" {
		u += "?" + query
	}
	return u
}

func initAdminOrigTemplates() {
	funcs := template.FuncMap{
		"add":    func(a, b interface{}) int64 { return toInt(a) + toInt(b) },
		"url":    adminURL,
		"urlval": urlVal,
		"def": func(v interface{}, d interface{}) interface{} {
			if v == nil || toStr(v) == "" {
				return d
			}
			return v
		},
		"time_format": func(v interface{}, format string) string {
			ts := toInt(v)
			if ts == 0 {
				return ""
			}
			f := strings.NewReplacer("Y", "2006", "m", "01", "d", "02", "H", "15", "i", "04", "s", "05").Replace(format)
			return time.Unix(ts, 0).In(loc).Format(f)
		},
		"number_format": func(v interface{}, dec ...int) string {
			f, _ := strconv.ParseFloat(toStr(v), 64)
			d := 0
			if len(dec) > 0 {
				d = dec[0]
			}
			s := strconv.FormatFloat(f, 'f', d, 64)
			// thousands separator on integer part
			parts := strings.Split(s, ".")
			intp := parts[0]
			neg := strings.HasPrefix(intp, "-")
			intp = strings.TrimPrefix(intp, "-")
			var groups []string
			for len(intp) > 3 {
				groups = append([]string{intp[len(intp)-3:]}, groups...)
				intp = intp[:len(intp)-3]
			}
			groups = append([]string{intp}, groups...)
			s = strings.Join(groups, ",")
			if neg {
				s = "-" + s
			}
			if len(parts) > 1 {
				s += "." + parts[1]
			}
			return s
		},
		"divf": func(a interface{}, b int64) float64 {
			f, _ := strconv.ParseFloat(toStr(a), 64)
			return f / float64(b)
		},
		"checkpos": func(pos, contain interface{}) bool {
			p, c := toInt(pos), toInt(contain)
			return p != 0 && c != 0 && p&c != 0
		},
		"parse_config_attr": func(v interface{}) map[string]string {
			return parseConfigAttrStr(toStr(v))
		},
		"inlist": func(v, list interface{}) bool {
			for _, s := range strings.Split(toStr(list), ",") {
				if strings.TrimSpace(s) == toStr(v) {
					return true
				}
			}
			return false
		},
		"configval":        func(name string) string { return configVal(strings.TrimPrefix(name, "web.")) },
		"three_months_ago": func() int64 { return time.Now().AddDate(0, -3, 0).Unix() },
		"htmlspecialchars_decode": func(v interface{}) template.HTML {
			return template.HTML(toStr(v))
		},
		"strip_tags": func(v interface{}) string { return stripTags(toStr(v)) },
		"count": func(v interface{}) int {
			switch t := v.(type) {
			case []Row:
				return len(t)
			case []interface{}:
				return len(t)
			case map[string]interface{}:
				return len(t)
			}
			return 0
		},
		"json_encode": func(v interface{}) template.JS {
			if str, ok := v.(string); ok && str != "" {
				var tmp interface{}
				if json.Unmarshal([]byte(str), &tmp) == nil {
					return template.JS(str)
				}
			}
			b, _ := json.Marshal(v)
			if len(b) == 0 {
				return template.JS("null")
			}
			return template.JS(b)
		},
		"html_entity_decode": func(v interface{}) template.HTML { return template.HTML(toStr(v)) },
		"format_bytes": func(v interface{}) string {
			n := float64(toInt(v))
			units := []string{"B", "KB", "MB", "GB", "TB"}
			i := 0
			for n >= 1024 && i < len(units)-1 {
				n /= 1024
				i++
			}
			return fmt.Sprintf("%.2f %s", n, units[i])
		},
		"date":    func(v interface{}) string { return toStr(v) },
		"dirname": func(v interface{}) string { return path.Dir(toStr(v)) },
		"in_array": func(v, list interface{}) bool {
			for _, s := range strings.Split(toStr(list), ",") {
				if strings.TrimSpace(s) == toStr(v) {
					return true
				}
			}
			return false
		},
		"cache": func(v interface{}) bool { return true },
		"array_key_exists": func(k interface{}, m map[int]string) bool {
			_, ok := m[int(toInt(k))]
			return ok
		},
	}
	fs.WalkDir(adminViewsFS, "admin_views", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, _ := adminViewsFS.ReadFile(path)
		name := strings.TrimSuffix(strings.TrimPrefix(path, "admin_views/"), ".html")
		t, err := template.New(name).Funcs(funcs).Parse(string(b))
		if err != nil {
			log.Println("admin template parse", name, err)
			return nil
		}
		adminTmpls[name] = t
		return nil
	})
	log.Println("admin templates:", len(adminTmpls))
}

func thinkData(r *http.Request) Row {
	param := Row{}
	for k, vs := range r.URL.Query() {
		if len(vs) > 0 {
			// numeric params compare with int literals in templates
			if n, err := strconv.ParseInt(vs[0], 10, 64); err == nil {
				param[k] = n
			} else {
				param[k] = vs[0]
			}
		}
	}
	web := Row{
		"document_position": parseConfigAttr(configVal("document_position")),
		"config_group_list": parseConfigAttr(configVal("config_group_list")),
		"version":           configVal("version"),
		"meta_title":        configVal("meta_title"),
	}
	return Row{
		"meta_title":     "",
		"admin_username": adminUser(r),
		"current_url":    r.URL.Path,
		"Request":        Row{"param": param},
		"Think":          Row{"config": Row{"web": web}},
		"info":           Row{},
		"list":           []Row{},
		"category":       []Row{},
		"page_html":      template.HTML(""),
		"page":           template.HTML(""),
	}
}

func renderOrig(w http.ResponseWriter, name string, data Row) {
	t, ok := adminTmpls[name]
	if !ok {
		http.Error(w, "template missing "+name, 500)
		return
	}
	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		log.Println("render admin", name, err)
		http.Error(w, "render error: "+err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(buf.String()))
}

func adminJSON(w http.ResponseWriter, code int, msg, url string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{"code": code, "msg": msg, "url": url, "data": ""})
}
func adminSuccess(w http.ResponseWriter, msg, url string) { adminJSON(w, 1, msg, url) }
func adminError(w http.ResponseWriter, msg string)        { adminJSON(w, 0, msg, "") }

// pagination HTML in ThinkPHP paginator style (admin.css .page .pagination)
func pageHTML(r *http.Request, total, page, per int) template.HTML {
	if per <= 0 {
		per = 20
	}
	pages := (total + per - 1) / per
	if pages <= 1 {
		return ""
	}
	q := r.URL.Query()
	link := func(p int, label string, class string) string {
		q.Set("page", strconv.Itoa(p))
		return fmt.Sprintf(`<li class="%s"><a href="%s?%s">%s</a></li>`, class, r.URL.Path, q.Encode(), label)
	}
	var b strings.Builder
	b.WriteString(`<ul class="pagination">`)
	if page > 1 {
		b.WriteString(link(page-1, "«", ""))
	} else {
		b.WriteString(`<li class="disabled"><span>«</span></li>`)
	}
	start, end := page-4, page+4
	if start < 1 {
		start = 1
	}
	if end > pages {
		end = pages
	}
	for p := start; p <= end; p++ {
		if p == page {
			b.WriteString(fmt.Sprintf(`<li class="active"><span>%d</span></li>`, p))
		} else {
			b.WriteString(link(p, strconv.Itoa(p), ""))
		}
	}
	if page < pages {
		b.WriteString(link(page+1, "»", ""))
	} else {
		b.WriteString(`<li class="disabled"><span>»</span></li>`)
	}
	b.WriteString(`</ul>`)
	return template.HTML(b.String())
}

func paginate(r *http.Request, data Row, countSQL string, listSQL string, args ...interface{}) []Row {
	var total int
	db.QueryRow(countSQL, args...).Scan(&total)
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := listRows()
	list := queryRows(fmt.Sprintf("%s LIMIT %d OFFSET %d", listSQL, per, (page-1)*per), args...)
	data["page_html"] = pageHTML(r, total, page, per)
	data["page"] = data["page_html"]
	return list
}

// category tree with html indent like tree\Tree
func categoryTree(typ int, all bool) []Row {
	q := "SELECT * FROM ky_category"
	var args []interface{}
	if !all {
		q += " WHERE status=1 AND type=?"
		args = append(args, typ)
	}
	q += " ORDER BY pid ASC,sort ASC,id ASC"
	rows := queryRows(q, args...)
	byPID := map[int64][]Row{}
	for _, r := range rows {
		byPID[toInt(r["pid"])] = append(byPID[toInt(r["pid"])], r)
	}
	var out []Row
	var walk func(pid int64, depth int)
	walk = func(pid int64, depth int) {
		for _, r := range byPID[pid] {
			r["html"] = template.HTML(strings.Repeat("&nbsp;&nbsp;&nbsp;&nbsp;", depth) + map[bool]string{true: "└─ ", false: ""}[depth > 0])
			r["level"] = depth
			out = append(out, r)
			walk(toInt(r["id"]), depth+1)
		}
	}
	walk(0, 0)
	// orphans whose pid missing
	if len(out) < len(rows) {
		seen := map[int64]bool{}
		for _, r := range out {
			seen[toInt(r["id"])] = true
		}
		for _, r := range rows {
			if !seen[toInt(r["id"])] {
				r["html"] = template.HTML("")
				out = append(out, r)
			}
		}
	}
	return out
}

func categoryTitle(id int64) string {
	var t string
	db.QueryRow("SELECT title FROM ky_category WHERE id=?", id).Scan(&t)
	return t
}

// ---- captcha (original login has graphic captcha) ----
var digitFont = map[byte][]string{
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	'3': {"11111", "00010", "00100", "00010", "00001", "10001", "01110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
}

func captchaHandler(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, 4)
	rand.Read(b)
	code := ""
	for _, x := range b {
		code += strconv.Itoa(int(x % 10))
	}
	setCookie(w, "cx_captcha", md5hex(strings.ToLower(code)))
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	bg := color.RGBA{240, 244, 248, 255}
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, bg)
		}
	}
	rb := make([]byte, 60)
	rand.Read(rb)
	for i := 0; i < 30; i++ {
		img.Set(int(rb[i*2])%120, int(rb[i*2+1])%40, color.RGBA{180, 190, 200, 255})
	}
	for i, ch := range []byte(code) {
		glyph := digitFont[ch]
		col := color.RGBA{uint8(30 + i*40), 90, 160, 255}
		for gy, row := range glyph {
			for gx, px := range row {
				if px == '1' {
					for dy := 0; dy < 3; dy++ {
						for dx := 0; dx < 3; dx++ {
							img.Set(12+i*28+gx*3+dx, 8+gy*3+dy, col)
						}
					}
				}
			}
		}
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	png.Encode(w, img)
}
func captchaOK(r *http.Request, code string) bool {
	return cookieVal(r, "cx_captcha") == md5hex(strings.ToLower(strings.TrimSpace(code))) && code != ""
}

// ---- frame / login / welcome ----
func adminMenus() Row {
	main := queryRows("SELECT * FROM ky_menu WHERE pid=0 AND hide=0 ORDER BY sort ASC,id ASC")
	// remove dead-module entries still in menu data
	dead := map[string]bool{"admin/upgrade/index": true, "admin/market/addons": true,
		"admin/member/group": true, "admin/addons/install": true, "admin/addons/enable": true,
		"admin/addons/disable": true, "admin/template/install": true, "admin/template/config": true}
	type grp struct {
		Key   string
		Items []Row
	}
	// template ranges $g.key/$g.items; use Row for both
	var child []interface{}
	for _, m := range main {
		groups := queryRows("SELECT `group` AS g, MIN(sort) AS s FROM ky_menu WHERE pid=? AND `group`<>'' AND hide=0 GROUP BY `group` ORDER BY s ASC", toInt(m["id"]))
		var gs []Row
		for _, g := range groups {
			items := queryRows("SELECT id,pid,title,url,icon,tip FROM ky_menu WHERE pid=? AND `group`=? AND hide=0 ORDER BY sort ASC,id ASC", toInt(m["id"]), toStr(g["g"]))
			var kept []Row
			for _, it := range items {
				u := toStr(it["url"])
				base := strings.Split(u, "?")[0]
				if dead[base] || strings.HasPrefix(base, "admin/union") || strings.HasPrefix(base, "admin/market") ||
					strings.HasPrefix(base, "admin/auth/") || strings.HasPrefix(base, "admin/ad/") ||
					strings.HasPrefix(base, "admin/data/") {
					continue
				}
				kept = append(kept, it)
			}
			if len(kept) > 0 {
				gs = append(gs, Row{"key": toStr(g["g"]), "items": kept})
			}
		}
		child = append(child, gs)
	}
	return Row{"main": main, "child": child}
}

func adminFrame(w http.ResponseWriter, r *http.Request) {
	data := thinkData(r)
	data["menu"] = adminMenus()
	renderOrig(w, "index/index", data)
}

func adminWelcome(w http.ResponseWriter, r *http.Request) {
	data := thinkData(r)
	today := time.Now().In(loc)
	dayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc).Unix()
	count := Row{}
	for _, t := range []string{"novel", "news", "user", "comment"} {
		var c, tc, tu int
		db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM ky_%s", t)).Scan(&c)
		db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM ky_%s WHERE create_time>=?", t), dayStart).Scan(&tc)
		count[t+"_count"] = c
		count[t+"_today_count"] = tc
		if t != "comment" {
			db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM ky_%s WHERE update_time>=?", t), dayStart).Scan(&tu)
			count[t+"_today_count_update"] = tu
		}
	}
	data["count"] = count
	novels := queryRows("SELECT n.*,c.title AS ctitle FROM ky_novel n LEFT JOIN ky_category c ON c.id=n.category WHERE n.status=1 ORDER BY n.update_time DESC LIMIT 17")
	for _, n := range novels {
		chs := chapters(int(toInt(n["id"])), toInt(n["update_time"]))
		if len(chs) > 0 {
			n["chapter_title"] = chs[len(chs)-1].Title
		} else {
			n["chapter_title"] = ""
		}
	}
	data["novle"] = novels
	comments := queryRows("SELECT * FROM ky_comment WHERE pid=0 ORDER BY up DESC,id DESC LIMIT 5")
	for _, c := range comments {
		c["user"] = getRow("user", toInt(c["uid"]))
		if _, ok := c["user"].(Row)["username"]; !ok {
			c["user"] = Row{"username": ""}
		}
		c["child"] = []Row{}
	}
	data["comment"] = comments
	latest, _ := officialVersion()
	data["web"] = Row{"version": appVersion, "latest": latest, "official_url": officialRepoURL}
	var mysqlVer string
	db.QueryRow("SELECT VERSION()").Scan(&mysqlVer)
	data["sys"] = Row{
		"os": runtime.GOOS, "engine": "Go " + runtime.Version(),
		"root": siteDir, "host": r.Host, "mysql": mysqlVer,
		"upload": "50M", "gd": "Go image", "curl": "Go net/http", "timeout": "0",
	}
	renderOrig(w, "index/welcome", data)
}

func adminLoginOrig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		r.ParseForm()
		if !captchaOK(r, r.FormValue("code")) {
			adminError(w, "验证码错误！")
			return
		}
		u, pw := r.FormValue("username"), r.FormValue("password")
		var id int64
		var stored string
		var status int
		err := db.QueryRow("SELECT id,password,status FROM ky_member WHERE username=?", u).Scan(&id, &stored, &status)
		if err != nil || status != 1 {
			adminError(w, "用户不存在或被禁用！")
			return
		}
		if !pwMatch(stored, pw) {
			adminError(w, "密码错误！")
			return
		}
		db.Exec("UPDATE ky_member SET login=login+1,last_login_ip=?,last_login_time=? WHERE id=?",
			strings.Split(r.RemoteAddr, ":")[0], timeNow(), id)
		setCookie(w, "cx_admin", u)
		setCookie(w, "cx_admin_id", strconv.FormatInt(id, 10))
		adminSuccess(w, "登录成功！", "/admin/index/index.html")
		return
	}
	if adminUser(r) != "" {
		http.Redirect(w, r, "/admin/index/index.html", 302)
		return
	}
	renderOrig(w, "index/login", thinkData(r))
}

func adminLogInsert(r *http.Request, ctrl, action string) {
	if ctrl+"/"+action == "index/login" || ctrl+"/"+action == "index/verify" ||
		ctrl+"/"+action == "index/welcome" || ctrl+"/"+action == "log/index" {
		return
	}
	r.ParseForm()
	param, _ := json.Marshal(r.Form)
	db.Exec("INSERT INTO ky_member_log(member_id,time,ip,method,controller,action,param) VALUES(?,?,?,?,?,?,?)",
		atoi(cookieVal(r, "cx_admin_id")), timeNow(), strings.Split(r.RemoteAddr, ":")[0],
		r.Method, ctrl, action, string(param))
}

var _ = os.Getenv
var _ = filepath.Join
var _ = sort.Strings

func adminOrigRoutes(r chi.Router) {
	initAdminOrigTemplates()
	r.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/index/index.html", 302)
	})
	r.Get("/admin/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/index/index.html", 302)
	})
	r.Get("/admin/login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/index/login.html", 302)
	})
	r.Get("/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/index/logout.html", 302)
	})
	// old invented paths -> original pages
	old := map[string]string{
		"/admin/novels": "/admin/novel/index.html", "/admin/categories": "/admin/category/index.html",
		"/admin/sliders": "/admin/slider/index.html", "/admin/links": "/admin/link/index.html",
		"/admin/users": "/admin/user/index.html", "/admin/comments": "/admin/comment/index.html?type=novel",
		"/admin/news": "/admin/news/index.html", "/admin/collect": "/admin/collect/index.html",
	}
	for from, to := range old {
		to := to
		r.Get(from, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, 302) })
	}
	r.HandleFunc("/admin/{ctrl}/{action}.html", adminDispatch)
	r.HandleFunc("/admin/{ctrl}/{action}", adminDispatch)
	r.Handle("/public/*", staticHandler())
}

func adminDispatch(w http.ResponseWriter, r *http.Request) {
	ctrl := normalizeCtrl(chi.URLParam(r, "ctrl"))
	action := strings.ToLower(chi.URLParam(r, "action"))
	if ctrl == "index" && action == "verify" {
		captchaHandler(w, r)
		return
	}
	if ctrl == "index" && action == "login" {
		adminLoginOrig(w, r)
		return
	}
	if adminUser(r) == "" {
		http.Redirect(w, r, "/admin/index/login.html", 302)
		return
	}
	adminLogInsert(r, ctrl, action)
	switch {
	case ctrl == "index" && action == "index":
		adminFrame(w, r)
	case ctrl == "index" && action == "check_update":
		adminCheckUpdate(w, r)
	case ctrl == "index" && action == "welcome":
		adminWelcome(w, r)
	case ctrl == "index" && action == "logout":
		http.SetCookie(w, &http.Cookie{Name: "cx_admin", Value: "", Path: "/", MaxAge: -1})
		http.SetCookie(w, &http.Cookie{Name: "cx_admin_id", Value: "", Path: "/", MaxAge: -1})
		adminSuccess(w, "退出成功！", "/admin/index/login.html")
	default:
		adminModule(w, r, ctrl, action)
	}
}

const appVersion = "1.0.0"
const officialRepoURL = "https://github.com/pczh2010/chuxin-novel-go"

// The official version lives in the VERSION file at the root of the
// official repo; bump it there on every release. It is read back over
// raw.githubusercontent.com, with the latest GitHub release tag as a
// fallback. Results are cached so the welcome page stays fast.
var (
	officialMu      sync.Mutex
	officialCache   string
	officialChecked time.Time
)

func officialVersion() (string, bool) {
	officialMu.Lock()
	defer officialMu.Unlock()
	if officialCache != "" && time.Since(officialChecked) < 30*time.Minute {
		return officialCache, true
	}
	client := &http.Client{Timeout: 5 * time.Second}
	get := func(u string) ([]byte, bool) {
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", "chuxin-novel-go/"+appVersion)
		resp, err := client.Do(req)
		if err != nil {
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, false
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return b, err == nil
	}
	latest := ""
	if b, ok := get("https://raw.githubusercontent.com/pczh2010/chuxin-novel-go/main/VERSION"); ok {
		latest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "v"))
	}
	if latest == "" {
		if b, ok := get("https://api.github.com/repos/pczh2010/chuxin-novel-go/releases/latest"); ok {
			var body map[string]interface{}
			if json.Unmarshal(b, &body) == nil {
				if v, ok := body["tag_name"].(string); ok {
					latest = strings.TrimSpace(strings.TrimPrefix(v, "v"))
				}
			}
		}
	}
	if latest != "" {
		officialCache, officialChecked = latest, time.Now()
		return latest, true
	}
	// Repo unreachable (e.g. still private): show the running version
	// instead of a bare "-" so the panel always carries a number.
	if officialCache != "" {
		return officialCache, false
	}
	return appVersion, false
}

// adminCheckUpdate reports the official repo version as JSON.
func adminCheckUpdate(w http.ResponseWriter, r *http.Request) {
	officialMu.Lock()
	officialChecked = time.Time{} // force a fresh check on click
	officialMu.Unlock()
	latest, checked := officialVersion()
	msg := "当前版本 " + appVersion
	switch {
	case !checked:
		msg += "，暂时查不到官方版本（仓库未公开或网络不通），请到官方仓库查看"
	case latest == appVersion:
		msg += "，已是官方版本 " + latest
	default:
		msg += "，官方版本 " + latest + "，请到官方仓库更新"
	}
	adminJSONData(w, 1, msg, officialRepoURL, map[string]interface{}{
		"version": appVersion, "latest": latest, "checked": checked, "official_url": officialRepoURL})
}
