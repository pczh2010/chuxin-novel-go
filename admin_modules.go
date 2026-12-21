package main

import (
	"compress/gzip"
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
)

// generic save: form fields that are table columns (original models
// allowField(true)); position[] summed; json[...] packed; rule[...] packed.
func tableColumns(table string) map[string]bool {
	rows := queryRows("SELECT column_name AS c FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=?", "ky_"+table)
	out := map[string]bool{}
	for _, r := range rows {
		out[toStr(r["c"])] = true
	}
	return out
}

func saveRow(table string, r *http.Request, extra map[string]interface{}) (int64, error) {
	r.ParseForm()
	cols := tableColumns(table)
	data := map[string]interface{}{}
	for k, vs := range r.Form {
		if k == "id" || k == "repassword" || k == "oldpassword" {
			continue
		}
		if k == "position[]" || k == "position" {
			sum := 0
			for _, v := range vs {
				sum += atoi(v)
			}
			if cols["position"] {
				data["position"] = sum
			}
			continue
		}
		if strings.HasPrefix(k, "json[") {
			continue
		}
		if strings.HasPrefix(k, "rule[") || strings.HasPrefix(k, "config[") {
			continue
		}
		if cols[k] && len(vs) > 0 {
			data[k] = vs[0]
		}
	}
	// json[...] pack (user_group)
	jsonData := map[string]string{}
	for k, vs := range r.Form {
		if strings.HasPrefix(k, "json[") && strings.HasSuffix(k, "]") && len(vs) > 0 {
			jsonData[k[5:len(k)-1]] = vs[0]
		}
	}
	if len(jsonData) > 0 && cols["json"] {
		b, _ := json.Marshal(jsonData)
		data["json"] = string(b)
	}
	// rule[idx][field] pack (collect)
	ruleData := map[string]map[string]string{}
	ruleRe := regexp.MustCompile(`^rule\[([^\]]+)\]\[([^\]]+)\]$`)
	for k, vs := range r.Form {
		if m := ruleRe.FindStringSubmatch(k); m != nil && len(vs) > 0 {
			if ruleData[m[1]] == nil {
				ruleData[m[1]] = map[string]string{}
			}
			ruleData[m[1]][m[2]] = vs[0]
		}
	}
	if len(ruleData) > 0 && cols["rule"] {
		b, _ := json.Marshal(ruleData)
		data["rule"] = string(b)
	}
	for k, v := range extra {
		data[k] = v
	}
	id := int64(atoi(r.FormValue("id")))
	now := timeNow()
	if cols["update_time"] {
		data["update_time"] = now
	}
	if id == 0 && cols["create_time"] {
		data["create_time"] = now
	}
	if len(data) == 0 {
		return id, fmt.Errorf("没有数据")
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if id > 0 {
		sets := make([]string, len(keys))
		args := make([]interface{}, 0, len(keys)+1)
		for i, k := range keys {
			sets[i] = "`" + k + "`=?"
			args = append(args, data[k])
		}
		args = append(args, id)
		_, err := db.Exec(fmt.Sprintf("UPDATE ky_%s SET %s WHERE id=?", table, strings.Join(sets, ",")), args...)
		return id, err
	}
	ph := make([]string, len(keys))
	args := make([]interface{}, len(keys))
	for i, k := range keys {
		ph[i] = "?"
		args[i] = data[k]
	}
	res, err := db.Exec(fmt.Sprintf("INSERT INTO ky_%s(`%s`) VALUES(%s)", table, strings.Join(keys, "`,`"), strings.Join(ph, ",")), args...)
	if err != nil {
		return 0, err
	}
	nid, _ := res.LastInsertId()
	return nid, nil
}

func delRows(table string, r *http.Request) error {
	r.ParseForm()
	var ids []string
	for _, v := range r.Form["id"] {
		for _, s := range strings.Split(v, ",") {
			if atoi(s) > 0 {
				ids = append(ids, strconv.Itoa(atoi(s)))
			}
		}
	}
	if q := r.URL.Query().Get("id"); q != "" && len(ids) == 0 {
		for _, s := range strings.Split(q, ",") {
			if atoi(s) > 0 {
				ids = append(ids, strconv.Itoa(atoi(s)))
			}
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("请选择要操作的数据!")
	}
	_, err := db.Exec(fmt.Sprintf("DELETE FROM ky_%s WHERE id IN (%s)", table, strings.Join(ids, ",")))
	return err
}

func toggleStatus(table string, r *http.Request) {
	id := atoi(r.URL.Query().Get("id"))
	row := getRow(table, int64(id))
	st := 1
	if toInt(row["status"]) == 1 {
		st = 0
	}
	db.Exec(fmt.Sprintf("UPDATE ky_%s SET status=? WHERE id=?", table), st, id)
}

type moduleSpec struct {
	table     string
	listTitle string
	editTitle string
	addTitle  string
	order     string
}

var modules = map[string]moduleSpec{
	"slider":     {"slider", "幻灯列表", "修改幻灯", "添加幻灯", "sort ASC,id ASC"},
	"category":   {"category", "栏目列表", "修改栏目", "添加栏目", "pid ASC,sort ASC,id ASC"},
	"link":       {"link", "友情链接列表", "修改友情链接", "添加友情链接", "sort ASC,id ASC"},
	"route":      {"route", "路由列表", "修改路由", "添加路由", "id ASC"},
	"user":       {"user", "用户列表", "修改用户", "添加用户", "id DESC"},
	"user_group": {"user_group", "用户组列表", "修改用户组", "添加用户组", "id ASC"},
	"member":     {"member", "管理员列表", "修改管理员", "添加管理员", "id ASC"},
	"collect":    {"collect", "采集列表", "修改采集", "添加采集", "id ASC"},
	"template":   {"template", "模版列表", "修改模版", "模版添加", "id ASC"},
	"addons":     {"addons", "插件列表", "设置插件", "添加插件", "sort ASC,id ASC"},
	"log":        {"log", "操作日志", "操作日志", "操作日志", "id DESC"},
	"comment":    {"comment", "评论列表", "修改评论", "添加评论", "up DESC,id DESC"},
}

func adminModule(w http.ResponseWriter, r *http.Request, ctrl, action string) {
	// special controllers first
	switch ctrl {
	case "config":
		adminConfig(w, r, action)
		return
	case "database":
		adminDatabase(w, r, action)
		return
	case "delcache":
		adminDelcache(w, r, action)
		return
	case "tool":
		adminTool(w, r, action)
		return
	case "novel", "news":
		adminDocument(w, r, ctrl, action)
		return
	case "novel_chapter":
		adminChapter(w, r, action)
		return
	case "upload":
		adminUpload(w, r, action)
		return
	case "ueditor":
		adminUeditor(w, r, action)
		return
	}
	spec, ok := modules[ctrl]
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := thinkData(r)
	id := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "index":
		data["meta_title"] = spec.listTitle
		switch ctrl {
		case "category":
			data["list"] = categoryTree(0, true)
		case "comment":
			adminCommentIndex(w, r, data)
			return
		case "log":
			data["list"] = paginate(r, data, "SELECT COUNT(*) FROM ky_member_log",
				"SELECT l.*,m.username FROM ky_member_log l LEFT JOIN ky_member m ON m.id=l.member_id ORDER BY l.id DESC")
			for _, row := range data["list"].([]Row) {
				row["type_text"] = map[string]string{"GET": "查看", "POST": "提交"}[toStr(row["method"])]
			}
		case "route":
			data["list"] = paginate(r, data, "SELECT COUNT(*) FROM ky_route WHERE display=1",
				"SELECT * FROM ky_route WHERE display=1 ORDER BY id ASC")
		case "user":
			where, args := userFilter(r)
			data["list"] = paginate(r, data, "SELECT COUNT(*) FROM ky_user WHERE 1=1"+where,
				"SELECT * FROM ky_user WHERE 1=1"+where+" ORDER BY id DESC", args...)
		case "collect":
			list := paginate(r, data, "SELECT COUNT(*) FROM ky_collect", "SELECT * FROM ky_collect ORDER BY id ASC")
			for _, row := range list {
				row["type_text"] = map[string]string{"novel": "小说", "news": "文章"}[toStr(row["type"])]
			}
			data["list"] = list
		case "addons":
			list := paginate(r, data, "SELECT COUNT(*) FROM ky_addons", "SELECT * FROM ky_addons ORDER BY sort ASC,id ASC")
			for _, row := range list {
				row["has_config"] = toStr(row["name"]) == "SendEmail"
			}
			data["list"] = list
		case "template":
			data["list"] = paginate(r, data, "SELECT COUNT(*) FROM ky_template", "SELECT * FROM ky_template ORDER BY id ASC")
		default:
			data["list"] = paginate(r, data, fmt.Sprintf("SELECT COUNT(*) FROM ky_%s", spec.table),
				fmt.Sprintf("SELECT * FROM ky_%s ORDER BY %s", spec.table, spec.order))
		}
		renderOrig(w, ctrl+"/index", data)
	case "add", "edit":
		if r.Method == http.MethodPost {
			extra := map[string]interface{}{}
			if ctrl == "user" || ctrl == "member" {
				if pw := r.FormValue("password"); pw != "" {
					extra["password"] = pwHash(pw)
				}
			}
			if ctrl == "member" && action == "add" {
				if r.FormValue("password") != r.FormValue("repassword") {
					adminError(w, "密码和重复密码不一致！")
					return
				}
				var exists int
				db.QueryRow("SELECT COUNT(*) FROM ky_member WHERE username=?", r.FormValue("username")).Scan(&exists)
				if exists > 0 {
					adminError(w, "用户名已被占用！")
					return
				}
				extra["status"] = 1
			}
			// user edit: password handled separately in original
			if ctrl == "user" && action == "edit" {
				delete(extra, "password")
			}
			if _, err := saveRow(spec.table, r, extra); err != nil {
				adminError(w, err.Error())
				return
			}
			msg := spec.editTitle + "成功！"
			if action == "add" {
				msg = spec.addTitle + "成功！"
			}
			adminSuccess(w, msg, "/admin/"+ctrl+"/index.html")
			return
		}
		data["meta_title"] = spec.editTitle
		if action == "add" {
			data["meta_title"] = spec.addTitle
		}
		info := Row{}
		if action == "edit" && id > 0 {
			info = getRow(spec.table, id)
		}
		// user_group json unpack
		if ctrl == "user_group" {
			j := map[string]interface{}{}
			json.Unmarshal([]byte(toStr(info["json"])), &j)
			for k, v := range j {
				if str, ok := v.(string); ok {
					if n, err := strconv.ParseInt(str, 10, 64); err == nil {
						j[k] = n
					}
				}
			}
			info["json"] = j
		}
		if ctrl == "collect" {
			// rule json for laytpl data
			var rule interface{}
			json.Unmarshal([]byte(toStr(info["rule"])), &rule)
			info["rule_obj"] = rule
			data["field"] = collectFieldData()
		}
		data["info"] = info
		if ctrl == "category" {
			pid := toInt(info["pid"])
			if action == "add" {
				pid = int64(atoi(r.URL.Query().Get("pid")))
			}
			data["pid"] = pid
			if pid > 0 {
				data["category"] = getRow("category", pid)
			} else {
				data["category"] = Row{}
			}
		}
		view := ctrl + "/edit"
		if ctrl == "member" && action == "add" {
			view = "member/add"
		}
		if ctrl == "template" && action == "add" {
			adminTemplateAdd(w, r, data)
			return
		}
		renderOrig(w, view, data)
	case "del":
		if ctrl == "log" {
			db.Exec("DELETE FROM ky_member_log WHERE time<?", timeNow()-7*86400)
			adminSuccess(w, "删除成功", "")
			return
		}
		if ctrl == "template" {
			adminTemplateDel(w, r)
			return
		}
		if err := delRows(spec.table, r); err != nil {
			adminError(w, err.Error())
			return
		}
		adminSuccess(w, "删除成功", "")
	case "status":
		toggleStatus(spec.table, r)
		adminSuccess(w, "状态修改成功！", "")
	case "password":
		if ctrl == "member" {
			adminMemberPassword(w, r, data)
			return
		}
		if ctrl == "user" {
			r.ParseForm()
			if pw := r.FormValue("password"); pw != "" {
				db.Exec("UPDATE ky_user SET password=? WHERE id=?", pwHash(pw), id)
			}
			adminSuccess(w, "用户密码修改成功！", "/admin/user/index.html")
			return
		}
		http.NotFound(w, r)
	case "operate": // category move/merge
		adminCategoryOperate(w, r, data)
	case "terms", "source", "relation", "field_category", "field_replace", "test", "alone", "collect", "collect_thread", "collect_continuation", "del_data":
		if ctrl == "collect" {
			adminCollectAction(w, r, action, data)
			return
		}
		http.NotFound(w, r)
	case "config", "install", "uninstall":
		if ctrl == "addons" {
			adminAddonsAction(w, r, action, data)
			return
		}
		http.NotFound(w, r)
	case "lists", "select_template", "set_default", "tag":
		if ctrl == "template" {
			adminTemplateAction(w, r, action, data)
			return
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

func userFilter(r *http.Request) (string, []interface{}) {
	where := ""
	var args []interface{}
	if s := r.URL.Query().Get("status"); s != "" {
		where += " AND status=?"
		args = append(args, atoi(s))
	}
	if kw := r.FormValue("keywords"); kw != "" {
		where += " AND (username LIKE ? OR email LIKE ?)"
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}
	return where, args
}

func adminMemberPassword(w http.ResponseWriter, r *http.Request, data Row) {
	id := int64(atoi(r.URL.Query().Get("id")))
	if r.Method == http.MethodPost {
		r.ParseForm()
		if id == 0 {
			id = int64(atoi(r.FormValue("id")))
		}
		old, pw, re := r.FormValue("oldpassword"), r.FormValue("password"), r.FormValue("repassword")
		row := getRow("member", id)
		if old != "" && !pwMatch(toStr(row["password"]), old) {
			adminError(w, "原密码错误！")
			return
		}
		if pw != re {
			adminError(w, "密码和重复密码不一致！")
			return
		}
		db.Exec("UPDATE ky_member SET password=? WHERE id=?", pwHash(pw), id)
		adminSuccess(w, "修改密码成功！", "/admin/member/index.html")
		return
	}
	data["meta_title"] = "修改密码"
	data["username"] = toStr(getRow("member", id)["username"])
	data["id"] = id
	renderOrig(w, "member/password", data)
}

func adminCategoryOperate(w http.ResponseWriter, r *http.Request, data Row) {
	typ := r.URL.Query().Get("type")
	if typ == "" {
		typ = "move"
	}
	if r.Method == http.MethodPost {
		r.ParseForm()
		from := atoi(r.FormValue("from"))
		to := atoi(r.FormValue("to"))
		if from == 0 || to == 0 {
			// form field names vary; take first two numeric values
			var nums []int
			for _, vs := range r.Form {
				for _, v := range vs {
					if atoi(v) > 0 {
						nums = append(nums, atoi(v))
					}
				}
			}
			if len(nums) >= 2 {
				from, to = nums[0], nums[1]
			}
		}
		if typ == "merge" {
			db.Exec("UPDATE ky_novel SET category=? WHERE category=?", to, from)
			db.Exec("UPDATE ky_news SET category=? WHERE category=?", to, from)
			db.Exec("DELETE FROM ky_category WHERE id=?", from)
			adminSuccess(w, "合并成功！", "/admin/category/index.html")
		} else {
			db.Exec("UPDATE ky_category SET pid=? WHERE id=?", to, from)
			adminSuccess(w, "移动成功！", "/admin/category/index.html")
		}
		return
	}
	data["meta_title"] = map[string]string{"move": "移动栏目", "merge": "合并栏目"}[typ]
	data["type"] = typ
	data["list"] = categoryTree(0, true)
	data["category"] = categoryTree(0, true)
	renderOrig(w, "category/operate", data)
}

func adminCommentIndex(w http.ResponseWriter, r *http.Request, data Row) {
	typ := r.URL.Query().Get("type")
	if typ == "" {
		typ = "novel"
	}
	where := "WHERE type=?"
	args := []interface{}{typ}
	if id := r.URL.Query().Get("id"); id != "" {
		where += " AND mid=?"
		args = append(args, atoi(id))
	}
	list := paginate(r, data, "SELECT COUNT(*) FROM ky_comment "+where+" AND pid=0",
		"SELECT * FROM ky_comment "+where+" AND pid=0 ORDER BY up DESC,id DESC", args...)
	for _, c := range list {
		c["user"] = getRow("user", toInt(c["uid"]))
		c["title"] = toStr(getRow(typ, toInt(c["mid"]))["title"])
		children := queryRows("SELECT * FROM ky_comment WHERE pid=? ORDER BY id ASC", toInt(c["id"]))
		for _, ch := range children {
			ch["user"] = getRow("user", toInt(ch["uid"]))
			ch["child"] = []Row{}
		}
		c["child"] = children
	}
	data["tree"] = list
	data["meta_title"] = "评论列表"
	renderOrig(w, "comment/index", data)
}

// novel / news documents
func adminDocument(w http.ResponseWriter, r *http.Request, ctrl, action string) {
	table := ctrl // novel or news
	catType := 0
	if ctrl == "news" {
		catType = 1
	}
	data := thinkData(r)
	id := int64(atoi(r.URL.Query().Get("id")))
	switch action {
	case "index", "open":
		where := "WHERE 1=1"
		var args []interface{}
		if ctrl == "novel" {
			where += " AND sole>1"
		}
		if v := r.URL.Query().Get("category"); v != "" {
			where += " AND category=?"
			args = append(args, atoi(v))
		}
		if v := r.URL.Query().Get("position"); v != "" {
			where += " AND position&?>0"
			args = append(args, atoi(v))
		}
		if v := r.URL.Query().Get("serialize"); v != "" && ctrl == "novel" {
			where += " AND serialize=?"
			args = append(args, atoi(v))
		}
		if v := r.URL.Query().Get("status"); v != "" {
			where += " AND status=?"
			args = append(args, atoi(v))
		}
		if kw := r.FormValue("keywords"); kw != "" {
			if ctrl == "novel" {
				where += " AND (title LIKE ? OR author LIKE ?)"
				args = append(args, "%"+kw+"%", "%"+kw+"%")
			} else {
				where += " AND title LIKE ?"
				args = append(args, "%"+kw+"%")
			}
		}
		order := r.URL.Query().Get("order")
		if !regexp.MustCompile(`^(update_time|id|hits|hits_month|hits_week|hits_day) (desc|asc)$`).MatchString(order) {
			order = "update_time desc"
		}
		list := paginate(r, data, fmt.Sprintf("SELECT COUNT(*) FROM ky_%s %s", table, where),
			fmt.Sprintf("SELECT * FROM ky_%s %s ORDER BY %s", table, where, order), args...)
		for _, row := range list {
			row["category_text"] = categoryTitle(toInt(row["category"]))
			if ctrl == "novel" {
				if toInt(row["serialize"]) == 1 {
					row["serialize_text"] = "完结"
				} else {
					row["serialize_text"] = "连载"
				}
				// source collect title
				var ct string
				db.QueryRow("SELECT c.title FROM ky_novel_chapter nc LEFT JOIN ky_collect c ON c.id=nc.collect_id WHERE nc.novel_id=?", toInt(row["id"])).Scan(&ct)
				row["collect"] = Row{"title": ct}
			}
			var cc int
			db.QueryRow("SELECT COUNT(*) FROM ky_comment WHERE type=? AND mid=? AND pid=0", table, toInt(row["id"])).Scan(&cc)
			row["comment_count"] = cc
		}
		data["list"] = list
		data["category"] = categoryTree(catType, false)
		data["meta_title"] = map[string]string{"novel": "小说列表", "news": "文章列表"}[ctrl]
		if action == "open" {
			data["meta_title"] = map[string]string{"novel": "小说选择列表", "news": "文章选择列表"}[ctrl]
			renderOrig(w, ctrl+"/open", data)
			return
		}
		renderOrig(w, ctrl+"/index", data)
	case "add", "edit":
		if r.Method == http.MethodPost {
			if _, err := saveRow(table, r, nil); err != nil {
				adminError(w, err.Error())
				return
			}
			adminSuccess(w, map[string]string{"novel": "小说", "news": "文章"}[ctrl]+"保存成功！", "/admin/"+ctrl+"/index.html")
			return
		}
		data["info"] = Row{}
		if action == "edit" && id > 0 {
			data["info"] = getRow(table, id)
		}
		data["category"] = categoryTree(catType, false)
		data["meta_title"] = map[string]string{"novel": "修改小说", "news": "修改文章"}[ctrl]
		if action == "add" {
			data["meta_title"] = map[string]string{"novel": "添加小说", "news": "添加文章"}[ctrl]
		}
		renderOrig(w, ctrl+"/edit", data)
	case "position":
		if r.Method == http.MethodPost {
			r.ParseForm()
			sum := 0
			for _, v := range r.Form["position[]"] {
				sum += atoi(v)
			}
			for _, v := range r.Form["position"] {
				sum += atoi(v)
			}
			pid := id
			if pid == 0 {
				pid = int64(atoi(r.FormValue("id")))
			}
			db.Exec(fmt.Sprintf("UPDATE ky_%s SET position=? WHERE id=?", table), sum, pid)
			adminSuccess(w, "推荐修改成功！", "/admin/"+ctrl+"/index.html")
			return
		}
		data["info"] = getRow(table, id)
		data["meta_title"] = "推荐"
		renderOrig(w, ctrl+"/position", data)
	case "category":
		if r.Method == http.MethodPost {
			r.ParseForm()
			cat := atoi(r.FormValue("category"))
			var ids []string
			for _, v := range r.Form["id"] {
				for _, s := range strings.Split(v, ",") {
					if atoi(s) > 0 {
						ids = append(ids, strconv.Itoa(atoi(s)))
					}
				}
			}
			if cat > 0 && len(ids) > 0 {
				db.Exec(fmt.Sprintf("UPDATE ky_%s SET category=? WHERE id IN (%s)", table, strings.Join(ids, ",")), cat)
			}
			adminSuccess(w, "分类修改成功！", "/admin/"+ctrl+"/index.html")
			return
		}
		data["category"] = categoryTree(catType, false)
		renderOrig(w, ctrl+"/category", data)
	case "del":
		// original deletes row + chapters/bookshelf/comments (novel)
		r.ParseForm()
		var ids []string
		for _, v := range append(r.Form["id"], r.URL.Query().Get("id")) {
			for _, s := range strings.Split(v, ",") {
				if atoi(s) > 0 {
					ids = append(ids, strconv.Itoa(atoi(s)))
				}
			}
		}
		if len(ids) == 0 {
			adminError(w, "请选择要操作的数据!")
			return
		}
		in := strings.Join(ids, ",")
		db.Exec(fmt.Sprintf("DELETE FROM ky_%s WHERE id IN (%s)", table, in))
		if ctrl == "novel" {
			db.Exec(fmt.Sprintf("DELETE FROM ky_novel_chapter WHERE novel_id IN (%s)", in))
			db.Exec(fmt.Sprintf("DELETE FROM ky_bookshelf WHERE novel_id IN (%s)", in))
		}
		db.Exec(fmt.Sprintf("DELETE FROM ky_comment WHERE type='%s' AND mid IN (%s)", table, in))
		adminSuccess(w, "删除成功", "")
	case "status":
		toggleStatus(table, r)
		adminSuccess(w, "状态修改成功！", "")
	default:
		http.NotFound(w, r)
	}
}

func adminConfig(w http.ResponseWriter, r *http.Request, action string) {
	data := thinkData(r)
	if action == "save" {
		r.ParseForm()
		for k, vs := range r.Form {
			if strings.HasPrefix(k, "config[") && strings.HasSuffix(k, "]") {
				name := k[7 : len(k)-1]
				db.Exec("UPDATE ky_config SET value=? WHERE name=?", strings.Join(vs, ","), name)
			}
		}
		adminSuccess(w, "保存成功！", "")
		return
	}
	id := atoi(r.URL.Query().Get("id"))
	if id == 0 {
		id = 1
	}
	// union collect settings (group 7) are a dead module
	if id == 7 {
		http.NotFound(w, r)
		return
	}
	list := queryRows("SELECT id,name,title,extra,value,remark,type FROM ky_config WHERE `group`=? AND display=1 ORDER BY sort ASC,id ASC", id)
	data["list"] = list
	data["id"] = id
	data["meta_title"] = "系统设置"
	renderOrig(w, "config/index", data)
}

func adminDelcache(w http.ResponseWriter, r *http.Request, action string) {
	data := thinkData(r)
	if action == "del" {
		// Go version has no Think cache files; clear chapter cache
		chapMu.Lock()
		chapCach = map[int]*chapCache{}
		chapMu.Unlock()
		adminSuccess(w, "缓存清除成功！", "")
		return
	}
	data["meta_title"] = "清除缓存"
	renderOrig(w, "delcache/index", data)
}

var _ = io.EOF
var _ = gzip.NewWriter
var _ = os.Getenv
var _ = filepath.Join
