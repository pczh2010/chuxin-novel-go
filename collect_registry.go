package main

// 写死采集器登记表（2026-12-23）：80电子书/手机看书/全本同人/破万卷/八零电子书
// 是代码内采集器，不走 ky_collect 通用规则引擎。此前它们没登记进 ky_collect，
// 后台「采集规则」只看得见速读谷两条（id1 完结/id2 最新），手动采集也无从触发。
// 这里把现行在跑的五个源登记进 ky_collect（启动自迁移，幂等），后台手动触发
// 按标题分发到各自采集器，新入库书籍 collect_id 写对应规则 id。
// 登记行只承载名称/站点/采集时间，rule 等通用引擎字段留空——分发层拦截，
// 绝不让 collectByRule 拿空规则误跑。

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

type builtinCollector struct {
	key   string // 子命令/日志标识
	title string // ky_collect.title，后台列表显示名，也是分发匹配键
	base  string // 源站根地址，写 source_url
	// reurlDomain 用于存量书 collect_id 回填匹配
	reurlDomain string
	// 手动触发一轮的量（与 cron 每小时限量同级，避免后台点一次大批采集）
	manualLimit, manualPages int
	run                      func(limitNew, maxPages int)
}

func builtinCollectors() []builtinCollector {
	return []builtinCollector{
		{key: "txt808", title: "80电子书（txt808.cc）", base: "https://www.txt808.cc",
			reurlDomain: "txt808.cc", manualLimit: 5, manualPages: 3,
			run: func(limitNew, maxPages int) { collectTxt808(limitNew, maxPages) }},
		{key: "sjks", title: "手机看书（sjks88.com）", base: "https://www.sjks88.com",
			reurlDomain: "sjks88.com", manualLimit: 5, manualPages: 3,
			run: func(limitNew, maxPages int) { collectEmpire("sjks", limitNew, maxPages) }},
		{key: "qbtr", title: "全本同人（qbtr.org）", base: "https://www.qbtr.org",
			reurlDomain: "qbtr.org", manualLimit: 5, manualPages: 3,
			run: func(limitNew, maxPages int) { collectEmpire("qbtr", limitNew, maxPages) }},
		{key: "powan", title: "破万卷（powanjuan.cc）", base: "https://www.powanjuan.cc",
			reurlDomain: "powanjuan.cc", manualLimit: 5, manualPages: 3,
			run: func(limitNew, maxPages int) { collectTxtSite("powan", limitNew, maxPages) }},
		{key: "txt80", title: "八零电子书（txt80.cc）", base: "https://www.txt80.cc",
			reurlDomain: "txt80.cc", manualLimit: 5, manualPages: 3,
			run: func(limitNew, maxPages int) { collectTxtSite("txt80", limitNew, maxPages) }},
	}
}

var (
	builtinIDMu    sync.Mutex
	builtinIDCache = map[string]int64{}
	builtinRunMu   sync.Mutex
	builtinRunning = map[string]bool{}
)

// builtinCollectID 返回某写死采集器在 ky_collect 的规则 id（未登记返回 0）。
func builtinCollectID(key string) int64 {
	builtinIDMu.Lock()
	defer builtinIDMu.Unlock()
	if id, ok := builtinIDCache[key]; ok && id > 0 {
		return id
	}
	for _, bc := range builtinCollectors() {
		if bc.key != key {
			continue
		}
		var id int64
		if err := db.QueryRow("SELECT id FROM ky_collect WHERE title=? ORDER BY id ASC LIMIT 1", bc.title).Scan(&id); err == nil {
			builtinIDCache[key] = id
			return id
		}
		return 0
	}
	return 0
}

// builtinByRuleID 按 ky_collect id 反查写死采集器；不是写死源返回 nil。
func builtinByRuleID(ruleID int64) *builtinCollector {
	var title string
	if err := db.QueryRow("SELECT title FROM ky_collect WHERE id=?", ruleID).Scan(&title); err != nil {
		return nil
	}
	for _, bc := range builtinCollectors() {
		if bc.title == title {
			b := bc
			return &b
		}
	}
	return nil
}

// ensureBuiltinCollectRules 把五个写死源登记进 ky_collect（幂等），并回填
// 存量书 collect_id（只动 collect_id=0 且 reurl 域名对得上的行）。
// INSERT 按 SHOW COLUMNS 动态拼列，未知列填类型零值，兼容原版表结构差异。
func ensureBuiltinCollectRules() {
	cols, err := collectTableColumns()
	if err != nil {
		log.Println("ensure collect rules: columns:", err)
		return
	}
	now := time.Now().Unix()
	for _, bc := range builtinCollectors() {
		var id int64
		err := db.QueryRow("SELECT id FROM ky_collect WHERE title=? ORDER BY id ASC LIMIT 1", bc.title).Scan(&id)
		if err == nil && id > 0 {
			continue
		}
		vals := map[string]interface{}{
			"title": bc.title, "type": "novel",
			"source_url": bc.base + "/", "url_complete": 1,
			"charset": "utf-8", "relation_url": "[]", "rule": "{}",
			"category_equivalents": "[]", "pic_local": 1, "update": 1,
			"create_time": now, "update_time": now, "collect_time": 0,
		}
		var names, marks []string
		var args []interface{}
		for _, c := range cols {
			if c.name == "id" {
				continue
			}
			v, ok := vals[c.name]
			if !ok {
				v = c.zero
			}
			names = append(names, "`"+c.name+"`")
			marks = append(marks, "?")
			args = append(args, v)
		}
		res, err := db.Exec(fmt.Sprintf("INSERT INTO ky_collect(%s) VALUES(%s)",
			strings.Join(names, ","), strings.Join(marks, ",")), args...)
		if err != nil {
			log.Printf("ensure collect rule %s: %v", bc.title, err)
			continue
		}
		id, _ = res.LastInsertId()
		log.Printf("collect rule registered: id=%d %s", id, bc.title)
	}
	// 存量回填：来源域名明确、collect_id 还是 0 的书，归到对应规则
	for _, bc := range builtinCollectors() {
		id := builtinCollectID(bc.key)
		if id == 0 {
			continue
		}
		res, err := db.Exec(`UPDATE ky_novel_chapter nc JOIN ky_novel n ON n.id=nc.novel_id
			SET nc.collect_id=? WHERE nc.collect_id=0 AND n.reurl LIKE ?`,
			id, "%"+bc.reurlDomain+"%")
		if err != nil {
			log.Printf("backfill collect_id %s: %v", bc.key, err)
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("backfill collect_id %s rule=%d books=%d", bc.key, id, n)
		}
	}
}

type collectColumn struct {
	name string
	zero interface{}
}

func collectTableColumns() ([]collectColumn, error) {
	rows, err := db.Query("SHOW COLUMNS FROM ky_collect")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []collectColumn
	for rows.Next() {
		var field, typ, null, key, extra string
		var def *string
		if err := rows.Scan(&field, &typ, &null, &key, &def, &extra); err != nil {
			return nil, err
		}
		zero := interface{}("")
		if strings.Contains(typ, "int") || strings.Contains(typ, "decimal") ||
			strings.Contains(typ, "float") || strings.Contains(typ, "double") {
			zero = 0
		}
		cols = append(cols, collectColumn{name: field, zero: zero})
	}
	return cols, rows.Err()
}

// touchCollectRule 更新规则的采集时间（cron 与手动触发都走这里留痕）。
func touchCollectRule(key string) {
	if id := builtinCollectID(key); id > 0 {
		db.Exec("UPDATE ky_collect SET collect_time=? WHERE id=?", time.Now().Unix(), id)
	}
}

// runBuiltinCollector 后台手动触发入口：防重入，跑一轮手动量，更新采集时间。
// 返回 false 表示同源已在跑（collect_thread 轮询重复调用时直接报完成）。
func runBuiltinCollector(bc *builtinCollector) bool {
	builtinRunMu.Lock()
	if builtinRunning[bc.key] {
		builtinRunMu.Unlock()
		return false
	}
	builtinRunning[bc.key] = true
	builtinRunMu.Unlock()
	go func() {
		defer func() {
			builtinRunMu.Lock()
			delete(builtinRunning, bc.key)
			builtinRunMu.Unlock()
		}()
		clog("[manual] %s start limit=%d pages=%d", bc.key, bc.manualLimit, bc.manualPages)
		touchCollectRule(bc.key)
		bc.run(bc.manualLimit, bc.manualPages)
		touchCollectRule(bc.key)
		clog("[manual] %s done", bc.key)
	}()
	return true
}
