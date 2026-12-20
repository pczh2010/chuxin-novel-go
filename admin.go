package main

import (
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func adminUser(r *http.Request) string { return cookieVal(r, "cx_admin") }
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if adminUser(r) == "" {
		http.Redirect(w, r, "/admin/login", 302)
		return false
	}
	return true
}

func adminRoutes(r chi.Router) {
	r.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", 302)
	})
	r.Get("/admin/login", adminLoginPage)
	r.Post("/admin/login", adminLoginPost)
	r.Get("/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "cx_admin", Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, "/admin/login", 302)
	})
	r.Get("/admin/", adminDashboard)
	r.Get("/admin/novels", adminNovels)
	r.Get("/admin/novels/{id}", adminNovelEdit)
	r.Post("/admin/novels/{id}", adminNovelSave)
	r.Post("/admin/novels/{id}/delete", adminNovelDelete)
	r.Get("/admin/categories", adminCategories)
	r.Post("/admin/categories", adminCategorySave)
	r.Post("/admin/categories/{id}/delete", adminCategoryDelete)
	r.Get("/admin/sliders", adminSliders)
	r.Post("/admin/sliders", adminSliderSave)
	r.Post("/admin/sliders/{id}/delete", adminSliderDelete)
	r.Get("/admin/links", adminLinks)
	r.Post("/admin/links", adminLinkSave)
	r.Post("/admin/links/{id}/delete", adminLinkDelete)
}

func adminLoginPage(w http.ResponseWriter, r *http.Request) {
	renderAdmin(w, "adminlogin", map[string]interface{}{"Err": r.URL.Query().Get("err")})
}
func adminLoginPost(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	u, pw := r.FormValue("username"), r.FormValue("password")
	var stored string
	var status int
	err := db.QueryRow("SELECT password,status FROM ky_member WHERE username=?", u).Scan(&stored, &status)
	if err != nil || status != 1 || stored != md5hex(pw) {
		http.Redirect(w, r, "/admin/login?err=用户名或密码不对", 302)
		return
	}
	setCookie(w, "cx_admin", u)
	http.Redirect(w, r, "/admin/", 302)
}

type collectInfo struct {
	Title, StatusText, UpdateText string
}

func adminDashboard(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var novels, cats, slidersN, users int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel WHERE status=1").Scan(&novels)
	db.QueryRow("SELECT COUNT(*) FROM ky_category WHERE status=1").Scan(&cats)
	db.QueryRow("SELECT COUNT(*) FROM ky_slider WHERE status=1").Scan(&slidersN)
	db.QueryRow("SELECT COUNT(*) FROM ky_user").Scan(&users)
	var collects []collectInfo
	rows, err := db.Query("SELECT title,status,update_time,collect_time FROM ky_collect ORDER BY id")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t string
			var st int
			var ut, ct int64
			rows.Scan(&t, &st, &ut, &ct)
			ts := ut
			if ct > ts {
				ts = ct
			}
			s := "停用"
			if st == 1 {
				s = "启用"
			}
			collects = append(collects, collectInfo{t, s, time.Unix(ts, 0).In(loc).Format("2006-01-02 15:04")})
		}
	}
	// recent collect logs
	type logInfo struct{ Name, Mod string }
	var logs []logInfo
	entries, _ := os.ReadDir("/opt/chuxin")
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".log") {
			if info, err := e.Info(); err == nil {
				logs = append(logs, logInfo{e.Name(), info.ModTime().In(loc).Format("01-02 15:04")})
			}
		}
	}
	latest := queryNovels("", "n.update_time DESC", 10, 0)
	renderAdmin(w, "admindash", map[string]interface{}{
		"Novels": novels, "Cats": cats, "Sliders": slidersN, "Users": users,
		"Collects": collects, "Logs": logs, "Latest": latest,
		"Disk": diskInfo(),
	})
}

func diskInfo() string {
	var st syscallStatfs
	if err := statfs("/", &st); err != nil {
		return ""
	}
	free := float64(st.Bavail*uint64(st.Bsize)) / 1e9
	total := float64(st.Blocks*uint64(st.Bsize)) / 1e9
	return fmt.Sprintf("磁盘剩余 %.1fG / 共 %.0fG", free, total)
}

func adminNovels(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	kw := r.URL.Query().Get("keyword")
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	where := ""
	var args []interface{}
	if kw != "" {
		where = " AND (n.title LIKE ? OR n.author LIKE ?)"
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}
	// include disabled too: queryNovels filters status=1, so direct query
	q := fmt.Sprintf("SELECT %s FROM ky_novel n LEFT JOIN ky_category c ON c.id=n.category WHERE 1=1 %s ORDER BY n.id DESC LIMIT 30 OFFSET %d",
		novelCols, where, (page-1)*30)
	rows, err := db.Query(q, args...)
	var books []*Novel
	if err == nil {
		books = scanNovels(rows)
		rows.Close()
	}
	renderAdmin(w, "adminnovels", map[string]interface{}{"Books": books, "Keyword": kw, "Page": page})
}

func adminNovelEdit(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	n := getNovel(atoi(chi.URLParam(r, "id")))
	if n == nil {
		http.NotFound(w, r)
		return
	}
	renderAdmin(w, "adminnoveledit", map[string]interface{}{"N": n, "Cats": categories()})
}
func adminNovelSave(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	r.ParseForm()
	id := atoi(chi.URLParam(r, "id"))
	_, err := db.Exec("UPDATE ky_novel SET title=?,author=?,category=?,serialize=?,status=?,pic=?,content=?,position=? WHERE id=?",
		r.FormValue("title"), r.FormValue("author"), atoi(r.FormValue("category")),
		atoi(r.FormValue("serialize")), atoi(r.FormValue("status")), r.FormValue("pic"),
		r.FormValue("content"), atoi(r.FormValue("position")), id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/admin/novels?keyword=", 302)
}
func adminNovelDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	// soft delete: status=0, data retained
	db.Exec("UPDATE ky_novel SET status=0 WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/novels", 302)
}

func adminCategories(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	rows, _ := db.Query("SELECT id,title,pid,sort,status,type FROM ky_category ORDER BY pid,sort,id")
	var cats []Category
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var c Category
			rows.Scan(&c.ID, &c.Title, &c.PID, &c.Sort, &c.Status, &c.Type)
			cats = append(cats, c)
		}
	}
	renderAdmin(w, "admincats", map[string]interface{}{"Cats": cats})
}
func adminCategorySave(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	r.ParseForm()
	id := atoi(r.FormValue("id"))
	if id == 0 {
		db.Exec("INSERT INTO ky_category(title,pid,sort,status,type,meta_title,meta_keywords,meta_description,icon,link,create_time,update_time) VALUES(?,?,?,1,0,'','','','','',?,?)",
			r.FormValue("title"), atoi(r.FormValue("pid")), atoi(r.FormValue("sort")), timeNow(), timeNow())
	} else {
		db.Exec("UPDATE ky_category SET title=?,pid=?,sort=?,status=?,update_time=? WHERE id=?",
			r.FormValue("title"), atoi(r.FormValue("pid")), atoi(r.FormValue("sort")), atoi(r.FormValue("status")), timeNow(), id)
	}
	http.Redirect(w, r, "/admin/categories", 302)
}
func adminCategoryDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	id := atoi(chi.URLParam(r, "id"))
	var cnt int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel WHERE category=? AND status=1", id).Scan(&cnt)
	if cnt == 0 {
		db.Exec("DELETE FROM ky_category WHERE id=?", id)
	}
	http.Redirect(w, r, "/admin/categories", 302)
}

func adminSliders(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	rows, _ := db.Query("SELECT id,title,type,picpath,IFNULL(link,''),sort,status FROM ky_slider ORDER BY type,sort,id")
	var ss []Slider
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var s Slider
			rows.Scan(&s.ID, &s.Title, &s.Type, &s.Pic, &s.Link, &s.Sort, &s.Status)
			ss = append(ss, s)
		}
	}
	renderAdmin(w, "adminsliders", map[string]interface{}{"Sliders": ss})
}
func adminSliderSave(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	r.ParseForm()
	id := atoi(r.FormValue("id"))
	if id == 0 {
		db.Exec("INSERT INTO ky_slider(title,type,picpath,link,sort,status,create_time,update_time) VALUES(?,?,?,?,?,?,?,?)",
			r.FormValue("title"), atoi(r.FormValue("type")), r.FormValue("picpath"), r.FormValue("link"),
			atoi(r.FormValue("sort")), atoi(r.FormValue("status")), timeNow(), timeNow())
	} else {
		db.Exec("UPDATE ky_slider SET title=?,type=?,picpath=?,link=?,sort=?,status=?,update_time=? WHERE id=?",
			r.FormValue("title"), atoi(r.FormValue("type")), r.FormValue("picpath"), r.FormValue("link"),
			atoi(r.FormValue("sort")), atoi(r.FormValue("status")), timeNow(), id)
	}
	http.Redirect(w, r, "/admin/sliders", 302)
}
func adminSliderDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("DELETE FROM ky_slider WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/sliders", 302)
}

func adminLinks(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	rows, _ := db.Query("SELECT id,title,url,sort,status FROM ky_link ORDER BY sort,id")
	var ls []Link
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var l Link
			rows.Scan(&l.ID, &l.Title, &l.URL, &l.Sort, &l.Status)
			ls = append(ls, l)
		}
	}
	renderAdmin(w, "adminlinks", map[string]interface{}{"Links": ls})
}
func adminLinkSave(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	r.ParseForm()
	id := atoi(r.FormValue("id"))
	if id == 0 {
		db.Exec("INSERT INTO ky_link(title,url,sort,status,create_time,update_time) VALUES(?,?,?,?,?,?)",
			r.FormValue("title"), r.FormValue("url"), atoi(r.FormValue("sort")), atoi(r.FormValue("status")), timeNow(), timeNow())
	} else {
		db.Exec("UPDATE ky_link SET title=?,url=?,sort=?,status=?,update_time=? WHERE id=?",
			r.FormValue("title"), r.FormValue("url"), atoi(r.FormValue("sort")), atoi(r.FormValue("status")), timeNow(), id)
	}
	http.Redirect(w, r, "/admin/links", 302)
}
func adminLinkDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("DELETE FROM ky_link WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/links", 302)
}

var _ = filepath.Join

const adminHead = `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>初心小说后台</title><style>
body{font-family:sans-serif;margin:0;background:#f5f5f5;color:#333}
nav{background:#ed4259;color:#fff;padding:12px 20px}nav a{color:#fff;margin-right:18px;text-decoration:none}
main{max-width:1100px;margin:20px auto;padding:0 16px}
.card{background:#fff;border-radius:6px;padding:18px;margin-bottom:16px}
table{width:100%;border-collapse:collapse}td,th{padding:8px;border-bottom:1px solid #eee;text-align:left}
input,select,textarea{padding:8px;border:1px solid #ccc;border-radius:4px}
button{background:#ed4259;color:#fff;border:0;padding:8px 18px;border-radius:4px;cursor:pointer}
.stats{display:flex;gap:16px;flex-wrap:wrap}.stat{background:#fff;border-radius:6px;padding:18px 28px}
.stat b{font-size:28px;color:#ed4259;display:block}
</style></head><body>
<nav><b>初心小说后台</b>
<a href="/admin/">概览/采集状态</a><a href="/admin/novels">书管理</a>
<a href="/admin/categories">分类</a><a href="/admin/sliders">轮播</a>
<a href="/admin/links">友情链接</a><a href="/admin/users">用户</a><a href="/admin/comments">评论</a><a href="/admin/news">文章</a><a href="/admin/collect">采集管理</a><a href="/" target="_blank">前台</a>
<a href="/admin/logout">退出</a></nav><main>`

func renderAdmin(w http.ResponseWriter, name string, data map[string]interface{}) {
	t := tmpls[name]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

func initAdminTemplates(funcs template.FuncMap) {
	pages := map[string]string{
		"adminlogin": `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>后台登录</title>
<style>body{font-family:sans-serif;background:#f5f5f5}.box{max-width:360px;margin:100px auto;background:#fff;padding:30px;border-radius:8px}
input{width:100%;padding:10px;margin:8px 0;box-sizing:border-box}button{width:100%;padding:11px;background:#ed4259;color:#fff;border:0;border-radius:4px}</style>
</head><body><div class="box"><h2>初心小说后台</h2>
{{with .Err}}<p style="color:#ed4259">{{.}}</p>{{end}}
<form method="post"><input name="username" placeholder="管理员用户名" required>
<input name="password" type="password" placeholder="密码" required>
<button>登录</button></form></div></body></html>`,
		"admindash": adminHead + `
<div class="stats">
<div class="stat"><b>{{.Novels}}</b>书籍</div>
<div class="stat"><b>{{.Cats}}</b>分类</div>
<div class="stat"><b>{{.Sliders}}</b>轮播</div>
<div class="stat"><b>{{.Users}}</b>注册用户</div>
</div><p>{{.Disk}}</p>
<div class="card"><h3>采集状态</h3><table><tr><th>采集规则</th><th>状态</th><th>最近更新</th></tr>
{{range .Collects}}<tr><td>{{.Title}}</td><td>{{.StatusText}}</td><td>{{.UpdateText}}</td></tr>{{end}}</table>
<p>采集日志最近修改：{{range .Logs}}{{.Name}} {{.Mod}}；{{end}}</p></div>
<div class="card"><h3>最近更新的书</h3><table><tr><th>书名</th><th>作者</th><th>分类</th><th>更新时间</th></tr>
{{range .Latest}}<tr><td><a href="{{.URL}}" target="_blank">{{.Title}}</a></td><td>{{.Author}}</td><td>{{.CTitle}}</td><td>{{.UpdateFull}}</td></tr>{{end}}
</table></div></main></body></html>`,
		"adminnovels": adminHead + `
<div class="card"><h3>书管理</h3>
<form method="get"><input name="keyword" value="{{.Keyword}}" placeholder="书名/作者">
<button>搜索</button></form>
<table><tr><th>ID</th><th>书名</th><th>作者</th><th>分类</th><th>状态</th><th>连载</th><th>操作</th></tr>
{{range .Books}}<tr><td>{{.ID}}</td><td>{{.Title}}</td><td>{{.Author}}</td><td>{{.CTitle}}</td>
<td>{{if eq .Status 1}}正常{{else}}已下架{{end}}</td><td>{{.SerializeText}}</td>
<td><a href="/admin/novels/{{.ID}}">编辑</a>
<form method="post" action="/admin/novels/{{.ID}}/delete" style="display:inline" onsubmit="return confirm('下架这本书？数据保留')">
<button>下架</button></form></td></tr>{{end}}</table>
<p><a href="/admin/novels?keyword={{.Keyword}}&page={{add .Page 1}}">下一页</a></p></div>
</main></body></html>`,
		"adminnoveledit": adminHead + `
<div class="card"><h3>编辑《{{.N.Title}}》</h3>
<form method="post">
<p>书名 <input name="title" value="{{.N.Title}}" size="40"></p>
<p>作者 <input name="author" value="{{.N.Author}}" size="40"></p>
<p>分类 <select name="category">{{range .Cats}}<option value="{{.ID}}" {{if eq .ID $.N.Category}}selected{{end}}>{{.Title}}</option>{{end}}</select></p>
<p>状态 <select name="serialize"><option value="0" {{if eq .N.Serialize 0}}selected{{end}}>连载中</option>
<option value="1" {{if eq .N.Serialize 1}}selected{{end}}>已完结</option></select>
上架 <select name="status"><option value="1" {{if eq .N.Status 1}}selected{{end}}>正常</option>
<option value="0" {{if eq .N.Status 0}}selected{{end}}>下架</option></select>
推荐位 <input name="position" value="{{.N.Position}}" size="4"></p>
<p>封面 <input name="pic" value="{{.N.Pic}}" size="60"></p>
<p>简介<br><textarea name="content" rows="8" cols="80">{{.N.Content}}</textarea></p>
<button>保存</button></form></div></main></body></html>`,
		"admincats": adminHead + `
<div class="card"><h3>分类</h3><table><tr><th>ID</th><th>名称</th><th>父级</th><th>排序</th><th>状态</th><th>操作</th></tr>
{{range .Cats}}<tr><form method="post" action="/admin/categories">
<td>{{.ID}}<input type="hidden" name="id" value="{{.ID}}"></td>
<td><input name="title" value="{{.Title}}"></td>
<td><input name="pid" value="{{.PID}}" size="3"></td>
<td><input name="sort" value="{{.Sort}}" size="3"></td>
<td><select name="status"><option value="1" {{if eq .Status 1}}selected{{end}}>启用</option>
<option value="0" {{if eq .Status 0}}selected{{end}}>禁用</option></select></td>
<td><button>保存</button></form>
<form method="post" action="/admin/categories/{{.ID}}/delete" style="display:inline" onsubmit="return confirm('删除空分类？')">
<button>删除</button></form></td></tr>{{end}}</table>
<h4>新增分类</h4><form method="post" action="/admin/categories">
<input name="title" placeholder="名称"><input name="pid" placeholder="父级ID" size="6">
<input name="sort" placeholder="排序" size="6"><button>新增</button></form></div>
</main></body></html>`,
		"adminsliders": adminHead + `
<div class="card"><h3>轮播（type 0=电脑 1=手机）</h3>
<table><tr><th>ID</th><th>标题</th><th>type</th><th>图片</th><th>链接</th><th>排序</th><th>状态</th><th>操作</th></tr>
{{range .Sliders}}<tr><form method="post" action="/admin/sliders">
<td>{{.ID}}<input type="hidden" name="id" value="{{.ID}}"></td>
<td><input name="title" value="{{.Title}}"></td>
<td><input name="type" value="{{.Type}}" size="2"></td>
<td><input name="picpath" value="{{.Pic}}" size="30"></td>
<td><input name="link" value="{{.Link}}" size="16"></td>
<td><input name="sort" value="{{.Sort}}" size="2"></td>
<td><select name="status"><option value="1" {{if eq .Status 1}}selected{{end}}>启用</option>
<option value="0" {{if eq .Status 0}}selected{{end}}>禁用</option></select></td>
<td><button>保存</button></form>
<form method="post" action="/admin/sliders/{{.ID}}/delete" style="display:inline" onsubmit="return confirm('删除这条轮播？')">
<button>删除</button></form></td></tr>{{end}}</table>
<h4>新增轮播</h4><form method="post" action="/admin/sliders">
<input name="title" placeholder="标题"><input name="type" placeholder="0/1" size="3">
<input name="picpath" placeholder="图片路径"><input name="link" placeholder="链接">
<input name="sort" placeholder="排序" size="4">
<select name="status"><option value="1">启用</option><option value="0">禁用</option></select>
<button>新增</button></form></div></main></body></html>`,
		"adminlinks": adminHead + `
<div class="card"><h3>友情链接</h3>
<table><tr><th>ID</th><th>名称</th><th>网址</th><th>排序</th><th>状态</th><th>操作</th></tr>
{{range .Links}}<tr><form method="post" action="/admin/links">
<td>{{.ID}}<input type="hidden" name="id" value="{{.ID}}"></td>
<td><input name="title" value="{{.Title}}"></td>
<td><input name="url" value="{{.URL}}" size="40"></td>
<td><input name="sort" value="{{.Sort}}" size="3"></td>
<td><select name="status"><option value="1" {{if eq .Status 1}}selected{{end}}>启用</option>
<option value="0" {{if eq .Status 0}}selected{{end}}>禁用</option></select></td>
<td><button>保存</button></form>
<form method="post" action="/admin/links/{{.ID}}/delete" style="display:inline" onsubmit="return confirm('删除这个链接？')">
<button>删除</button></form></td></tr>{{end}}</table>
<h4>新增链接</h4><form method="post" action="/admin/links">
<input name="title" placeholder="名称"><input name="url" placeholder="网址" size="40">
<input name="sort" placeholder="排序" size="4">
<select name="status"><option value="1">启用</option><option value="0">禁用</option></select>
<button>新增</button></form></div></main></body></html>`,
	}
	for name, body := range pages {
		tmpls[name] = template.Must(template.New(name).Funcs(funcs).Parse(body))
	}
}
