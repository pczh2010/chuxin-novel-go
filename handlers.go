package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
)

type rankBlock struct {
	Title string
	More  string
	Books []*Novel
}
type homeData struct {
	Sliders  []Slider
	Good     []*Novel
	NewBig   []*Novel
	NewSmall []*Novel
	NewRank  []*Novel
	Ranks    []rankBlock
	Updates  []*Novel
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "初心小说", -1)
	typ := 0
	if p.Mobile {
		typ = 1
	}
	d := &homeData{Sliders: sliders(typ)}
	d.Good = queryNovels("AND n.position>=4 AND n.title<>'捞尸人'", "n.hits DESC", 8, 0)
	if len(d.Good) < 8 {
		d.Good = queryNovels("AND n.title<>'捞尸人'", "n.hits DESC", 8, 0)
	}
	d.NewBig = queryNovels("", "n.id DESC", 2, 0)
	d.NewSmall = queryNovels("", "n.id DESC", 4, 2)
	d.NewRank = queryNovels("AND n.title<>'捞尸人'", "n.hits DESC", 10, 0)
	d.Ranks = []rankBlock{
		{"日排行榜", "/other/rank_hits.html?order=hits_day", queryNovels("AND n.title<>'捞尸人'", "n.hits_day DESC", 10, 0)},
		{"周排行榜", "/other/rank_hits.html?order=hits_week", queryNovels("AND n.title<>'捞尸人'", "n.hits_week DESC", 10, 0)},
		{"月排行榜", "/other/rank_hits.html?order=hits_month", queryNovels("AND n.title<>'捞尸人'", "n.hits_month DESC", 10, 0)},
		{"完结榜", "/other/rank_hits.html?over=1", queryNovels("AND n.serialize=1 AND n.title<>'捞尸人'", "n.hits DESC", 10, 0)},
	}
	d.Updates = queryNovels("", "n.update_time DESC", 20, 0)
	fillChapterInfo(d.Updates)
	p.Data = d
	render(w, "index", p)
}

type listData struct {
	Books     []*Novel
	Page      int
	Pages     int
	Total     int
	Cat       *Category
	Order     string
	Serialize string
	Size      string
	Update    string
	BaseURL   string
	Keyword   string
	Hot       []*Novel
	Ranks     []rankBlock
	Sections  []catSection
}
type catSection struct {
	Cat   Category
	Books []*Novel
}

func orderClause(o string) string {
	o = strings.ReplaceAll(o, "+", " ")
	switch o {
	case "hits desc", "hits_week desc", "hits_month desc", "hits_day desc",
		"update_time desc", "recommend desc", "word desc", "id desc":
		return "n." + o
	}
	return "n.id DESC"
}

func filterWhere(r *http.Request) (string, []interface{}) {
	where := ""
	var args []interface{}
	q := r.URL.Query()
	switch q.Get("serialize") {
	case "0", "1":
		where += " AND n.serialize=?"
		args = append(args, atoi(q.Get("serialize")))
	}
	switch q.Get("size") {
	case "1":
		where += " AND n.word<300000"
	case "2":
		where += " AND n.word>=300000 AND n.word<1000000"
	case "3":
		where += " AND n.word>=1000000 AND n.word<3000000"
	case "4":
		where += " AND n.word>=3000000"
	}
	switch q.Get("update") {
	case "1":
		where += " AND n.update_time>UNIX_TIMESTAMP()-86400"
	case "2":
		where += " AND n.update_time>UNIX_TIMESTAMP()-604800"
	case "3":
		where += " AND n.update_time>UNIX_TIMESTAMP()-2592000"
	}
	return where, args
}

func pagedList(w http.ResponseWriter, r *http.Request, cat *Category, base string, extraWhere string, extraArgs []interface{}, current int, title string) {
	q := r.URL.Query()
	page := atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	per := 20
	where, args := filterWhere(r)
	where = extraWhere + where
	args = append(extraArgs, args...)
	total := countNovels(where, args...)
	books := queryNovels(where, orderClause(q.Get("order")), per, (page-1)*per, args...)
	fillChapterInfo(books)
	p := basePage(r, title, current)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	p.Data = &listData{Books: books, Page: page, Pages: pages, Total: total, Cat: cat,
		Order: q.Get("order"), Serialize: q.Get("serialize"), Size: q.Get("size"), Update: q.Get("update"), BaseURL: base}
	render(w, "lists", p)
}

func listsHandler(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	var cat *Category
	for _, c := range categories() {
		if c.ID == id {
			cc := c
			cat = &cc
		}
	}
	if cat == nil {
		http.NotFound(w, r)
		return
	}
	switch id {
	case 41: // 排行
		p := basePage(r, "排行榜-初心小说", 41)
		p.Data = &listData{Ranks: []rankBlock{
			{"日排行榜", "/other/rank_hits.html?order=hits_day", queryNovels("AND n.title<>'捞尸人'", "n.hits_day DESC", 20, 0)},
			{"周排行榜", "/other/rank_hits.html?order=hits_week", queryNovels("AND n.title<>'捞尸人'", "n.hits_week DESC", 20, 0)},
			{"月排行榜", "/other/rank_hits.html?order=hits_month", queryNovels("AND n.title<>'捞尸人'", "n.hits_month DESC", 20, 0)},
			{"总排行榜", "/other/rank_hits.html?order=hits", queryNovels("AND n.title<>'捞尸人'", "n.hits DESC", 20, 0)},
			{"完结榜", "/other/rank_hits.html?over=1", queryNovels("AND n.serialize=1 AND n.title<>'捞尸人'", "n.hits DESC", 20, 0)},
			{"新书榜", "/other/rank_hits.html?newbook=1", queryNovels("AND n.title<>'捞尸人'", "n.id DESC", 20, 0)},
		}}
		render(w, "rank", p)
	case 4: // 男生频道页
		p := basePage(r, "男生-初心小说", 4)
		d := &listData{}
		for _, c := range p.SubCats {
			d.Sections = append(d.Sections, catSection{c, queryNovels("AND n.category=?", "n.hits DESC", 6, 0, c.ID)})
		}
		p.Data = d
		render(w, "type", p)
	case 31: // 文章
		p := basePage(r, "文章-初心小说", 31)
		p.Data = &newsListData{News: queryNews(50, true), Hot: queryNovels("", "n.hits DESC", 5, 0)}
		render(w, "newslist", p)
	default:
		pagedList(w, r, cat, fmt.Sprintf("/lists/%d.html", id), " AND n.category=?", []interface{}{id}, 4, cat.Title+"-初心小说")
	}
}

func allHandler(w http.ResponseWriter, r *http.Request) {
	if o := chi.URLParam(r, "order"); o != "" && r.URL.Query().Get("order") == "" {
		q := r.URL.Query()
		q.Set("order", o)
		r.URL.RawQuery = q.Encode()
	}
	cat := &Category{ID: 36, Title: "书库"}
	pagedList(w, r, cat, "/all.html", "", nil, 36, "书库-初心小说")
}

type novelData struct {
	Novel       *Novel
	Chapters    []Chapter
	AuthorBooks []*Novel
	Same        []*Novel
	LatestText  string
	Comments    []Comment
}

func novelHandler(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	n := getNovel(id)
	if n == nil || n.Status != 1 {
		http.NotFound(w, r)
		return
	}
	chs := chapters(id, n.UpdateTime)
	fillChapterInfo([]*Novel{n})
	d := &novelData{Novel: n, Chapters: chs, Comments: novelComments(id)}
	d.AuthorBooks = queryNovels("AND n.author=? AND n.id<>?", "n.id DESC", 8, 0, n.Author, id)
	d.Same = queryNovels("AND n.category=? AND n.id<>?", "n.hits_week DESC", 5, 0, n.Category, id)
	if len(chs) > 0 {
		txt := chapterText(chs[len(chs)-1])
		runes := []rune(txt)
		if len(runes) > 300 {
			runes = runes[:300]
		}
		d.LatestText = string(runes)
	}
	bumpHits(id)
	p := basePage(r, fmt.Sprintf("%s-%s-初心小说", n.Title, n.CTitle), 4)
	p.Keywords = fmt.Sprintf("%s,%s,%s小说,%s最新章节,%s全文阅读,初心小说", n.Title, n.Author, n.Title, n.Title, n.Title)
	if intro := strings.TrimSpace(n.Intro()); intro != "" {
		r := []rune(intro)
		if len(r) > 150 {
			r = r[:150]
		}
		p.Description = fmt.Sprintf("《%s》是%s创作的%s小说，%s", n.Title, n.Author, n.CTitle, string(r))
	} else {
		p.Description = fmt.Sprintf("《%s》是%s创作的%s小说，初心小说提供最新章节与全文免费阅读。", n.Title, n.Author, n.CTitle)
	}
	p.Data = d
	render(w, "novel", p)
}

func chapterText(ch Chapter) string {
	if ch.Path == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(siteDir, "runtime", "txt", filepath.FromSlash(ch.Path)))
	if err != nil {
		return cosChapterText(ch) // 本地已迁走时从 COS 打包对象读
	}
	data, err := decodeZlibB64(string(b))
	if err != nil {
		return stripSpacePlaceholders(string(b))
	}
	// 展示兜底：存量正文里的段首占位符残留（&bp 四连等）不清完也不上屏
	return stripSpacePlaceholders(string(data))
}

type chapterData struct {
	Novel    *Novel
	Chapter  Chapter
	Paras    []string
	Prev     *Chapter
	Next     *Chapter
	Index    int
	Chapters []Chapter
}

func chapterHandler(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	key := chi.URLParam(r, "key")
	n := getNovel(id)
	if n == nil {
		http.NotFound(w, r)
		return
	}
	chs := chapters(id, n.UpdateTime)
	idx := -1
	for i, c := range chs {
		if c.Key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		http.NotFound(w, r)
		return
	}
	fillChapterInfo([]*Novel{n})
	text := chapterText(chs[idx])
	var paras []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paras = append(paras, line)
		}
	}
	d := &chapterData{Novel: n, Chapter: chs[idx], Paras: paras, Index: idx, Chapters: chs}
	if idx > 0 {
		d.Prev = &chs[idx-1]
	}
	if idx < len(chs)-1 {
		d.Next = &chs[idx+1]
	}
	bumpHits(id)
	p := basePage(r, fmt.Sprintf("%s_%s-初心小说", chs[idx].Title, n.Title), 4)
	p.Keywords = fmt.Sprintf("%s,%s,%s,%s最新章节,初心小说", n.Title, chs[idx].Title, n.Author, n.Title)
	p.Description = fmt.Sprintf("《%s》%s在线免费阅读，作者%s，初心小说提供最新章节持续更新。", n.Title, chs[idx].Title, n.Author)
	p.Data = d
	render(w, "reader", p)
}

func searchHandler(w http.ResponseWriter, r *http.Request) {
	kw := r.URL.Query().Get("keyword")
	if kw == "" {
		kw = chi.URLParam(r, "keyword")
		if u, err := url.PathUnescape(kw); err == nil {
			kw = u
		}
	}
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	per := 30
	like := "%" + kw + "%"
	where := " AND (n.title LIKE ? OR n.author LIKE ?)"
	total := 0
	var books []*Novel
	if kw != "" {
		total = countNovels(where, like, like)
		books = queryNovels(where, "n.update_time DESC", per, (page-1)*per, like, like)
		fillChapterInfo(books)
	}
	p := basePage(r, kw+"-搜索-初心小说", 0)
	p.Keyword = kw
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	p.Data = &listData{Books: books, Page: page, Pages: pages, Total: total, Keyword: kw,
		BaseURL: "/search.html?keyword=" + url.QueryEscape(kw), Hot: queryNovels("", "n.hits DESC", 5, 0)}
	render(w, "search", p)
}

func otherHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	order := "n.hits DESC"
	title := "排行榜"
	switch q.Get("order") {
	case "hits_day":
		order, title = "n.hits_day DESC", "日排行榜"
	case "hits_week":
		order, title = "n.hits_week DESC", "周排行榜"
	case "hits_month":
		order, title = "n.hits_month DESC", "月排行榜"
	}
	where := " AND n.title<>'捞尸人'"
	if q.Get("over") == "1" {
		where = " AND n.serialize=1 AND n.title<>'捞尸人'"
		title = "完结榜"
	}
	if q.Get("newbook") == "1" {
		order, title = "n.id DESC", "新书榜"
	}
	p := basePage(r, title+"-初心小说", 41)
	p.Data = &listData{Books: queryNovels(where, order, 50, 0), Keyword: title}
	render(w, "rankhits", p)
}

type newsListData struct {
	News []News
	Hot  []*Novel
}

func newsHandler(w http.ResponseWriter, r *http.Request) {
	id := atoi(chi.URLParam(r, "id"))
	for _, n := range queryNews(500, true) {
		if n.ID == id {
			db.Exec("UPDATE ky_news SET hits=hits+1 WHERE id=?", id)
			p := basePage(r, n.Title+"-文章-初心小说", 31)
			p.Data = n
			render(w, "newsdetail", p)
			return
		}
	}
	http.NotFound(w, r)
}

// --- user ---
func loginPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "登录-初心小说", 0)
	p.Data = map[string]string{"Err": r.URL.Query().Get("err")}
	render(w, "login", p)
}
func regPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "注册-初心小说", 0)
	p.Data = map[string]string{"Err": r.URL.Query().Get("err")}
	render(w, "reg", p)
}
func loginPost(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	u, pw := r.FormValue("username"), r.FormValue("password")
	var stored string
	err := db.QueryRow("SELECT password FROM ky_user WHERE username=?", u).Scan(&stored)
	if err != nil || !pwMatch(stored, pw) {
		http.Redirect(w, r, "/user/user/login.html?err=用户名或密码不对", 302)
		return
	}
	setCookie(w, "cx_user", u)
	http.Redirect(w, r, "/", 302)
}
func regPost(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	u, pw := strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	if len([]rune(u)) < 2 || len(pw) < 6 {
		http.Redirect(w, r, "/user/user/reg.html?err=用户名至少2字，密码至少6位", 302)
		return
	}
	if !validEmail(email) {
		http.Redirect(w, r, "/user/user/reg.html?err=请填写正确的邮箱", 302)
		return
	}
	if !verifyRegCode(email, r.FormValue("code")) {
		http.Redirect(w, r, "/user/user/reg.html?err=邮箱验证码不对或已过期，请重新获取", 302)
		return
	}
	now := fmt.Sprintf("%d", timeNow())
	_, err := db.Exec("INSERT INTO ky_user(username,email,password,status,create_time,update_time) VALUES(?,?,?,1,?,?)",
		u, email, pwHash(pw), now, now)
	if err != nil {
		http.Redirect(w, r, "/user/user/reg.html?err=用户名已被占用", 302)
		return
	}
	setCookie(w, "cx_user", u)
	http.Redirect(w, r, "/", 302)
}
func logoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "cx_user", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/", 302)
}
func shelfPage(w http.ResponseWriter, r *http.Request) {
	p := basePage(r, "我的书架-初心小说", 0)
	uid, u := currentUserID(r)
	p.Data = &userData{Username: u, Shelf: serverShelf(uid)}
	render(w, "shelf", p)
}
