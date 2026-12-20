package main

// 2026-12-21 全量对拍补齐：阅读设置之外的原版有效功能
// 评论/投票/作者页/用户中心/服务端书架/文章/后台用户评论文章采集管理。
// 无效模块（联盟/模板市场/插件/升级/Ueditor/广告）不带入。

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func featureRoutes(r chi.Router) {
	r.Get("/author/{name}.html", authorHandler)
	r.Post("/novel/{id}/comment", commentPost)
	r.Post("/comment/{id}/up", commentUp)
	r.Post("/api/vote/{id}", votePost)
	r.Post("/api/bookshelf/add", shelfAdd)
	r.Post("/api/bookshelf/del", shelfDel)
	r.Get("/user/index/index.html", userCenter)
	r.Get("/user/user/info.html", userInfoPage)
	r.Post("/user/user/info.html", userInfoPost)
	r.Get("/user/user/password.html", userPasswordPage)
	r.Post("/user/user/password.html", userPasswordPost)
	r.Get("/user/user/pact.html", pactPage)
	r.Get("/user/user/forgetpwd.html", forgetPage)
	r.Post("/user/user/forgetpwd.html", forgetPost)
	r.Get("/user/comment/index.html", myComments)
	r.Get("/user/recentread/index.html", recentPage)
	r.Get("/admin/users", adminUsers)
	r.Post("/admin/users/{id}/toggle", adminUserToggle)
	r.Get("/admin/comments", adminComments)
	r.Post("/admin/comments/{id}/delete", adminCommentDelete)
	r.Get("/admin/news", adminNews)
	r.Post("/admin/news", adminNewsSave)
	r.Post("/admin/news/{id}/delete", adminNewsDelete)
	r.Get("/admin/collect", adminCollect)
	r.Post("/admin/collect/{id}/toggle", adminCollectToggle)
}

func currentUserID(r *http.Request) (int, string) {
	u := sessionUser(r)
	if u == "" {
		return 0, ""
	}
	var id int
	if db.QueryRow("SELECT id FROM ky_user WHERE username=? AND status=1", u).Scan(&id) != nil {
		return 0, ""
	}
	return id, u
}

// --- 评论 ---
type Comment struct {
	ID, UID, PID, Up int
	Content, User    string
	CreateTime       int64
	Replies          []Comment
}

func (c Comment) TimeText() string {
	return time.Unix(c.CreateTime, 0).In(loc).Format("2006-01-02 15:04")
}

func novelComments(novelID int) []Comment {
	rows, err := db.Query(`SELECT c.id,c.content,c.create_time,c.uid,c.up,c.pid,IFNULL(u.username,'书友')
		FROM ky_comment c LEFT JOIN ky_user u ON u.id=c.uid
		WHERE c.mid=? AND c.type='novel' AND c.status=1 ORDER BY c.id DESC LIMIT 200`, novelID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var all []Comment
	for rows.Next() {
		var c Comment
		rows.Scan(&c.ID, &c.Content, &c.CreateTime, &c.UID, &c.Up, &c.PID, &c.User)
		all = append(all, c)
	}
	var out []Comment
	for _, c := range all {
		if c.PID == 0 {
			for _, x := range all {
				if x.PID == c.ID {
					c.Replies = append(c.Replies, x)
				}
			}
			out = append(out, c)
		}
	}
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

func commentPost(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	uid, _ := currentUserID(r)
	if uid == 0 {
		http.Redirect(w, r, "/user/user/login.html?err=登录后才能评论", 302)
		return
	}
	r.ParseForm()
	content := strings.TrimSpace(r.FormValue("content"))
	if content == "" || len([]rune(content)) > 1000 {
		http.Redirect(w, r, fmt.Sprintf("/novel/%d.html#comment-tab", id), 302)
		return
	}
	db.Exec("INSERT INTO ky_comment(content,create_time,uid,status,up,pid,mid,type) VALUES(?,?,?,1,0,?,?,'novel')",
		content, timeNow(), uid, atoi(r.FormValue("pid")), id)
	http.Redirect(w, r, fmt.Sprintf("/novel/%d.html#comment-tab", id), 302)
}

func commentUp(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	if _, err := r.Cookie(fmt.Sprintf("cx_cup_%d", id)); err == nil {
		w.Write([]byte("ok"))
		return
	}
	db.Exec("UPDATE ky_comment SET up=up+1 WHERE id=?", id)
	http.SetCookie(w, &http.Cookie{Name: fmt.Sprintf("cx_cup_%d", id), Value: "1", Path: "/", MaxAge: 86400 * 365})
	w.Write([]byte("ok"))
}

// --- 推荐票投票（原版投票）---
func votePost(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	ck := fmt.Sprintf("cx_vote_%d_%s", id, time.Now().In(loc).Format("20060102"))
	if _, err := r.Cookie(ck); err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":false,"msg":"今天已经投过这本书了"}`))
		return
	}
	db.Exec("UPDATE ky_novel SET recommend=recommend+1 WHERE id=?", id)
	var rec int
	db.QueryRow("SELECT recommend FROM ky_novel WHERE id=?", id).Scan(&rec)
	http.SetCookie(w, &http.Cookie{Name: ck, Value: "1", Path: "/", MaxAge: 86400})
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"ok":true,"recommend":%d}`, rec)
}

// --- 作者页 ---
func authorHandler(w http.ResponseWriter, r *http.Request) {
	name, _ := url.PathUnescape(chi.URLParam(r, "name"))
	books := queryNovels("AND n.author=?", "n.hits DESC", 50, 0, name)
	fillChapterInfo(books)
	p := basePage(r, name+"-作者-初心小说", 4)
	p.Data = &listData{Books: books, Keyword: name, Total: len(books), Page: 1, Pages: 1, BaseURL: "/author/" + url.PathEscape(name) + ".html"}
	render(w, "author", p)
}

// --- 服务端书架 ---
func shelfAdd(w http.ResponseWriter, r *http.Request) {
	uid, _ := currentUserID(r)
	r.ParseForm()
	nid := atoi(r.FormValue("novel_id"))
	if uid > 0 && nid > 0 {
		var cnt int
		db.QueryRow("SELECT COUNT(*) FROM ky_bookshelf WHERE user_id=? AND novel_id=?", uid, nid).Scan(&cnt)
		if cnt == 0 {
			db.Exec("INSERT INTO ky_bookshelf(user_id,novel_id,chapter_id,chapter_key,status,create_time,update_time) VALUES(?,?,0,?,1,?,?)",
				uid, nid, r.FormValue("chapter_key"), timeNow(), timeNow())
		} else {
			db.Exec("UPDATE ky_bookshelf SET chapter_key=?,update_time=? WHERE user_id=? AND novel_id=?",
				r.FormValue("chapter_key"), timeNow(), uid, nid)
		}
		db.Exec("UPDATE ky_novel SET favorites=favorites+1 WHERE id=?", nid)
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"ok":true,"login":%v}`, uid > 0)
}

func shelfDel(w http.ResponseWriter, r *http.Request) {
	uid, _ := currentUserID(r)
	r.ParseForm()
	if uid > 0 {
		db.Exec("DELETE FROM ky_bookshelf WHERE user_id=? AND novel_id=?", uid, atoi(r.FormValue("novel_id")))
	}
	http.Redirect(w, r, "/user/bookshelf/index.html", 302)
}

type shelfItem struct {
	Novel      *Novel
	ChapterKey string
}

func serverShelf(uid int) []shelfItem {
	rows, err := db.Query(`SELECT b.novel_id,IFNULL(b.chapter_key,'') FROM ky_bookshelf b
		WHERE b.user_id=? AND b.status=1 ORDER BY b.update_time DESC`, uid)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []shelfItem
	for rows.Next() {
		var nid int
		var key string
		rows.Scan(&nid, &key)
		if n := getNovel(nid); n != nil {
			fillChapterInfo([]*Novel{n})
			out = append(out, shelfItem{n, key})
		}
	}
	return out
}

// --- 文章 ---
type News struct {
	ID, Category, Hits, Status int
	Title, Pic, Content        string
	CreateTime, UpdateTime     int64
}

func (n News) URL() string { return fmt.Sprintf("/news/%d.html", n.ID) }
func (n News) DateText() string {
	return time.Unix(n.UpdateTime, 0).In(loc).Format("2006-01-02")
}
func (n News) ContentHTML() template.HTML { return template.HTML(n.Content) }
func (n News) Intro() string {
	s := stripTags(n.Content)
	if r := []rune(s); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return s
}

func queryNews(limit int, onlyStatus bool) []News {
	q := "SELECT id,category,title,IFNULL(pic,''),IFNULL(content,''),hits,status,create_time,update_time FROM ky_news"
	if onlyStatus {
		q += " WHERE status=1"
	}
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT %d", limit)
	rows, err := db.Query(q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []News
	for rows.Next() {
		var n News
		rows.Scan(&n.ID, &n.Category, &n.Title, &n.Pic, &n.Content, &n.Hits, &n.Status, &n.CreateTime, &n.UpdateTime)
		out = append(out, n)
	}
	return out
}

// --- 用户中心 ---
type userData struct {
	Username, Email, Introduce, Err, Msg string
	Shelf                                []shelfItem
	Comments                             []Comment
	CommentBooks                         map[int]string
}

func requireUser(w http.ResponseWriter, r *http.Request) (int, string, bool) {
	uid, u := currentUserID(r)
	if uid == 0 {
		http.Redirect(w, r, "/user/user/login.html", 302)
		return 0, "", false
	}
	return uid, u, true
}

func userCenter(w http.ResponseWriter, r *http.Request) {
	uid, u, ok := requireUser(w, r)
	if !ok {
		return
	}
	p := basePage(r, "个人中心-初心小说", 0)
	p.Data = &userData{Username: u, Shelf: serverShelf(uid)}
	render(w, "usercenter", p)
}

func userInfoPage(w http.ResponseWriter, r *http.Request) {
	uid, u, ok := requireUser(w, r)
	if !ok {
		return
	}
	d := &userData{Username: u, Msg: r.URL.Query().Get("msg")}
	db.QueryRow("SELECT IFNULL(email,''),IFNULL(introduce,'') FROM ky_user WHERE id=?", uid).Scan(&d.Email, &d.Introduce)
	p := basePage(r, "个人信息-初心小说", 0)
	p.Data = d
	render(w, "userinfo", p)
}

func userInfoPost(w http.ResponseWriter, r *http.Request) {
	uid, _, ok := requireUser(w, r)
	if !ok {
		return
	}
	r.ParseForm()
	db.Exec("UPDATE ky_user SET email=?,introduce=?,update_time=? WHERE id=?",
		strings.TrimSpace(r.FormValue("email")), strings.TrimSpace(r.FormValue("introduce")), timeNow(), uid)
	http.Redirect(w, r, "/user/user/info.html?msg=已保存", 302)
}

func userPasswordPage(w http.ResponseWriter, r *http.Request) {
	_, u, ok := requireUser(w, r)
	if !ok {
		return
	}
	p := basePage(r, "修改密码-初心小说", 0)
	p.Data = &userData{Username: u, Err: r.URL.Query().Get("err"), Msg: r.URL.Query().Get("msg")}
	render(w, "userpassword", p)
}

func userPasswordPost(w http.ResponseWriter, r *http.Request) {
	uid, _, ok := requireUser(w, r)
	if !ok {
		return
	}
	r.ParseForm()
	var stored string
	db.QueryRow("SELECT password FROM ky_user WHERE id=?", uid).Scan(&stored)
	if stored != md5hex(r.FormValue("old")) || len(r.FormValue("new")) < 6 {
		http.Redirect(w, r, "/user/user/password.html?err=原密码不对或新密码少于6位", 302)
		return
	}
	db.Exec("UPDATE ky_user SET password=?,update_time=? WHERE id=?", md5hex(r.FormValue("new")), timeNow(), uid)
	http.Redirect(w, r, "/user/user/password.html?msg=密码已修改", 302)
}

func pactPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "用户服务协议-初心小说", 0)
	p.Data = &userData{}
	render(w, "pact", p)
}

func forgetPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "找回密码-初心小说", 0)
	p.Data = &userData{Err: r.URL.Query().Get("err"), Msg: r.URL.Query().Get("msg")}
	render(w, "forget", p)
}

// 找回密码：原版走邮箱验证码，本站无发信配置；用注册邮箱核对后重置。
func forgetPost(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	u, email, pw := strings.TrimSpace(r.FormValue("username")), strings.TrimSpace(r.FormValue("email")), r.FormValue("password")
	var id int
	var storedEmail string
	err := db.QueryRow("SELECT id,IFNULL(email,'') FROM ky_user WHERE username=?", u).Scan(&id, &storedEmail)
	if err != nil || storedEmail == "" || !strings.EqualFold(storedEmail, email) || len(pw) < 6 {
		http.Redirect(w, r, "/user/user/forgetpwd.html?err=账号与注册邮箱对不上，或新密码少于6位（没填过邮箱的账号请联系管理员）", 302)
		return
	}
	db.Exec("UPDATE ky_user SET password=?,update_time=? WHERE id=?", md5hex(pw), timeNow(), id)
	http.Redirect(w, r, "/user/user/login.html?err=密码已重置，请登录", 302)
}

func myComments(w http.ResponseWriter, r *http.Request) {
	uid, u, ok := requireUser(w, r)
	if !ok {
		return
	}
	rows, _ := db.Query(`SELECT c.id,c.content,c.create_time,c.uid,c.up,c.pid,c.mid FROM ky_comment c
		WHERE c.uid=? AND c.status=1 ORDER BY c.id DESC LIMIT 100`, uid)
	d := &userData{Username: u, CommentBooks: map[int]string{}}
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var c Comment
			var mid int
			rows.Scan(&c.ID, &c.Content, &c.CreateTime, &c.UID, &c.Up, &c.PID, &mid)
			c.User = u
			d.Comments = append(d.Comments, c)
			if n := getNovel(mid); n != nil {
				d.CommentBooks[c.ID] = n.Title
			}
		}
	}
	p := basePage(r, "我的评论-初心小说", 0)
	p.Data = d
	render(w, "mycomments", p)
}

func recentPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "阅读记录-初心小说", 0)
	p.Data = map[string]string{}
	render(w, "recent", p)
}

// --- 后台补齐 ---
func adminUsers(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	type row struct {
		ID, Status, Recommend int
		Username, Email       string
		CreateTime            int64
	}
	rows, _ := db.Query("SELECT id,username,IFNULL(email,''),status,recommend,create_time FROM ky_user ORDER BY id DESC LIMIT 200")
	var out []row
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var x row
			rows.Scan(&x.ID, &x.Username, &x.Email, &x.Status, &x.Recommend, &x.CreateTime)
			out = append(out, x)
		}
	}
	renderAdmin(w, "adminusers", map[string]interface{}{"Users": out})
}

func adminUserToggle(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("UPDATE ky_user SET status=IF(status=1,0,1) WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/users", 302)
}

func adminComments(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	type row struct {
		ID, MID, Up, Status int
		Content, User, Book string
		CreateTime          int64
	}
	rows, _ := db.Query(`SELECT c.id,c.mid,c.content,c.up,c.status,c.create_time,IFNULL(u.username,''),IFNULL(n.title,'')
		FROM ky_comment c LEFT JOIN ky_user u ON u.id=c.uid LEFT JOIN ky_novel n ON n.id=c.mid
		ORDER BY c.id DESC LIMIT 200`)
	var out []row
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var x row
			rows.Scan(&x.ID, &x.MID, &x.Content, &x.Up, &x.Status, &x.CreateTime, &x.User, &x.Book)
			out = append(out, x)
		}
	}
	renderAdmin(w, "admincomments", map[string]interface{}{"Comments": out})
}

func adminCommentDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("UPDATE ky_comment SET status=0 WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/comments", 302)
}

func adminNews(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	renderAdmin(w, "adminnews", map[string]interface{}{"News": queryNews(100, false)})
}

func adminNewsSave(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	r.ParseForm()
	id := atoi(r.FormValue("id"))
	if id == 0 {
		db.Exec("INSERT INTO ky_news(category,title,pic,content,status,create_time,update_time) VALUES(31,?,?,?,?,?,?)",
			r.FormValue("title"), r.FormValue("pic"), r.FormValue("content"), atoi(r.FormValue("status")), timeNow(), timeNow())
	} else {
		db.Exec("UPDATE ky_news SET title=?,pic=?,content=?,status=?,update_time=? WHERE id=?",
			r.FormValue("title"), r.FormValue("pic"), r.FormValue("content"), atoi(r.FormValue("status")), timeNow(), id)
	}
	http.Redirect(w, r, "/admin/news", 302)
}

func adminNewsDelete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("DELETE FROM ky_news WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/news", 302)
}

func adminCollect(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	type row struct {
		ID, Status          int
		Title, Source, Rule string
		UpdateTime          int64
	}
	rows, _ := db.Query("SELECT id,title,IFNULL(source_url,''),status,update_time FROM ky_collect ORDER BY id")
	var out []row
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var x row
			rows.Scan(&x.ID, &x.Title, &x.Source, &x.Status, &x.UpdateTime)
			out = append(out, x)
		}
	}
	renderAdmin(w, "admincollect", map[string]interface{}{"Collects": out})
}

func adminCollectToggle(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	db.Exec("UPDATE ky_collect SET status=IF(status=1,0,1) WHERE id=?", atoi(chi.URLParam(r, "id")))
	http.Redirect(w, r, "/admin/collect", 302)
}

func initFeatureTemplates(funcs template.FuncMap) {
	shared := headerTpl + footerTpl + bookBlock + rankList + listBook + pagerTpl
	userNav := `<div class="wrap1200"><div class="goodbookbox" style="padding:16px">
<span class="titmenu">用户中心</span>
<p><a href="/user/index/index.html">个人中心</a> | <a href="/user/bookshelf/index.html">我的书架</a> |
<a href="/user/recentread/index.html">阅读记录</a> | <a href="/user/comment/index.html">我的评论</a> |
<a href="/user/user/info.html">个人信息</a> | <a href="/user/user/password.html">修改密码</a> |
<a href="/user/user/logout.html">退出</a></p>`
	pages := map[string]string{
		"author": headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>
<div class="wrap1200 ranklist"><div class="right-cont-box fr rankdata">
<div class="comment-r-menu"><span class="titmenu">{{.Data.Keyword}} 的作品（{{.Data.Total}}本）</span></div>
<div class="rankdatacont"><div class="secd-rank-list"><div class="listboxw">
{{range .Data.Books}}{{template "listbook" .}}{{end}}
{{if not .Data.Books}}<p style="padding:30px">暂无作品</p>{{end}}
</div></div></div></div></div></div></div></div><div class="block20"></div>
{{template "footer" .}}`,
		"usercenter": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>` + userNav + `
<p>你好，{{.Data.Username}}</p><h3>我的书架（服务端）</h3>
{{range .Data.Shelf}}<div style="display:inline-block;width:130px;margin:10px;text-align:center;vertical-align:top">
<a href="{{.Novel.URL}}"><img src="{{.Novel.Pic}}" style="width:110px;height:146px;object-fit:cover"></a>
<div><a href="{{.Novel.URL}}">{{.Novel.Title}}</a></div>
{{if .ChapterKey}}<div><a href="/book/{{.Novel.ID}}/{{.ChapterKey}}.html">继续阅读</a></div>{{end}}
<form method="post" action="/api/bookshelf/del"><input type="hidden" name="novel_id" value="{{.Novel.ID}}">
<button>移出书架</button></form></div>{{end}}
{{if not .Data.Shelf}}<p>服务端书架还是空的（未登录时加入的书存在本机浏览器）。</p>{{end}}
</div></div></div></div></div>{{template "footer" .}}`,
		"userinfo": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>` + userNav + `
{{with .Data.Msg}}<p style="color:green">{{.}}</p>{{end}}
<form method="post"><p>用户名 {{.Data.Username}}</p>
<p>邮箱 <input name="email" value="{{.Data.Email}}" size="36"></p>
<p>简介<br><textarea name="introduce" rows="4" cols="50">{{.Data.Introduce}}</textarea></p>
<button>保存</button></form></div></div></div></div></div>{{template "footer" .}}`,
		"userpassword": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>` + userNav + `
{{with .Data.Err}}<p style="color:#ed4259">{{.}}</p>{{end}}{{with .Data.Msg}}<p style="color:green">{{.}}</p>{{end}}
<form method="post"><p>原密码 <input name="old" type="password" required></p>
<p>新密码 <input name="new" type="password" required></p><button>修改密码</button></form>
</div></div></div></div></div>{{template "footer" .}}`,
		"pact": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox" style="padding:24px"><span class="titmenu">用户服务协议</span>
<p>欢迎使用初心小说。注册即表示同意：账号仅供本人使用；评论不得发布违法、广告或侵害他人权益的内容，
站方有权删除违规评论并停用账号；书籍内容来自公开采集，如有侵权请联系站方删除。</p>
</div></div></div></div></div>{{template "footer" .}}`,
		"forget": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox" style="max-width:420px;margin:40px auto;padding:30px">
<span class="titmenu">找回密码</span>
{{with .Data.Err}}<p style="color:#ed4259">{{.}}</p>{{end}}
<form method="post"><p><input name="username" placeholder="用户名" style="width:100%;padding:10px" required></p>
<p><input name="email" placeholder="注册邮箱" style="width:100%;padding:10px" required></p>
<p><input name="password" type="password" placeholder="新密码（至少6位）" style="width:100%;padding:10px" required></p>
<p><button style="width:100%;padding:11px;background:#ed4259;color:#fff;border:0;border-radius:4px">重置密码</button></p>
</form></div></div></div></div></div>{{template "footer" .}}`,
		"mycomments": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>` + userNav + `
{{range .Data.Comments}}<div style="border-bottom:1px solid #eee;padding:10px 0">
<b>{{index $.Data.CommentBooks .ID}}</b> <span style="color:#888">{{.TimeText}}</span>
<p>{{.Content}}</p></div>{{end}}
{{if not .Data.Comments}}<p>还没有评论。</p>{{end}}
</div></div></div></div></div>{{template "footer" .}}`,
		"recent": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>
<div class="wrap1200 history-wrap" data-reading-history-wrap style="display:none">
<div class="history-box"><span class="titmenu">阅读记录 / 继续阅读</span>
<a href="javascript:;" class="history-clear" data-history-clear>清空记录</a>
<div class="history-list" data-reading-history></div></div></div>
<div class="wrap1200"><div class="goodbookbox" style="padding:20px"><p>阅读记录保存在本机浏览器，读过的书会显示在上方。</p></div></div>
</div></div></div>{{template "footer" .}}`,
		"newsdetail": headTpl + `<div class="body-bg"><div class="wrap"><div class="containerbox"><div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox" style="padding:24px">
<h1>{{.Data.Title}}</h1><p style="color:#888">{{.Data.DateText}} · 阅读 {{.Data.Hits}}</p>
<div>{{.Data.ContentHTML}}</div></div></div></div></div></div>{{template "footer" .}}`,
	}
	for name, body := range pages {
		tmpls[name] = template.Must(template.New(name).Funcs(funcs).Parse(shared + body))
	}
	adminPages := map[string]string{
		"adminusers": adminHead + `<div class="card"><h3>用户管理</h3>
<table><tr><th>ID</th><th>用户名</th><th>邮箱</th><th>推荐票</th><th>状态</th><th>操作</th></tr>
{{range .Users}}<tr><td>{{.ID}}</td><td>{{.Username}}</td><td>{{.Email}}</td><td>{{.Recommend}}</td>
<td>{{if eq .Status 1}}正常{{else}}已停用{{end}}</td>
<td><form method="post" action="/admin/users/{{.ID}}/toggle"><button>{{if eq .Status 1}}停用{{else}}启用{{end}}</button></form></td></tr>{{end}}
</table></div></main></body></html>`,
		"admincomments": adminHead + `<div class="card"><h3>评论管理</h3>
<table><tr><th>ID</th><th>书</th><th>用户</th><th>内容</th><th>赞</th><th>状态</th><th>操作</th></tr>
{{range .Comments}}<tr><td>{{.ID}}</td><td>{{.Book}}</td><td>{{.User}}</td><td>{{.Content}}</td><td>{{.Up}}</td>
<td>{{if eq .Status 1}}正常{{else}}已删{{end}}</td>
<td><form method="post" action="/admin/comments/{{.ID}}/delete"><button>删除</button></form></td></tr>{{end}}
</table></div></main></body></html>`,
		"adminnews": adminHead + `<div class="card"><h3>文章管理</h3>
{{range .News}}<form method="post" action="/admin/news" style="border-bottom:1px solid #eee;padding:10px 0">
<input type="hidden" name="id" value="{{.ID}}">
<input name="title" value="{{.Title}}" size="40"><input name="pic" value="{{.Pic}}" placeholder="封面" size="24">
<select name="status"><option value="1" {{if eq .Status 1}}selected{{end}}>发布</option>
<option value="0" {{if eq .Status 0}}selected{{end}}>草稿</option></select>
<br><textarea name="content" rows="4" cols="90">{{.Content}}</textarea>
<button>保存</button></form>
<form method="post" action="/admin/news/{{.ID}}/delete" onsubmit="return confirm('删除这篇文章？')"><button>删除</button></form>{{end}}
<h4>新增文章</h4><form method="post" action="/admin/news">
<input name="title" placeholder="标题" size="40"><input name="pic" placeholder="封面" size="24">
<select name="status"><option value="1">发布</option><option value="0">草稿</option></select>
<br><textarea name="content" rows="5" cols="90" placeholder="正文"></textarea><button>新增</button></form>
</div></main></body></html>`,
		"admincollect": adminHead + `<div class="card"><h3>采集管理</h3>
<p>采集由 Go 子命令 + cron 执行（多出口限速），此处启停规则状态。</p>
<table><tr><th>ID</th><th>规则</th><th>源站</th><th>状态</th><th>操作</th></tr>
{{range .Collects}}<tr><td>{{.ID}}</td><td>{{.Title}}</td><td>{{.Source}}</td>
<td>{{if eq .Status 1}}启用{{else}}停用{{end}}</td>
<td><form method="post" action="/admin/collect/{{.ID}}/toggle"><button>{{if eq .Status 1}}停用{{else}}启用{{end}}</button></form></td></tr>{{end}}
</table></div></main></body></html>`,
	}
	for name, body := range adminPages {
		tmpls[name] = template.Must(template.New(name).Funcs(funcs).Parse(body))
	}
}
