package main

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

func timeNow() int64 { return time.Now().Unix() }

const headTpl = `<!DOCTYPE html>
<html><head>
<meta charset="utf-8">
<meta name="theme-color" content="#ed4259">
<meta name="viewport" content="initial-scale=1, maximum-scale=1, user-scalable=no, width=device-width">
<meta name="keywords" content="{{.Keywords}}">
<meta name="description" content="{{.Description}}">
<title>{{.Title}}</title>
<link rel="stylesheet" href="{{.TplPath}}css/style.css?v=20261219b" type="text/css"/>
<link rel="icon" href="/favicon.ico">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<script type="text/javascript" src="{{.TplPath}}js/jquery.min.js"></script>
</head><body>
{{template "header" .}}
`
const headerTpl = `{{define "header"}}{{if .Mobile}}
<div class="m-header" id="topback">
<div class="m-topbar">
<a href="/" class="m-logo"><img src="/logo.png" class="logoImage" alt="初心小说"></a>
<div class="m-top-actions">
<a href="/user/bookshelf/index.html" class="m-shelf"><i></i>书架</a>
{{if .User}}<a href="/user/index/index.html" class="m-user">{{.User}}</a><a href="/user/user/logout.html" class="m-login">退出</a>
{{else}}<a href="/user/user/login.html" class="m-login">登录</a><a href="/user/user/reg.html" class="m-reg">注册</a>{{end}}
</div></div>
<div class="m-search"><form action="/search.html" method="get">
<input type="search" name="keyword" placeholder="搜索书名、作者" class="m-searchinput" autocomplete="off">
<input type="submit" value="搜索" class="m-searchbtn"></form></div>
<nav class="m-catnav"><ul>
<li {{if eq .Current -1}}class="curr"{{end}}><a href="/">首页</a></li>
{{range .NavCats}}<li {{if eq $.Current .ID}}class="curr"{{end}}><a href="{{.URL}}">{{.Title}}</a></li>{{end}}
</ul></nav></div>
{{else}}
<div class="index-header" id="topback"><div class="header-bg"><div class="logozone">
<div class="wrap1200 logo">
<a href="/" class="fl"><img src="/logo.png" class="logoImage"></a>
<div id="mod-search1"><div class="searchbox"><form action="/search.html" method="get">
<div class="searchbox-inner">
<input type="text" name="keyword" placeholder="搜索书名、作者" class="searchinput">
<i class="search-icon"></i><input type="submit" value="搜索" class="searchbtn"><span class="loadIcon"></span>
</div></form></div></div>
<div class="mybookshelf fr"><i class="user"></i>
{{if .User}}<a href="/user/index/index.html">{{.User}}</a><a href="/user/user/logout.html">退出</a>
{{else}}<a href="/user/user/login.html">登录</a><a href="/user/user/reg.html">注册</a>{{end}}
</div>
<a href="/user/bookshelf/index.html" class="mybookshelf fr"><i></i>我的书架</a>
</div></div></div>
<div class="firstnav"><ul>
<li {{if eq .Current -1}}class="curr"{{end}}><a href="/">首页</a></li>
{{range .NavCats}}<li {{if eq $.Current .ID}}class="curr"{{end}}><a href="{{.URL}}">{{.Title}}</a></li>{{end}}
</ul></div></div>
{{end}}{{end}}`

const footerTpl = `{{define "footer"}}
<div class="footer-box show" style="clear:both;">
<p class="channel-font"><a href="javascript:;" class="channel-title">友情链接：</a>
{{range .Links}}<a href="{{.URL}}" target="_blank">{{.Title}}</a>{{end}}<br></p>
<p class="footer-nav"><a href="/">首页</a><a href="/all.html">书库</a><a href="/lists/41.html">排行榜</a>
<a href="/user/bookshelf/index.html">我的书架</a><a href="/user/recentread/index.html">阅读记录</a></p>
<p class="footer-announce">Copyright © book.198918.xyz Rights Reserved. 初心小说 版权所有</p>
</div>
<script type="text/javascript" src="{{.TplPath}}js/jquery.lazyload.min.js"></script>
<script type="text/javascript" src="{{.TplPath}}js/jquery.mouseDelay.min.js"></script>
<script type="text/javascript" src="{{.TplPath}}js/jquery.bxslider.min.js"></script>
<script type="text/javascript" src="{{.TplPath}}js/global.js"></script>
<script type="text/javascript" src="{{.TplPath}}js/reading-history.js?v=20261221b"></script>
</body></html>{{end}}`

const bookBlock = `{{define "bookblock"}}
<dl class="book-block"><dt><a href="{{.URL}}" target="_blank">
<img class="lazyimg" data-original="{{.Pic}}" src="{{.Pic}}"></a></dt>
<dd><a href="{{.URL}}" class="book-name" target="_blank">{{.Title}}</a>
<span class="book-info">{{.Intro}}</span>
<span class="book-author">作者：<a href="{{.AuthorURL}}" target="_blank">{{.Author}}</a></span>
<span class="book-meta">{{.SerializeText}} · {{.WordMillion}}万字</span>
</dd></dl>{{end}}`

const rankList = `{{define "ranklist"}}
<div class="rank-list"><span class="titmenu">{{.Title}}</span>
<ul class="rank-1">
{{range $i, $b := .Books}}{{if eq $i 0}}
<li class="top topred"><span class="num">1</span>
<dl class="book-block"><dt><a href="{{$b.URL}}" target="_blank"><img class="lazyimg" data-original="{{$b.Pic}}" src="{{$b.Pic}}"></a></dt>
<dd><a href="{{$b.URL}}" target="_blank" class="book-name">{{$b.Title}}</a>
<span class="book-author">作者：<a href="{{$b.AuthorURL}}" target="_blank">{{$b.Author}}</a></span>
<span class="book-meta">{{$b.SerializeText}} · {{$b.WordMillion}}万字</span></dd></dl></li>
{{else}}<li class="topred"><span class="num">{{add $i 1}}</span>
<a class="book-list-f" href="{{$b.URL}}" target="_blank">{{$b.Title}}</a></li>{{end}}{{end}}
</ul><a href="{{.More}}" target="_blank" class="more">查看更多&gt;&gt;</a></div>{{end}}`

const indexTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200 home-top">
<div class="boxcont fl"><span class="titmenu">作品分类</span>
<ul class="boxlist"><li>
<a class="title" href="/lists/4.html" target="_blank"><em>男生</em></a>
<p class="clearfixer">{{range .SubCats}}<a class="gray" href="{{.URL}}" target="_blank">{{.Title}}</a>{{end}}</p>
</li></ul></div>
<div class="w950 fr"><div class="mod-banner"><div class="banner-slide">
<div class="slideBox">
{{range .Data.Sliders}}<a class="slider-film" href="{{.Link}}" target="_blank" style="display: none;"><img src="{{.Pic}}"></a>{{end}}
</div>
<div class="slide-point">{{range .Data.Sliders}}<li class="slide-point-Focus"></li>{{end}}</div>
<button class="prev" style="opacity: 1; display: none;"></button>
<button class="next" style="opacity: 1; display: none;"></button>
</div></div></div></div>
<div class="block10"></div>
<div class="wrap1200 history-wrap" data-reading-history-wrap style="display:none">
<div class="history-box"><span class="titmenu">继续阅读</span>
<a href="javascript:;" class="history-clear" data-history-clear>清空记录</a>
<div class="history-list" data-reading-history></div></div></div>
<div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox"><span class="titmenu">好书推荐</span>
<div class="goodbook-tabcont"><div><ul class="goodbook-b">
{{range $i, $b := .Data.Good}}{{if eq $i 4}}</ul><ul class="goodbook-b">{{end}}{{template "bookblock" $b}}{{end}}
</ul></div></div></div></div>
<div class="block10"></div>
<div class="wrap1200 wrap-book-n">
<div class="w950 fl new-book-w"><div class="titmenu">新书推荐</div>
<div class="new-book-w-l">{{range .Data.NewBig}}{{template "bookblock" .}}{{end}}</div>
<div class="content-3"><ul class="clearfix">
{{range .Data.NewSmall}}<li><a href="{{.URL}}" target="_blank">
<img class="lazyimg listimg" data-original="{{.Pic}}" alt="" src="{{.Pic}}"></a>
<div class="detail"><a href="{{.URL}}" target="_blank">{{.Title}}</a>
<p><span class="book-info">{{.Intro}}</span></p></div></li>{{end}}
</ul></div></div>
{{template "ranklist" (rankOf "新书排行榜" "/other/rank_hits.html?newbook=1" .Data.NewRank)}}
</div>
<div class="block10"></div><div class="block10"></div>
<div class="rank-box">{{range .Data.Ranks}}{{template "ranklist" .}}{{end}}</div>
<div class="block10"></div>
<div class="wrap1200 botnews"><div class="mod-chapter-update">
<div class="hd mod-title"><div class="title-bd"><h2>最近更新</h2>
<a href="/all/order/update_time+desc.html" class="more" target="_blank">更多&gt;&gt;</a></div></div>
<div class="bd"><div class="list update-chapter-list" style="display: block;"><table>
<thead><tr><th width="105">分类</th><th width="170">书名</th><th width="320">最新章节</th><th width="160">作者</th><th class="col4" align="right" width="100">更新时间</th></tr></thead>
<tbody>{{range .Data.Updates}}<tr>
<td><div><a href="{{.CURL}}" class="cat-name" target="_blank">{{.CTitle}}</a></div></td>
<td><div><a href="{{.URL}}" target="_blank" class="book-name"><b>{{.Title}}</b></a></div></td>
<td><div><a href="{{.ChapterURL}}" class="chapter-name" target="_blank">{{.ChapterTitle}}</a></div></td>
<td><div><a href="{{.AuthorURL}}" target="_blank" class="author">{{.Author}}</a></div></td>
<td class="col4"><div>{{.UpdateText}}</div></td></tr>{{end}}
</tbody></table></div></div></div></div>
</div></div></div>
<div class="block20"></div>
<script type="text/javascript" src="{{.TplPath}}js/jquery.SuperSlide.2.1.1.js"></script>
<script type="text/javascript" src="{{.TplPath}}js/slide.js"></script>
{{template "footer" .}}`

const listBook = `{{define "listbook"}}
<dl><dt><a href="{{.URL}}" target="_blank"><img src="{{.Pic}}" class="lazyimg" data-original="{{.Pic}}"></a></dt>
<dd><a href="{{.URL}}" class="bigpic-book-name" target="_blank">{{.Title}}</a>
<p><a href="{{.AuthorURL}}" target="_blank">{{.Author}}</a> |
<a href="{{.CURL}}" target="_blank">{{.CTitle}}</a> | {{.SerializeText}}</p>
<p class="big-book-info">{{.Intro}}</p>
<p><span>{{.WordMillion}} 万字 |</span> <span class="red">{{.UpdateFull}}更新</span></p>
<p class="latest-chapter"><a href="{{.ChapterURL}}" target="_blank">最新章节 {{.ChapterTitle}}</a></p>
</dd></dl>{{end}}`

const pagerTpl = `{{define "pager"}}
<div class="pages_bottom" style="display: block;"><ul>
{{if gt .Data.Page 1}}<li><a href="{{pageURL .Data.BaseURL (add .Data.Page -1) .Data}}">上一页</a></li>{{end}}
<li class="active"><span>{{.Data.Page}} / {{.Data.Pages}}</span></li>
{{if lt .Data.Page .Data.Pages}}<li><a href="{{pageURL .Data.BaseURL (add .Data.Page 1) .Data}}">下一页</a></li>{{end}}
</ul></div>{{end}}`

const listsTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200 ranklist">
<div class="leftbar fl"><div class="selectlist">
<div class="select selchannel"><span class="tname">频道</span><ul class="textlist">
<li><a href="/all.html">全部</a></li>
{{range .SubCats}}<li {{if and $.Data.Cat (eq $.Data.Cat.ID .ID)}}class="on"{{end}}><a href="{{.URL}}">{{.Title}}</a></li>{{end}}
</ul></div>
<div class="select selstatus"><span class="tname">状态</span><ul class="textlist">
<li {{if eq .Data.Serialize ""}}class="on"{{end}}><a href="{{.Data.BaseURL}}">全部</a></li>
<li {{if eq .Data.Serialize "0"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?serialize=0">连载中</a></li>
<li {{if eq .Data.Serialize "1"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?serialize=1">已完结</a></li>
</ul></div>
<div class="select selnum"><span class="tname">字数</span><ul class="textlist">
<li {{if eq .Data.Size ""}}class="on"{{end}}><a href="{{.Data.BaseURL}}">全部</a></li>
<li {{if eq .Data.Size "1"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?size=1">30万以下</a></li>
<li {{if eq .Data.Size "2"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?size=2">30-100万</a></li>
<li {{if eq .Data.Size "3"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?size=3">100-300万</a></li>
<li {{if eq .Data.Size "4"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?size=4">300万以上</a></li>
</ul></div>
<div class="select selupdate"><span class="tname">更新时间</span><ul class="textlist">
<li {{if eq .Data.Update ""}}class="on"{{end}}><a href="{{.Data.BaseURL}}">全部</a></li>
<li {{if eq .Data.Update "1"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?update=1">一天内</a></li>
<li {{if eq .Data.Update "2"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?update=2">一周内</a></li>
<li {{if eq .Data.Update "3"}}class="on"{{end}}><a href="{{.Data.BaseURL}}?update=3">一月内</a></li>
</ul></div>
</div></div>
<div class="right-cont-box fr rankdata">
<div class="comment-r-menu"><ul class="fl comment-status">
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=hits+desc" class="r-cream-btn">总人气</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=id+desc" class="r-cream-btn">最新添加</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=update_time+desc" class="r-cream-btn">更新时间</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=recommend+desc" class="r-all-btn">推荐票</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=word+desc" class="r-all-btn">字数</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=hits_day+desc" class="r-all-btn">日人气</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=hits_week+desc" class="r-all-btn">周人气</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=hits_month+desc" class="r-all-btn">月人气</a></li>
</ul></div>
<div class="rankdatacont"><div class="tabsbox1"><div class="rankday"><div class="tabsday-cont">
<div class="tab-cont-1 secd-rank-list"><div class="listboxw">
{{range .Data.Books}}{{template "listbook" .}}{{end}}
{{if not .Data.Books}}<p style="padding:30px">暂无书籍</p>{{end}}
</div></div></div></div></div>
{{template "pager" .}}
</div></div></div></div></div></div>
<div class="block20"></div>
{{template "footer" .}}`

const novelTpl = headTpl + `
<div class="path "><a href="/">首页</a><span>&gt;</span>
<a href="{{.Data.Novel.CURL}}">{{.Data.Novel.CTitle}}</a><span>&gt;</span>
<a href="{{.Data.Novel.URL}}">{{.Data.Novel.Title}}</a></div>
<div class="work_brief clearfixer js-history-record" data-id="{{.Data.Novel.ID}}" data-title="{{.Data.Novel.Title}}" data-author="{{.Data.Novel.Author}}" data-cover="{{.Data.Novel.Pic}}" data-chapter-title="{{.Data.Novel.ChapterTitle}}" data-chapter-url="{{.Data.Novel.ChapterURL}}">
<div class="fl detailgame">
<div class="pic fl"><span><img src="{{.Data.Novel.Pic}}" alt=""></span></div>
<div class="brief fl">
<div class="title clearfixer"><span class="name fl">{{.Data.Novel.Title}}</span>
<a href="{{.Data.Novel.AuthorURL}}" class="author fl" target="_blank">{{.Data.Novel.Author}}</a>
<span class="write fl">著</span></div>
<div class="tags clearfixer">
<a href="/all.html?serialize={{.Data.Novel.Serialize}}"><span class="fl isfinish">{{.Data.Novel.SerializeText}}</span></a>
<a href="{{.Data.Novel.CURL}}"><span class="fl">{{.Data.Novel.CTitle}}</span></a></div>
<div class="hits"><i></i><span>{{.Data.Novel.WordMillion}}万 字</span><i></i>
<span>总点击 {{.Data.Novel.Hits}}</span><i></i><span>推荐票 {{.Data.Novel.Recommend}}</span><i></i>
<span>共 {{.Data.Novel.ChapterCount}} 章</span></div>
<p class="brief_text">{{.Data.Novel.Intro}}</p>
<div class="btns">
<a href="{{.Data.Novel.ReaderURL}}" class="free on ui_bg_bdcolor" target="_blank">马上阅读</a>
<a href="javascript:;" class="addshelf" onclick="addShelf()">加入书架</a>
<a href="{{.Data.Novel.ChapterURL}}" class="latestbtn" target="_blank">最新章节</a>
<a href="javascript:;" class="latestbtn" onclick="voteNovel()">投推荐票</a>
</div></div></div></div>
<div class="work_content clearfixer" id="content-tab">
<div class="header"><div class="tab fl j-content-tab">
<a href="#brief"><span class="on">作品简介</span></a>
<a href="#catalog"><span>目录({{.Data.Novel.ChapterCount}}章)</span></a>
<a href="#comment-tab"><span>书友评论</span></a></div></div>
<div class="tabcontent j-content-main">
<div class="tabcontent-1 clearfixer">
<div class="column_left fl">
<div class="summary"><pre class="summary1">{{.Data.Novel.Intro}}</pre></div>
<div class="newchapter"><div class="title clearfixer">
<span class="chaptername fl">最新章节&nbsp;:&nbsp;&nbsp;
<a target="_blank" href="{{.Data.Novel.ChapterURL}}">{{.Data.Novel.ChapterTitle}}</a></span>
<span class="updatetime fr">更新时间&nbsp;:&nbsp;{{.Data.Novel.UpdateFull}}</span></div>
<p><a target="_blank" href="{{.Data.Novel.ChapterURL}}">{{.Data.LatestText}}</a></p></div>
</div>
<div class="column_right fr">
<div class="author"><div class="allbook">
<div class="title clearfixer"><div class="text fl">作者作品</div></div>
<div class="all_work_content"><div class="all_work_contentbox">
{{range .Data.AuthorBooks}}<a href="{{.URL}}" target="_blank" class="all_work_contentboxitem visiable">
<img src="{{.Pic}}" alt=""><p>{{.Title}}</p></a>{{end}}
</div></div></div></div>
<div class="same-recomend"><div class="rec-title">同类推荐</div>
<ul class="rec-content">{{range .Data.Same}}<li class="clearfixer">
<a href="{{.URL}}" class="rec-pic fl" target="_blank"><img data-original="{{.Pic}}" alt="" class="lazyimg" src="{{.Pic}}"></a>
<div class="rec-detail fl"><a href="{{.URL}}" class="rec-con-title" target="_blank">{{.Title}}</a>
<p class="rec-author"><a href="{{.AuthorURL}}" target="_blank">作者 : {{.Author}}</a></p>
<p class="rec-text">{{.Intro}}</p></div></li>{{end}}</ul></div>
</div></div>
<div class="wrap1200 catebg" id="catalog">
<div class="cate-tit"><h2>作品章节</h2></div>
<div class="cate-list"><ul><li>
{{range $i, $c := .Data.Chapters}}<a target="_blank" href="/book/{{$.Data.Novel.ID}}/{{$c.Key}}.html">
<span class="chapter_name">{{$c.Title}}</span>
<span class="chapter_date">{{chapDate $c.UpdateTime}}</span></a>
{{if mod3 $i}}</li><li>{{end}}{{end}}
</li></ul><div class="cl"></div></div></div>
</div></div>
<div class="wrap1200 catebg" id="comment-tab">
<div class="cate-tit"><h2>书友评论</h2></div>
<div style="padding:16px">
{{if .User}}<form method="post" action="/novel/{{.Data.Novel.ID}}/comment">
<textarea name="content" rows="3" style="width:100%" placeholder="说说你的看法" required></textarea>
<p><button type="submit" style="background:#ed4259;color:#fff;border:0;padding:9px 26px;border-radius:4px">发表评论</button></p></form>
{{else}}<p><a href="/user/user/login.html">登录</a>后才能评论</p>{{end}}
{{range .Data.Comments}}<div style="border-bottom:1px solid #eee;padding:12px 0">
<b>{{.User}}</b> <span style="color:#888">{{.TimeText}}</span>
<a href="javascript:;" onclick="upComment({{.ID}},this)">赞({{.Up}})</a>
<p>{{.Content}}</p>
{{range .Replies}}<div style="margin-left:28px;border-left:3px solid #f3c;padding-left:10px">
<b>{{.User}}</b> <span style="color:#888">{{.TimeText}}</span><p>{{.Content}}</p></div>{{end}}
{{if $.User}}<form method="post" action="/novel/{{$.Data.Novel.ID}}/comment" style="margin-top:6px">
<input type="hidden" name="pid" value="{{.ID}}">
<input name="content" placeholder="回复" size="40" required><button>回复</button></form>{{end}}
</div>{{end}}
{{if not .Data.Comments}}<p>还没有评论，来抢沙发。</p>{{end}}
</div></div>
<script>function upComment(id,el){fetch('/comment/'+id+'/up',{method:'POST'}).then(function(){el.textContent='已赞'});}</script>
<div class="block20"></div>
<script>
function addShelf(){var k='chuxin_bookshelf_v1';var list=[];try{list=JSON.parse(localStorage.getItem(k)||'[]')}catch(e){}
var item={id:{{.Data.Novel.ID}},title:{{.Data.Novel.Title}},author:{{.Data.Novel.Author}},cover:{{.Data.Novel.Pic}},url:{{.Data.Novel.URL}}};
list=list.filter(function(x){return x.id!==item.id});list.unshift(item);
localStorage.setItem(k,JSON.stringify(list));fetch('/api/bookshelf/add',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:'novel_id={{.Data.Novel.ID}}'});alert('已加入书架');}
function voteNovel(){fetch('/api/vote/{{.Data.Novel.ID}}',{method:'POST'}).then(function(r){return r.json()}).then(function(d){alert(d.ok?('投票成功，推荐票 '+d.recommend):d.msg)});}
document.querySelectorAll('.j-content-tab a').forEach(function(a){a.addEventListener('click',function(){
document.querySelectorAll('.j-content-tab span').forEach(function(s){s.classList.remove('on')});
a.querySelector('span').classList.add('on');});});
</script>
{{template "footer" .}}`

const readerTpl = `<!DOCTYPE html>
<html><head><meta charset="utf-8">
<meta name="viewport" content="initial-scale=1, maximum-scale=1, user-scalable=no, width=device-width">
<title>{{.Title}}</title>
<link rel="icon" href="/favicon.ico">
<link rel="stylesheet" href="//at.alicdn.com/t/font_934628_i2rehiz8kch.css" type="text/css"/>
<style>
*{box-sizing:border-box}body{margin:0;font-family:"Microsoft YaHei","PingFang SC",sans-serif;transition:background .2s,color .2s}
body.theme-0{background:#f7f5f0;color:#262626}body.theme-1{background:#e8dcc3;color:#3a2f1d}
body.theme-2{background:#dcefe0;color:#24382a}body.theme-3{background:#dde9f5;color:#22384d}
body.theme-4{background:#f7e3ea;color:#472b36}body.theme-5{background:#e3e3e3;color:#333}
body.theme-6{background:#16181c;color:#c9ccd1}
.cx-top{display:flex;justify-content:space-between;align-items:center;gap:8px;padding:10px 16px;border-bottom:1px solid rgba(128,128,128,.25);flex-wrap:wrap}
.cx-top a{text-decoration:none;color:inherit}.cx-top img{height:36px;vertical-align:middle}
.cx-reader{margin:0 auto;padding:16px 20px 70px}
.cx-reader h1{font-size:1.35em;text-align:center;margin:24px 0}
.cx-reader p{text-indent:2em;margin:0 0 14px;word-break:break-word}
.font-1{font-family:"Microsoft YaHei","PingFang SC",sans-serif}
.font-2{font-family:SimSun,"Songti SC",serif}
.font-3{font-family:KaiTi,"Kaiti SC",serif}
.cx-nav{display:flex;justify-content:space-between;gap:10px;margin:20px 0;flex-wrap:wrap}
.cx-nav a{padding:9px 20px;border:1px solid rgba(128,128,128,.4);border-radius:4px;text-decoration:none;color:inherit}
.cx-bar{position:fixed;left:10px;top:119px;display:flex;flex-direction:column;gap:6px;z-index:40}
.cx-bar-r{position:fixed;right:10px;bottom:0;display:flex;flex-direction:column;gap:6px;z-index:40}
.cx-bar-r button{padding:9px 10px;border:1px solid rgba(128,128,128,.4);border-radius:6px;background:rgba(255,255,255,.88);color:#333;cursor:pointer;font-size:14px}
.cx-bar button,.cx-bottom button{padding:9px 10px;border:1px solid rgba(128,128,128,.4);border-radius:6px;background:rgba(255,255,255,.88);color:#333;cursor:pointer;font-size:14px}
body.theme-6 .cx-bar button,body.theme-6 .cx-bottom button{background:rgba(40,42,48,.92);color:#ddd}
.cx-bottom{display:none;position:fixed;left:0;right:0;bottom:0;z-index:40;padding:8px;gap:6px;justify-content:space-around;background:rgba(255,255,255,.92);border-top:1px solid rgba(128,128,128,.3)}
body.theme-6 .cx-bottom{background:rgba(30,32,38,.95)}
.cx-panel{display:none;position:fixed;z-index:50;background:#fff;color:#333;border-radius:10px;box-shadow:0 8px 40px rgba(0,0,0,.3);padding:18px;max-height:86vh;overflow:auto}
.cx-panel.open{display:block}
#cxSetting{left:70px;top:119px;width:340px;max-width:92vw}
#cxCatalog{left:0;top:0;bottom:0;width:340px;max-width:88vw;max-height:none;border-radius:0}
#cxCatalog a{display:block;padding:8px 6px;color:#333;text-decoration:none;border-bottom:1px solid #f0f0f0;font-size:14px}
#cxCatalog a.cur{color:#ed4259;font-weight:bold}
#cxQR{left:70px;top:119px;text-align:center}
.cx-row{margin:14px 0}.cx-row b{display:block;margin-bottom:8px;font-size:14px}
.cx-opt{display:inline-block;padding:6px 12px;margin:0 6px 6px 0;border:1px solid #ccc;border-radius:16px;cursor:pointer;font-size:14px;background:#fff}
.cx-opt.act{border-color:#ed4259;color:#ed4259;font-weight:bold}
.cx-swatch{width:34px;height:34px;border-radius:50%;padding:0;vertical-align:middle}
.cx-close{float:right;border:0;background:none;font-size:20px;cursor:pointer}
.cx-save{background:#ed4259;color:#fff;border:0;padding:9px 26px;border-radius:4px;cursor:pointer}
.cx-cancel{background:#eee;border:0;padding:9px 26px;border-radius:4px;cursor:pointer;margin-left:8px}
input[type=range]{width:100%}
.cx-mtop,.cx-mmore{display:none}
@media(max-width:760px){.cx-bar,.cx-bar-r,.cx-top{display:none}
/* 原版 wap 阅读操作层（page-read-opt）：默认隐藏，点正文中间呼出；顶栏 read-opt-header translateY(-100%)、底栏 translateY(100%)，底色 rgba(0,0,0,.9) */
.cx-bottom{display:flex;visibility:hidden;opacity:0;transform:translateY(100%);transition:opacity .15s,transform .15s,visibility .15s;background:rgba(0,0,0,.9);border-top:0}
.cx-bottom button{background:none;border:0;color:#fff}
body.theme-6 .cx-bottom{background:rgba(0,0,0,.9)}
body.theme-6 .cx-bottom button{background:none;color:#fff}
.cx-bottom.show{visibility:visible;opacity:1;transform:translateY(0)}
.cx-mtop{display:block;position:fixed;top:0;left:0;right:0;height:2.75rem;z-index:41;color:#fff;background-color:rgba(0,0,0,.9);visibility:hidden;opacity:0;transform:translateY(-100%);transition:opacity .15s,transform .15s,visibility .15s}
.cx-mtop.show{visibility:visible;opacity:1;transform:translateY(0)}
.cx-mtop .header-back{position:absolute;top:0;bottom:0;left:0;padding:.625rem .8125rem .625rem .875rem;color:#fff;text-decoration:none}
.cx-mtop .header-operate{position:absolute;top:0;right:0;bottom:0;padding:.25rem .375rem}
.cx-mtop .header-operate .iconfont{float:left;overflow:hidden;width:2.25rem;height:2.25rem;margin-left:.25rem;color:#fff;text-decoration:none;text-align:center;line-height:2.25rem}
.cx-mtop .iconfont{font-size:24px}
.cx-mmore{display:block;position:fixed;top:2.75rem;right:0;width:12.8125rem;padding:.375rem 0;z-index:41;color:#fff;background-color:rgba(0,0,0,.9);visibility:hidden;opacity:0;transition:opacity .15s,visibility .15s}
.cx-mmore.show{visibility:visible;opacity:1}
.cx-mmore .read-opt-a{font-size:.875rem;display:block;height:1.5rem;padding:.5rem 1rem;color:#fff;text-decoration:none}
.cx-mmore .read-opt-a .iconfont{font-size:16px;margin-right:1rem}
.cx-mmore .read-opt-a h4{display:inline;font-weight:normal;margin:0}
#cxSetting{right:4vw;left:4vw;width:auto}.cx-reader{padding:12px 16px 40px}}
</style></head>
<body class="theme-0" data-bid="{{.Data.Novel.URL}}">
<div class="cx-top">
<a href="/"><img src="/logo.png" alt="初心小说"></a>
<span class="crumb"><a href="/">首页</a> &gt; <a href="{{.Data.Novel.CURL}}">{{.Data.Novel.CTitle}}</a> &gt;
<a href="{{.Data.Novel.URL}}">{{.Data.Novel.Title}}</a></span>
<span><a href="/user/bookshelf/index.html">我的书架</a> · <a href="{{.Data.Novel.URL}}">书页</a></span></div>
<header class="cx-mtop" id="cxMTop">
<a href="javascript:history.back();" class="header-back" aria-label="返回"><i class="iconfont icon-previewleft"><title>返回</title></i></a>
<div class="header-operate">
<a href="javascript:;" onclick="vote()" class="iconfont icon-wodetuijianzhuanhongbao" title="推荐票" role="button" aria-label="推荐票"></a>
<a href="javascript:;" onclick="toggleMore(event)" class="iconfont icon-dotshorizontal" title="更多操作" role="menu" aria-expanded="false" aria-label="更多操作"></a>
</div>
</header>
<div class="cx-mmore" id="cxMMore">
<a href="/" class="read-opt-a"><i class="iconfont icon-zhuye1"></i><h4>返回首页</h4></a>
<a href="{{.Data.Novel.URL}}" class="read-opt-a"><i class="iconfont icon-SU"></i>书籍详情</a>
<a href="/user/bookshelf/index.html" class="read-opt-a"><i class="iconfont icon-books"></i>返回我的书架</a>
</div>
<div class="cx-reader font-1" id="cxReader">
<div class="cx-nav">
{{if .Data.Prev}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html">上一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回目录</a>{{end}}
<a href="javascript:;" onclick="togglePanel('cxCatalog')">目录</a>
{{if .Data.Next}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html">下一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回书页</a>{{end}}
</div>
<h1 class="j_chapterName">{{.Data.Chapter.Title}}</h1>
<div class="text-wrap" data-cid="{{.Data.Chapter.Key}}">
{{range .Data.Paras}}<p>{{.}}</p>{{end}}
{{if not .Data.Paras}}<p>本章内容暂时无法显示。</p>{{end}}
</div>
<div class="cx-nav">
{{if .Data.Prev}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html">上一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回目录</a>{{end}}
<a href="javascript:;" onclick="togglePanel('cxCatalog')">目录</a>
{{if .Data.Next}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html">下一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回书页</a>{{end}}
</div></div>

<div class="cx-bar">
<button onclick="togglePanel('cxCatalog')">目录</button>
<button onclick="togglePanel('cxSetting')">设置</button>
<button onclick="togglePanel('cxQR');makeQR()">手机</button>
<button onclick="addShelf()">书架</button>
<button onclick="location.href='{{.Data.Novel.URL}}'">书页</button>
</div>
<div class="cx-bar-r">
<button onclick="vote()">投票</button>
<button onclick="location.href='{{.Data.Novel.URL}}#comment-tab'">评论</button>
<button onclick="window.scrollTo({top:0,behavior:'smooth'})">顶部</button>
</div>
<div class="cx-bottom">
<button onclick="togglePanel('cxCatalog')">目录</button>
<button onclick="togglePanel('cxProgress')">进度</button>
<button onclick="togglePanel('cxSetting')">设置</button>
<button id="cxNightBtn" onclick="toggleNight()">夜间</button>
<button onclick="location.href='{{.Data.Novel.URL}}#comment-tab'">评论</button>
</div>

<div class="cx-panel" id="cxCatalog">
<button class="cx-close" onclick="togglePanel('cxCatalog')">×</button>
<h3>{{.Data.Novel.Title}} · 目录（{{len .Data.Chapters}}章）</h3>
{{range $i, $c := .Data.Chapters}}<a href="/book/{{$.Data.Novel.ID}}/{{$c.Key}}.html" {{if eq $i $.Data.Index}}class="cur" id="cxCurChap"{{end}}>{{$c.Title}}</a>{{end}}
</div>

<div class="cx-panel" id="cxProgress" style="left:4vw;right:4vw;bottom:70px">
<button class="cx-close" onclick="togglePanel('cxProgress')">×</button>
<div class="cx-row"><b>阅读进度：第 {{add .Data.Index 1}} / {{len .Data.Chapters}} 章</b>
<input type="range" id="cxProg" min="0" max="{{add (len .Data.Chapters) -1}}" value="{{.Data.Index}}"
onchange="jumpChapter(this.value)">
<div style="display:flex;justify-content:space-between">
{{if .Data.Prev}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html">上一章</a>{{else}}<span></span>{{end}}
{{if .Data.Next}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html">下一章</a>{{end}}
</div></div></div>

<div class="cx-panel" id="cxQR">
<button class="cx-close" onclick="togglePanel('cxQR')">×</button>
<h4>手机扫码阅读</h4><div id="cxQRCode"></div><p>使用手机扫码阅读本章</p>
</div>

<div class="cx-panel" id="cxSetting">
<button class="cx-close" onclick="cancelSetting()">×</button>
<h3 style="margin-top:0">设置</h3>
<div class="cx-row"><b>阅读主题</b><span id="cxThemes"></span></div>
<div class="cx-row"><b>正文字体</b><span id="cxFonts"></span></div>
<div class="cx-row"><b>字体大小 <span id="cxFontSizeVal"></span></b>
<button class="cx-opt" onclick="stepFont(-2)">A-</button>
<input type="range" id="cxFontRange" min="14" max="30" step="1" style="width:55%;vertical-align:middle">
<button class="cx-opt" onclick="stepFont(2)">A+</button></div>
<div class="cx-row"><b>页面宽度</b><span id="cxWidths"></span></div>
<div class="cx-row"><b>阅读方式</b><span id="cxModes"></span></div>
<div class="cx-row"><button class="cx-save" onclick="saveSetting()">保存</button>
<button class="cx-cancel" onclick="cancelSetting()">取消</button>
<button class="cx-cancel" onclick="resetSetting()">恢复默认</button></div>
</div>

<script src="/template/reader/web/js/jquery.min.js"></script>
<script src="/template/reader/web/js/jquery.qrcode.min.js"></script>
<script>
window.book={Info:{Id:{{.Data.Novel.ID}},Name:{{.Data.Novel.Title}},authorName:{{.Data.Novel.Author}},cover:{{.Data.Novel.Pic}},url:{{.Data.Novel.URL}}},
chapter:{id:{{.Data.Chapter.Key}},title:{{.Data.Chapter.Title}}},
url:{{.Data.Novel.URL}},chapterUrl:"/book/{{.Data.Novel.ID}}/chapterId.html"};
var chapKeys=[{{range .Data.Chapters}}{{.Key}},{{end}}];
var prevURL={{if .Data.Prev}}"/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html"{{else}}""{{end}};
var nextURL={{if .Data.Next}}"/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html"{{else}}""{{end}};
var DEF={theme:0,font:1,size:18,line:1.9,width:800,mode:0};
var cfg=Object.assign({},DEF), saved=Object.assign({},DEF);
try{saved=Object.assign({},DEF,JSON.parse(localStorage.getItem('chuxin_reader_cfg')||'{}'));cfg=Object.assign({},saved);}catch(e){}
var THEMES=[['默认','#f7f5f0'],['牛皮纸','#e8dcc3'],['淡绿色','#dcefe0'],['淡蓝色','#dde9f5'],['淡粉色','#f7e3ea'],['灰色','#e3e3e3'],['黑色','#16181c']];
function opts(el,items,key,fmt){var box=document.getElementById(el);box.innerHTML='';
items.forEach(function(it,i){var s=document.createElement('span');s.className='cx-opt'+(cfg[key]===it[0]?' act':'');
if(fmt==='swatch'){s.className+=' cx-swatch';s.style.background=it[2];s.title=it[1];}
else s.textContent=it[1];
s.onclick=function(){cfg[key]=it[0];apply();buildOpts();};box.appendChild(s);});}
function buildOpts(){
opts('cxThemes',THEMES.map(function(t,i){return[i,t[0],t[1]]}),'theme','swatch');
opts('cxFonts',[[1,'雅黑'],[2,'宋体'],[3,'楷书']],'font');
opts('cxWidths',[[640,'640'],[800,'800'],[900,'900'],[1280,'1280']],'width');
opts('cxModes',[[0,'上下滚动'],[1,'左右翻页']],'mode');
document.getElementById('cxFontRange').value=cfg.size;
document.getElementById('cxFontSizeVal').textContent=cfg.size+'px';
document.getElementById('cxNightBtn').textContent=cfg.theme===6?'日间':'夜间';
}
function apply(){document.body.className='theme-'+cfg.theme;
var rd=document.getElementById('cxReader');
rd.className='cx-reader font-'+cfg.font;
rd.style.fontSize=cfg.size+'px';rd.style.lineHeight=cfg.line;
rd.style.maxWidth=(window.innerWidth<=760?'100%':cfg.width+'px');}
function stepFont(d){cfg.size=Math.min(30,Math.max(14,cfg.size+d));apply();buildOpts();}
document.getElementById('cxFontRange').addEventListener('input',function(){cfg.size=+this.value;apply();buildOpts();});
function saveSetting(){saved=Object.assign({},cfg);
localStorage.setItem('chuxin_reader_cfg',JSON.stringify(saved));
togglePanel('cxSetting',false);}
function cancelSetting(){cfg=Object.assign({},saved);apply();buildOpts();togglePanel('cxSetting',false);}
function resetSetting(){cfg=Object.assign({},DEF);apply();buildOpts();}
function toggleNight(){cfg.theme=cfg.theme===6?0:6;saved.theme=cfg.theme;
localStorage.setItem('chuxin_reader_cfg',JSON.stringify(saved));apply();buildOpts();}
function togglePanel(id,force){var el=document.getElementById(id);
var open=force!==undefined?force:!el.classList.contains('open');
document.querySelectorAll('.cx-panel').forEach(function(p){p.classList.remove('open')});
if(open){el.classList.add('open');
if(id==='cxCatalog'){var cur=document.getElementById('cxCurChap');if(cur)cur.scrollIntoView({block:'center'});}}}
function jumpChapter(i){if(chapKeys[i])location.href='/book/{{.Data.Novel.ID}}/'+chapKeys[i]+'.html';}
var qrDone=false;
function makeQR(){if(qrDone||!window.jQuery||!jQuery.fn.qrcode)return;qrDone=true;
jQuery('#cxQRCode').qrcode({width:160,height:160,text:location.href});}
function addShelf(){var k='chuxin_bookshelf_v1';var list=[];
try{list=JSON.parse(localStorage.getItem(k)||'[]')}catch(e){}
var item={id:book.Info.Id,title:book.Info.Name,author:book.Info.authorName,cover:book.Info.cover,url:book.Info.url};
list=list.filter(function(x){return x.id!==item.id});list.unshift(item);
localStorage.setItem(k,JSON.stringify(list));
fetch('/api/bookshelf/add',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},
body:'novel_id='+book.Info.Id+'&chapter_key='+encodeURIComponent(book.chapter.id)});
alert('已加入书架');}
function vote(){fetch('/api/vote/'+book.Info.Id,{method:'POST'}).then(function(r){return r.json()})
.then(function(d){alert(d.ok?('投票成功，推荐票 '+d.recommend):d.msg)});}
function toggleMore(e){if(e)e.stopPropagation();
var m=document.getElementById('cxMMore');m.classList.toggle('show');
var b=document.querySelector('.cx-mtop .icon-dotshorizontal');
if(b)b.setAttribute('aria-expanded',m.classList.contains('show')?'true':'false');}
function toggleOpt(show){var bar=document.querySelector('.cx-bottom');
var top=document.getElementById('cxMTop');
var on=show!==undefined?show:!bar.classList.contains('show');
bar.classList.toggle('show',on);top.classList.toggle('show',on);
if(!on){document.getElementById('cxMMore').classList.remove('show');
document.querySelectorAll('.cx-panel').forEach(function(p){p.classList.remove('open')});}
return on;}
document.addEventListener('keydown',function(e){
if(e.key==='ArrowLeft'&&prevURL)location.href=prevURL;
if(e.key==='ArrowRight'&&nextURL)location.href=nextURL;
if(cfg.mode===1&&e.key===' '){e.preventDefault();window.scrollBy(0,window.innerHeight*0.9);}});
var tx=0,ty=0;
document.addEventListener('touchstart',function(e){tx=e.touches[0].clientX;ty=e.touches[0].clientY;},{passive:true});
document.addEventListener('touchend',function(e){
var dx=e.changedTouches[0].clientX-tx,dy=e.changedTouches[0].clientY-ty;
if(cfg.mode===1&&Math.abs(dx)>70&&Math.abs(dx)>Math.abs(dy)*1.5){
if(dx<0&&nextURL)location.href=nextURL;
if(dx>0&&prevURL)location.href=prevURL;}});
document.getElementById('cxReader').addEventListener('click',function(e){
if(e.target.closest('a,button'))return;
/* 原版 wap：点正文中间三分之一呼出操作层，再点隐藏；左右翻页模式两侧仍翻页 */
if(window.innerWidth<=760){
var bar=document.querySelector('.cx-bottom');
var y=e.clientY/window.innerHeight;
if(cfg.mode===1){var x=e.clientX/window.innerWidth;
if(x<0.3&&prevURL){location.href=prevURL;return;}
if(x>0.7&&nextURL){location.href=nextURL;return;}}
if(y>1/3&&y<2/3){toggleOpt();}
else if(bar.classList.contains('show')){toggleOpt(false);}
return;}
if(cfg.mode!==1)return;
var x=e.clientX/window.innerWidth;
if(x<0.3&&prevURL)location.href=prevURL;
else if(x>0.7&&nextURL)location.href=nextURL;});
window.addEventListener('resize',apply);
apply();buildOpts();
</script>
<script type="text/javascript" src="{{.TplPath}}js/reading-history.js?v=20261221b"></script>
</body></html>`

const searchTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="block20"></div>
<div class="wrap1200 ranklist">
<div class="right-cont-box fl rankdata">
<div class="comment-r-menu"><span class="titmenu">搜索结果：{{.Keyword}}</span></div>
<div class="rankdatacont search">
{{range .Data.Books}}<div class="secd-rank-list">{{template "listbook" .}}
<div class="bigbtn"><a href="{{.URL}}" class="detailbtn" target="_blank">书籍详情</a></div></div>{{end}}
{{if not .Data.Books}}<p style="padding:30px">没有找到相关书籍</p>{{end}}
{{template "pager" .}}
</div></div>
<div class="search-result-r fr"><div class="titmenu">大家都看</div>
{{range .Data.Hot}}{{template "bookblock" .}}{{end}}
</div></div></div></div>
<div class="block20"></div>
{{template "footer" .}}`

const rankTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="rank-box">{{range .Data.Ranks}}{{template "ranklist" .}}{{end}}</div>
</div></div></div><div class="block20"></div>
{{template "footer" .}}`

const typeTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
{{range .Data.Sections}}
<div class="wrap1200"><div class="goodbookbox">
<span class="titmenu"><a href="{{.Cat.URL}}">{{.Cat.Title}}</a></span>
<div class="goodbook-tabcont"><div><ul class="goodbook-b">
{{range .Books}}{{template "bookblock" .}}{{end}}
</ul></div></div></div></div>
<div class="block10"></div>
{{end}}
</div></div></div><div class="block20"></div>
{{template "footer" .}}`

const rankHitsTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200 ranklist"><div class="right-cont-box fr rankdata">
<div class="comment-r-menu"><span class="titmenu">{{.Data.Keyword}}</span></div>
<div class="rankdatacont"><div class="secd-rank-list"><div class="listboxw">
{{range .Data.Books}}{{template "listbook" .}}{{end}}
</div></div></div></div></div>
</div></div></div><div class="block20"></div>
{{template "footer" .}}`

const newsTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200 ranklist"><div class="right-cont-box fl rankdata">
<div class="comment-r-menu"><span class="titmenu">文章</span></div>
<div class="rankdatacont">{{range .Data.News}}
<div style="padding:16px;border-bottom:1px solid #eee">
<h3><a href="{{.URL}}">{{.Title}}</a></h3>
<p style="color:#888">{{.DateText}} · 阅读 {{.Hits}}</p><p>{{.Intro}}</p></div>{{end}}
{{if not .Data.News}}<p style="padding:30px">暂无文章</p>{{end}}
</div></div>
<div class="search-result-r fr"><div class="titmenu">大家都看</div>
{{range .Data.Hot}}{{template "bookblock" .}}{{end}}</div>
</div></div></div></div><div class="block20"></div>
{{template "footer" .}}`

const loginTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox" style="max-width:420px;margin:40px auto;padding:30px">
<span class="titmenu">登录</span>
{{with .Data.Err}}<p style="color:#ed4259">{{.}}</p>{{end}}
<form method="post" action="/user/user/login.html">
<p><input name="username" placeholder="用户名" style="width:100%;padding:10px;margin:8px 0" required></p>
<p><input name="password" type="password" placeholder="密码" style="width:100%;padding:10px;margin:8px 0" required></p>
<p><button type="submit" style="width:100%;padding:11px;background:#ed4259;color:#fff;border:0;border-radius:4px">登录</button></p>
<p>还没有账号？<a href="/user/user/reg.html">注册</a> · <a href="/user/user/forgetpwd.html">忘记密码</a></p></form>
</div></div></div></div></div>
{{template "footer" .}}`

const regTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox" style="max-width:420px;margin:40px auto;padding:30px">
<span class="titmenu">注册</span>
{{with .Data.Err}}<p style="color:#ed4259">{{.}}</p>{{end}}
<form method="post" action="/user/user/reg.html">
<p><input name="username" placeholder="用户名" style="width:100%;padding:10px;margin:8px 0" required></p>
<p><input name="email" id="reg-email" type="email" placeholder="邮箱" style="width:100%;padding:10px;margin:8px 0" required></p>
<p style="display:flex;gap:8px"><input name="code" placeholder="邮箱验证码" style="flex:1;padding:10px;margin:8px 0" required><button type="button" id="send-code" style="padding:10px 14px;margin:8px 0;background:#fff;color:#ed4259;border:1px solid #ed4259;border-radius:4px;cursor:pointer">获取验证码</button></p>
<p id="code-msg" style="color:#888"></p>
<p style="color:#888;font-size:13px;margin:0">验证码邮件可能进垃圾箱，没收到请查看垃圾箱/广告邮件。</p>
<p><input name="password" type="password" placeholder="密码（至少6位）" style="width:100%;padding:10px;margin:8px 0" required></p>
<p><button type="submit" style="width:100%;padding:11px;background:#ed4259;color:#fff;border:0;border-radius:4px">注册</button></p>
<script>
document.getElementById('send-code').addEventListener('click',function(){
 var email=document.getElementById('reg-email').value.trim();
 var msg=document.getElementById('code-msg');
 if(!email){msg.textContent='请先填写邮箱';return;}
 var btn=this;btn.disabled=true;msg.textContent='发送中…';
 fetch('/user/user/sendcode.html',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:'email='+encodeURIComponent(email)})
 .then(function(r){return r.json();}).then(function(d){
  msg.textContent=d.msg;
  if(d.ok){var s=60;btn.textContent=s+'秒后重发';var t=setInterval(function(){s--;if(s<=0){clearInterval(t);btn.disabled=false;btn.textContent='获取验证码';}else{btn.textContent=s+'秒后重发';}},1000);}
  else{btn.disabled=false;}
 }).catch(function(){msg.textContent='发送失败，请稍后再试';btn.disabled=false;});
});
</script>
<p>已有账号？<a href="/user/user/login.html">登录</a> · 注册即同意<a href="/user/user/pact.html">用户服务协议</a></p></form>
</div></div></div></div></div>
{{template "footer" .}}`

const shelfTpl = headTpl + `
<div class="body-bg"><div class="wrap"><div class="containerbox">
<div class="block10"></div>
<div class="wrap1200 history-wrap" data-reading-history-wrap style="display:none">
<div class="history-box"><span class="titmenu">继续阅读</span>
<a href="javascript:;" class="history-clear" data-history-clear>清空记录</a>
<div class="history-list" data-reading-history></div></div></div>
<div class="block10"></div>
<div class="wrap1200"><div class="goodbookbox"><span class="titmenu">我的书架</span>
<div style="padding:16px">{{range .Data.Shelf}}
<div style="display:inline-block;width:130px;margin:10px;text-align:center;vertical-align:top">
<a href="{{.Novel.URL}}"><img src="{{.Novel.Pic}}" style="width:110px;height:146px;object-fit:cover"></a>
<div><a href="{{.Novel.URL}}">{{.Novel.Title}}</a></div>
{{if .ChapterKey}}<div><a href="/book/{{.Novel.ID}}/{{.ChapterKey}}.html">继续阅读</a></div>{{end}}
<form method="post" action="/api/bookshelf/del"><input type="hidden" name="novel_id" value="{{.Novel.ID}}"><button>移出</button></form></div>{{end}}</div>
<div id="shelf" style="padding:16px"></div></div></div>
</div></div></div><div class="block20"></div>
<script>
(function(){var list=[];try{list=JSON.parse(localStorage.getItem('chuxin_bookshelf_v1')||'[]')}catch(e){}
function cv(v){v=String(v==null?'':v);if(v.length>=2&&v.charAt(0)==='"'&&v.charAt(v.length-1)==='"'){try{return JSON.parse(v)}catch(e){return v.slice(1,-1)}}return v}
function esc(v){return cv(v).replace(/[&<>"']/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
list=list.map(function(x){x.title=cv(x.title);x.author=cv(x.author);x.cover=cv(x.cover);x.url=cv(x.url);return x});
try{localStorage.setItem('chuxin_bookshelf_v1',JSON.stringify(list))}catch(e){}
var box=document.getElementById('shelf');
if(!list.length){box.innerHTML='<p>本机书架还是空的，去<a href="/all.html">书库</a>挑一本吧。</p>';return;}
box.innerHTML=list.map(function(x){return '<div style="display:inline-block;width:130px;margin:10px;vertical-align:top;text-align:center">'
 +'<a href="'+esc(x.url)+'"><img src="'+esc(x.cover)+'" style="width:110px;height:146px;object-fit:cover"></a>'
+'<div><a href="'+esc(x.url)+'">'+esc(x.title)+'</a></div><div style="color:#888">'+esc(x.author||'')+'</div></div>'}).join('');})();
</script>
{{template "footer" .}}`

func initTemplates() {
	funcs := template.FuncMap{
		"add":  func(a, b int) int { return a + b },
		"mod3": func(i int) bool { return (i+1)%3 == 0 },
		"chapDate": func(ts int64) string {
			if ts == 0 {
				return ""
			}
			return time.Unix(ts, 0).In(loc).Format("01-02")
		},
		"rankOf": func(title, more string, books []*Novel) rankBlock {
			return rankBlock{Title: title, More: more, Books: books}
		},
		"pageURL": func(base string, page int, d *listData) string {
			sep := "?"
			if strings.Contains(base, "?") {
				sep = "&"
			}
			u := fmt.Sprintf("%s%spage=%d", base, sep, page)
			if d != nil {
				if d.Order != "" {
					u += "&order=" + d.Order
				}
				if d.Serialize != "" {
					u += "&serialize=" + d.Serialize
				}
				if d.Size != "" {
					u += "&size=" + d.Size
				}
				if d.Update != "" {
					u += "&update=" + d.Update
				}
			}
			return u
		},
	}
	shared := headerTpl + footerTpl + bookBlock + rankList + listBook + pagerTpl
	pages := map[string]string{
		"index": indexTpl, "lists": listsTpl, "novel": novelTpl, "reader": readerTpl,
		"search": searchTpl, "rank": rankTpl, "type": typeTpl, "rankhits": rankHitsTpl,
		"newslist": newsTpl, "login": loginTpl, "reg": regTpl, "shelf": shelfTpl,
	}
	for name, body := range pages {
		t := template.Must(template.New(name).Funcs(funcs).Parse(shared + body))
		tmpls[name] = t
	}
	initFeatureTemplates(funcs)
}
