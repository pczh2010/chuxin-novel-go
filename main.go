package main

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/go-sql-driver/mysql"
)

var (
	db       *sql.DB
	siteDir  = envOr("SITE_DIR", "/var/www/book.198918.xyz")
	addr     = envOr("ADDR", ":8088")
	secret   = []byte(envOr("SESSION_SECRET", "chuxin-go-dev-secret-change-me"))
	loc, _   = time.LoadLocation("Asia/Shanghai")
	tmpls    = map[string]*template.Template{}
	chapMu   sync.Mutex
	chapCach = map[int]*chapCache{}
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type Novel struct {
	ID, Category, Serialize, Hits, HitsDay, HitsWeek, HitsMonth int
	Recommend, Word, Status, Position                           int
	Title, Author, Pic, Content, Tag, CTitle                    string
	CreateTime, UpdateTime                                      int64
	ChapterTitle, ChapterKey, FirstKey                          string
	ChapterCount                                                int
}

func (n *Novel) URL() string  { return fmt.Sprintf("/novel/%d.html", n.ID) }
func (n *Novel) CURL() string { return fmt.Sprintf("/lists/%d.html", n.Category) }
func (n *Novel) AuthorURL() string {
	return "/author/" + template.URLQueryEscaper(n.Author) + ".html"
}
func (n *Novel) SerializeText() string {
	if n.Serialize == 1 {
		return "已完结"
	}
	return "连载中"
}
func (n *Novel) WordMillion() string { return fmt.Sprintf("%.1f", float64(n.Word)/10000) }
func (n *Novel) Intro() string       { return stripTags(n.Content) }
func (n *Novel) ChapterURL() string {
	if n.ChapterKey == "" {
		return n.URL()
	}
	return fmt.Sprintf("/book/%d/%s.html", n.ID, n.ChapterKey)
}
func (n *Novel) ReaderURL() string {
	if n.FirstKey == "" {
		return n.URL()
	}
	return fmt.Sprintf("/book/%d/%s.html", n.ID, n.FirstKey)
}
func (n *Novel) UpdateText() string { return time.Unix(n.UpdateTime, 0).In(loc).Format("01-02 15:04") }
func (n *Novel) UpdateFull() string {
	return time.Unix(n.UpdateTime, 0).In(loc).Format("2006-01-02 15:04")
}

type Category struct {
	ID, PID, Sort, Status, Type int
	Title                       string
}

func (c *Category) URL() string {
	if c.ID == 36 {
		return "/all.html"
	}
	return fmt.Sprintf("/lists/%d.html", c.ID)
}

type Slider struct {
	ID, Type, Sort, Status int
	Title, Pic, Link       string
}
type Link struct {
	ID, Sort, Status int
	Title, URL       string
}

type Chapter struct {
	Key, Title, Path string
	UpdateTime       int64
	Word, Auto       int
}
type chapCache struct {
	upd      int64
	chapters []Chapter
}

func stripTags(s string) string {
	re := regexp.MustCompile(`<[^>]*>`)
	s = re.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = stripSpacePlaceholders(s)
	return strings.TrimSpace(s)
}

func decodeZlibB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return raw, nil
	}
	defer r.Close()
	return io.ReadAll(r)
}

// chapters returns ordered chapter list for a novel (cached by novel update_time).
func chapters(novelID int, upd int64) []Chapter {
	chapMu.Lock()
	if c, ok := chapCach[novelID]; ok && upd != 0 && c.upd == upd {
		chapMu.Unlock()
		return c.chapters
	}
	chapMu.Unlock()
	var raw sql.NullString
	err := db.QueryRow("SELECT chapter FROM ky_novel_chapter WHERE novel_id=?", novelID).Scan(&raw)
	if err != nil || !raw.Valid {
		return nil
	}
	data, err := decodeZlibB64(raw.String)
	if err != nil {
		// maybe plain JSON
		data = []byte(raw.String)
	}
	chs := parseOrderedChapters(data)
	chapMu.Lock()
	if len(chapCach) > 300 {
		chapCach = map[int]*chapCache{}
	}
	chapCach[novelID] = &chapCache{upd: upd, chapters: chs}
	chapMu.Unlock()
	return chs
}

func parseOrderedChapters(data []byte) []Chapter {
	dec := json.NewDecoder(bytes.NewReader(data))
	t, err := dec.Token()
	if err != nil {
		return nil
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return nil
	}
	var out []Chapter
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			break
		}
		key, _ := kt.(string)
		var v struct {
			Title      string `json:"title"`
			Path       string `json:"path"`
			UpdateTime int64  `json:"update_time"`
			Word       int    `json:"word"`
			Auto       int    `json:"auto"`
		}
		if err := dec.Decode(&v); err != nil {
			break
		}
		p := strings.ReplaceAll(v.Path, "\\", "/")
		out = append(out, Chapter{Key: key, Title: v.Title, Path: p, UpdateTime: v.UpdateTime, Word: v.Word, Auto: v.Auto})
	}
	return out
}

func fillChapterInfo(ns []*Novel) {
	for _, n := range ns {
		chs := chapters(n.ID, n.UpdateTime)
		n.ChapterCount = len(chs)
		if len(chs) > 0 {
			n.FirstKey = chs[0].Key
			last := chs[len(chs)-1]
			n.ChapterKey = last.Key
			n.ChapterTitle = last.Title
		}
	}
}

const novelCols = `n.id,n.category,n.title,IFNULL(n.author,''),IFNULL(n.pic,''),IFNULL(n.content,''),IFNULL(n.tag,''),
n.hits,n.hits_day,n.hits_week,n.hits_month,n.recommend,IFNULL(n.word,0),n.serialize,n.status,n.position,
n.create_time,n.update_time,IFNULL(c.title,'')`

func scanNovels(rows *sql.Rows) []*Novel {
	var out []*Novel
	for rows.Next() {
		n := &Novel{}
		err := rows.Scan(&n.ID, &n.Category, &n.Title, &n.Author, &n.Pic, &n.Content, &n.Tag,
			&n.Hits, &n.HitsDay, &n.HitsWeek, &n.HitsMonth, &n.Recommend, &n.Word, &n.Serialize,
			&n.Status, &n.Position, &n.CreateTime, &n.UpdateTime, &n.CTitle)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

func queryNovels(where, order string, limit, offset int, args ...interface{}) []*Novel {
	if order == "" {
		order = "n.update_time DESC"
	}
	q := fmt.Sprintf("SELECT %s FROM ky_novel n LEFT JOIN ky_category c ON c.id=n.category WHERE n.status=1 %s ORDER BY %s LIMIT %d OFFSET %d",
		novelCols, where, order, limit, offset)
	rows, err := db.Query(q, args...)
	if err != nil {
		log.Println("queryNovels:", err)
		return nil
	}
	defer rows.Close()
	return scanNovels(rows)
}

func countNovels(where string, args ...interface{}) int {
	var c int
	db.QueryRow("SELECT COUNT(*) FROM ky_novel n WHERE n.status=1 "+where, args...).Scan(&c)
	return c
}

func getNovel(id int) *Novel {
	rows, err := db.Query(fmt.Sprintf("SELECT %s FROM ky_novel n LEFT JOIN ky_category c ON c.id=n.category WHERE n.id=?", novelCols), id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ns := scanNovels(rows)
	if len(ns) == 0 {
		return nil
	}
	return ns[0]
}

func categories() []Category {
	rows, err := db.Query("SELECT id,title,pid,sort,status,type FROM ky_category WHERE status=1 ORDER BY pid,sort,id")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		rows.Scan(&c.ID, &c.Title, &c.PID, &c.Sort, &c.Status, &c.Type)
		out = append(out, c)
	}
	return out
}

func sliders(typ int) []Slider {
	rows, err := db.Query("SELECT id,title,type,picpath,IFNULL(link,''),sort,status FROM ky_slider WHERE status=1 AND type=? ORDER BY sort,id", typ)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Slider
	for rows.Next() {
		var s Slider
		rows.Scan(&s.ID, &s.Title, &s.Type, &s.Pic, &s.Link, &s.Sort, &s.Status)
		out = append(out, s)
	}
	return out
}

func links() []Link {
	rows, err := db.Query("SELECT id,title,url,sort,status FROM ky_link WHERE status=1 ORDER BY sort,id")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		rows.Scan(&l.ID, &l.Title, &l.URL, &l.Sort, &l.Status)
		out = append(out, l)
	}
	return out
}

func isMobile(r *http.Request) bool {
	ua := strings.ToLower(r.UserAgent())
	for _, k := range []string{"mobile", "iphone", "android", "ipad", "micromessenger"} {
		if strings.Contains(ua, k) {
			return true
		}
	}
	return false
}

type Page struct {
	Title       string
	Keywords    string
	Description string
	Mobile      bool
	Current     int // nav category id current, -1 home
	Cats        []Category
	SubCats     []Category
	Links       []Link
	User        string
	Data        interface{}
	Keyword     string
}

func (p *Page) TplPath() string {
	if p.Mobile {
		return "/template/home/chuxin_mobile/"
	}
	return "/template/home/chuxin_web/"
}
func (p *Page) NavCats() []Category {
	var out []Category
	for _, c := range p.Cats {
		if c.PID == 0 {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sort < out[j].Sort })
	return out
}

func basePage(r *http.Request, title string, current int) *Page {
	cats := categories()
	var subs []Category
	for _, c := range cats {
		if c.PID == 4 {
			subs = append(subs, c)
		}
	}
	kw := configVal("meta_keywords")
	if len([]rune(kw)) < 10 {
		kw = "初心小说,免费小说,小说阅读,网络小说,玄幻小说,都市小说,仙侠小说,历史小说,科幻小说,完本小说,最新章节"
	}
	desc := configVal("meta_description")
	if len([]rune(desc)) < 20 {
		desc = "初心小说是免费网络小说阅读站，提供玄幻、都市、仙侠、历史、科幻、悬疑等热门小说在线阅读，完本与连载最新章节持续更新，手机电脑均可免费阅读。"
	}
	return &Page{Title: title, Keywords: kw, Description: desc, Mobile: isMobile(r), Current: current, Cats: cats, SubCats: subs,
		Links: links(), User: sessionUser(r)}
}

func render(w http.ResponseWriter, name string, p *Page) {
	t, ok := tmpls[name]
	if !ok {
		http.Error(w, "template missing "+name, 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, p); err != nil {
		log.Println("render", name, err)
	}
}

// --- session (user + admin share signer, different cookie names) ---
func sign(val string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(val))
	return val + "." + hex.EncodeToString(m.Sum(nil))[:32]
}
func unsign(s string) string {
	i := strings.LastIndex(s, ".")
	if i < 0 {
		return ""
	}
	val := s[:i]
	if hmac.Equal([]byte(sign(val)), []byte(s)) {
		return val
	}
	return ""
}
func setCookie(w http.ResponseWriter, name, val string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: sign(val), Path: "/", MaxAge: 86400 * 30, HttpOnly: true})
}
func cookieVal(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return unsign(c.Value)
}
func sessionUser(r *http.Request) string { return cookieVal(r, "cx_user") }
func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// pwHash replicates the original KyxsCMS think_ucenter_md5:
// md5(sha1(password) . key). Admin (ky_member) and user (ky_user)
// passwords in the database are stored with this hash, not plain md5.
func pwHash(s string) string {
	if s == "" {
		return ""
	}
	return md5hex(fmt.Sprintf("%x", sha1.Sum([]byte(s))) + "HXyiyuanhuanlego")
}

// pwMatch accepts the original hash, plus plain md5 for any account
// registered while the Go version stored plain md5.
func pwMatch(stored, pw string) bool {
	return stored == pwHash(pw) || stored == md5hex(pw)
}

// ky_user.recommend 原版是 tinyint(3)，上限127，后台给用户填推荐票超过127就报
// Error 1264 Out of range。扩到 int 与 ky_novel.recommend 一致，启动时自迁移。
func ensureUserRecommendColumn() {
	var field, typ, null, key, def, extra sql.NullString
	err := db.QueryRow("SHOW COLUMNS FROM ky_user LIKE 'recommend'").Scan(&field, &typ, &null, &key, &def, &extra)
	if err != nil {
		log.Println("check ky_user.recommend:", err)
		return
	}
	if strings.HasPrefix(typ.String, "tinyint") || strings.HasPrefix(typ.String, "smallint") {
		if _, err := db.Exec("ALTER TABLE ky_user MODIFY recommend int(11) DEFAULT 0"); err != nil {
			log.Println("widen ky_user.recommend:", err)
		} else {
			log.Println("ky_user.recommend widened from", typ.String, "to int(11)")
		}
	}
}

func bumpHits(id int) {
	go db.Exec("UPDATE ky_novel SET hits=hits+1,hits_day=hits_day+1,hits_week=hits_week+1,hits_month=hits_month+1 WHERE id=?", id)
}

func main() {
	if len(os.Args) > 1 {
		runCollectCommand(os.Args[1:])
		return
	}
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = dsnFromConfig()
	}
	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(20)
	if err := db.Ping(); err != nil {
		log.Fatal("db ping: ", err)
	}
	ensureUserRecommendColumn()
	ensureBuiltinCollectRules()
	initTemplates()
	r := chi.NewRouter()
	r.Get("/", homeHandler)
	r.Get("/lists/{id}.html", listsHandler)
	r.Get("/all.html", allHandler)
	r.Get("/all/order/{order}.html", allHandler)
	r.Get("/novel/{id}.html", novelHandler)
	r.Get("/book/{id}/{key}.html", chapterHandler)
	r.Get("/search.html", searchHandler)
	r.Get("/search/{keyword}.html", searchHandler)
	r.Get("/other/{tpl}.html", otherHandler)
	r.Get("/news/{id}.html", newsHandler)
	r.Get("/user/user/login.html", loginPage)
	r.Get("/user/user/reg.html", regPage)
	r.Get("/user/user/logout.html", logoutHandler)
	r.Post("/user/user/login.html", loginPost)
	r.Post("/user/user/reg.html", regPost)
	r.Post("/user/user/sendcode.html", sendCodePost)
	r.Get("/user/bookshelf/index.html", shelfPage)
	// static from existing site (read-only)
	r.Handle("/template/*", staticHandler())
	r.Handle("/uploads/*", staticHandler())
	r.Handle("/logo.png", staticHandler())
	r.Handle("/favicon.ico", staticHandler())
	r.Handle("/apple-touch-icon.png", staticHandler())
	r.Handle("/icon-192.png", staticHandler())
	r.Handle("/robots.txt", staticHandler())
	adminOrigRoutes(r)
	featureRoutes(r)
	log.Println("chuxin-go listening", addr, "site", siteDir)
	log.Fatal(http.ListenAndServe(addr, r))
}

func dsnFromConfig() string {
	b, err := os.ReadFile(filepath.Join(siteDir, "config", "database.php"))
	if err != nil {
		log.Fatal("read db config: ", err)
	}
	get := func(k string) string {
		re := regexp.MustCompile(`'` + k + `'\s*=>\s*'([^']*)'`)
		m := re.FindSubmatch(b)
		if m == nil {
			return ""
		}
		return string(m[1])
	}
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true",
		get("username"), get("password"), get("hostname"), get("hostport"), get("database"))
}

func staticHandler() http.Handler {
	fs := http.FileServer(http.Dir(siteDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// block traversal / config leakage
		p := filepath.Clean(r.URL.Path)
		if strings.HasPrefix(p, "/config") || strings.HasPrefix(p, "/runtime") || strings.HasPrefix(p, "/application") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		fs.ServeHTTP(w, r)
	})
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
