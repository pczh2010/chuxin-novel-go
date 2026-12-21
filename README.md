# 初心小说站 Go 版

![初心小说站首页](assets/preview.png)

初心小说站（https://book.198918.xyz）的 Go 重写版，2026-12-21 正式替换原站上线。

## 来处

- 原站：狂雨小说 CMS（KyxsCMS，ThinkPHP + PHP 7.4 + MariaDB），2026-12-19 上线。
- 本仓库：同一站点的 Go 重写。**有效功能与原站一致**（前台、后台、采集），
  无效模块清除（联盟、数据联盟、采集联盟、模板市场、成人单独分类等不带入）。
- 数据与网址兼容：共用原 MariaDB 库 `kybook`（表前缀 `ky_`）与正文目录
  `runtime/txt/`（一章一文件，`base64(gzcompress(UTF-8))`），书 id、章节 key、
  URL 结构（`/novel/{id}.html`、`/book/{id}/{key}.html`、`/lists/{id}.html` 等）不变，
  切换零数据迁移。旧预览前缀 `/go-preview/` 已 301 回根路径。
- 原狂雨 PHP 整站代码+配置已打包备份（服务器 `/opt/chuxin/backups/` 与本地各一份，
  不含正文与数据库），PHP-FPM 已停用禁用，站内仅保留 Go 依赖的
  `config/database.php`（读数据库连接）、`template/` 静态资源、`uploads/`、`runtime/txt/`。

## 新版与旧版对比

| | 旧版（狂雨 CMS） | 新版（本仓库） |
|---|---|---|
| 语言/框架 | PHP 7.4（已停更）+ ThinkPHP 老框架，341 个 PHP 文件 | Go 标准库 `net/http` + chi 路由 + `html/template`，单二进制 |
| 模块 | 联盟/采集联盟/模板市场等失效模块与框架层死代码，删一个算一个 | 无效模块彻底没有；只留实际在用的功能 |
| 后台菜单 | 103 项（插件/升级/Ueditor 等大量用不上） | 十来项：概览/采集状态、书管理、分类、轮播、友情链接、用户、评论、文章、采集管理、管理员登录 |
| 内存 | PHP-FPM 多进程，常驻数十 MB 起 | 单进程约 18–21 MB（2026-12-21 实测 RSS 约 17.7 MB） |
| 采集 | `/opt/chuxin/` 下约 1645 行 PHP 脚本 + cron | 同一二进制子命令（见下），cron 参数/限速/入库格式与原 PHP 一致 |
| 数据兼容 | MariaDB `kybook` + `runtime/txt/` 正文文件 | 原样共用同一库、同一正文目录与编码，网址不变，可秒回滚 |
| 部署 | nginx + PHP-FPM + 站点整目录 | systemd 常驻单文件，nginx 反代 127.0.0.1:8088 |
| 维护 | ThinkPHP 老代码，改一处怕一处；升级 PHP 大概率崩 | 自研代码全可控，加 EPUB 下载/API 等功能顺手 |

性能上旧站本来不慢，新版收益主要是精炼、可控、去掉 PHP 7.4 停更隐患与死模块攻击面。

## 功能

前台：首页轮播/好书推荐/新书/排行榜/最近更新、分类与筛选排序分页、书库、排行榜、
书籍详情（简介/目录/马上阅读/加入书架/书友评论回复点赞/投推荐票/作者作品/同类推荐）、
章节阅读（原版阅读设置：7 主题含夜间、雅黑/宋体/楷书、字号、行距、页面宽度 640/800/900/1280、
上下滚动/左右翻页、目录抽屉、进度跳转、手机扫码、投票/评论/书架/返回顶部，设置本地保存）、
作者页、文章列表/详情、搜索书名作者、注册登录/找回密码/服务协议、用户中心（个人中心/个人信息/
修改密码/我的评论）、我的书架（登录服务端+本机）/阅读记录、电脑+手机两套版式（仿起点视觉不变）。

后台（`/admin/`）：概览/采集状态、书管理（搜索/编辑/下架）、分类、轮播、友情链接、
用户管理（停用/启用）、评论管理、文章管理、采集管理（规则启停）、管理员登录。

采集子命令（同一二进制，cron 调用，多出口限速：单站单并发、请求间隔 4–8 秒、每书 8–15 秒）：

- `collect-txt808 <limit> [pages]` 80电子书直连
- `collect-empire <sjks|qbtr> <limit> [pages]` 手机看书（小主机代理 18081）/全本同人（沙盒代理 18082）
- `collect-sudugu <zuixin|wanjie> <limit>` 速读谷追更/完结，Gather 规则 + 整本 TXT 导入逐章校验、失败回滚
- `sudugu-backfill [limit]` 存量 auto 补导入
- `validate` 每日校验清理；`qidian-rank` 起点榜同步；`banner [--force]` 横幅三天轮换；`disk-clean` 磁盘日志清理

采集清洗含广告/通知章/裸域名拦截（txt80、quanben、biquge 等 32 项），与旧 PHP 词表同步。
多出口隧道守护 `exit-tunnels.sh` 是 SSH 基础设施脚本，不在本仓库。

## 运行

```bash
go build -o chuxin-go .
ADDR=:8088 SITE_DIR=/var/www/book.198918.xyz SESSION_SECRET=<随机串> ./chuxin-go
```

- `SITE_DIR`：站点目录，需含 `config/database.php`（或用 `DB_DSN` 环境变量直接给连接串）、
  `template/` 静态资源、`uploads/`、`runtime/txt/`。这些数据与配置不在本仓库。
- 密钥、密码不进仓库：数据库密码在服务器 `config/database.php`，`SESSION_SECRET` 在 systemd unit 环境变量。
- 生产部署：服务器 `/opt/chuxin-go/`，systemd `chuxin-go`，nginx 全站反代 8088。

## 说明

个人站点存档。采集目标站点的版权归原站与作者所有，本仓库不含任何小说正文数据。
