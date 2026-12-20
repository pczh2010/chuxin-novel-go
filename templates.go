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
<meta name="keywords" content="初心小说">
<meta name="description" content="初心小说">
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
<script type="text/javascript" src="{{.TplPath}}js/reading-history.js?v=20261220"></script>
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
</div></div>
<div class="right-cont-box fr rankdata">
<div class="comment-r-menu"><ul class="fl comment-status">
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=hits+desc" class="r-cream-btn">总人气</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=id+desc" class="r-cream-btn">最新添加</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=update_time+desc" class="r-cream-btn">更新时间</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=recommend+desc" class="r-all-btn">推荐票</a></li>
<li class="orderOther"><a href="{{.Data.BaseURL}}?order=word+desc" class="r-all-btn">字数</a></li>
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
</div></div></div></div>
<div class="work_content clearfixer" id="content-tab">
<div class="header"><div class="tab fl j-content-tab">
<a href="#brief"><span class="on">作品简介</span></a>
<a href="#catalog"><span>目录({{.Data.Novel.ChapterCount}}章)</span></a></div></div>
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
<div class="block20"></div>
<script>
function addShelf(){var k='chuxin_bookshelf_v1';var list=[];try{list=JSON.parse(localStorage.getItem(k)||'[]')}catch(e){}
var item={id:{{.Data.Novel.ID}},title:{{printf "%q" .Data.Novel.Title}},author:{{printf "%q" .Data.Novel.Author}},cover:{{printf "%q" .Data.Novel.Pic}},url:{{printf "%q" .Data.Novel.URL}}};
list=list.filter(function(x){return x.id!==item.id});list.unshift(item);
localStorage.setItem(k,JSON.stringify(list));alert('已加入书架');}
document.querySelectorAll('.j-content-tab a').forEach(function(a){a.addEventListener('click',function(){
document.querySelectorAll('.j-content-tab span').forEach(function(s){s.classList.remove('on')});
a.querySelector('span').classList.add('on');});});
</script>
{{template "footer" .}}`

const readerTpl = `<!DOCTYPE html>
<html><head><meta charset="utf-8">
<meta name="viewport" content="initial-scale=1, maximum-scale=1, user-scalable=no, width=device-width">
<title>{{.Title}}</title>
<link rel="stylesheet" href="/template/reader/{{if .Mobile}}wap{{else}}web{{end}}/css/style.css" type="text/css"/>
<link rel="icon" href="/favicon.ico">
<style>
.cx-reader{max-width:860px;margin:0 auto;padding:16px 20px 60px;line-height:1.9;font-size:18px}
.cx-reader h1{font-size:24px;text-align:center;margin:24px 0}
.cx-reader p{text-indent:2em;margin:0 0 14px}
.cx-nav{display:flex;justify-content:space-between;gap:10px;margin:20px 0;flex-wrap:wrap}
.cx-nav a{padding:8px 18px;border:1px solid #ddd;border-radius:4px;text-decoration:none;color:#333;background:#fff}
.cx-top{display:flex;justify-content:space-between;align-items:center;padding:10px 16px;border-bottom:1px solid #eee;background:#fff}
.cx-top a{text-decoration:none;color:#333}
.cx-top img{height:36px;vertical-align:middle}
</style></head>
<body class="theme-0 w800" data-bid="{{.Data.Novel.URL}}">
<div class="cx-top">
<a href="/"><img src="/logo.png" alt="初心小说"></a>
<span><a href="/">首页</a> &gt; <a href="{{.Data.Novel.CURL}}">{{.Data.Novel.CTitle}}</a> &gt;
<a href="{{.Data.Novel.URL}}">{{.Data.Novel.Title}}</a></span>
<a href="/user/bookshelf/index.html">我的书架</a></div>
<div class="cx-reader">
<div class="cx-nav">
{{if .Data.Prev}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html">上一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回目录</a>{{end}}
<a href="{{.Data.Novel.URL}}#catalog">目录</a>
{{if .Data.Next}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html">下一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回书页</a>{{end}}
</div>
<h1 class="j_chapterName">{{.Data.Chapter.Title}}</h1>
<div class="text-wrap" data-cid="{{.Data.Chapter.Key}}">
{{range .Data.Paras}}<p>{{.}}</p>{{end}}
{{if not .Data.Paras}}<p>本章内容暂时无法显示。</p>{{end}}
</div>
<div class="cx-nav">
{{if .Data.Prev}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html">上一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回目录</a>{{end}}
<a href="{{.Data.Novel.URL}}#catalog">目录</a>
{{if .Data.Next}}<a href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html">下一章</a>{{else}}<a href="{{.Data.Novel.URL}}">返回书页</a>{{end}}
</div></div>
<script>
window.book={Info:{Id:{{.Data.Novel.ID}},Name:{{printf "%q" .Data.Novel.Title}},authorName:{{printf "%q" .Data.Novel.Author}},cover:{{printf "%q" .Data.Novel.Pic}},url:{{printf "%q" .Data.Novel.URL}}},
chapter:{id:{{printf "%q" .Data.Chapter.Key}},title:{{printf "%q" .Data.Chapter.Title}}},
url:{{printf "%q" .Data.Novel.URL}},chapterUrl:"/book/{{.Data.Novel.ID}}/chapterId.html"};
document.addEventListener('keydown',function(e){
{{if .Data.Prev}}if(e.key==='ArrowLeft')location.href="/book/{{.Data.Novel.ID}}/{{.Data.Prev.Key}}.html";{{end}}
{{if .Data.Next}}if(e.key==='ArrowRight')location.href="/book/{{.Data.Novel.ID}}/{{.Data.Next.Key}}.html";{{end}}
});
</script>
<script type="text/javascript" src="{{.TplPath}}js/reading-history.js?v=20261220"></script>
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
<div class="wrap1200"><div class="goodbookbox"><span class="titmenu">文章</span>
<p style="padding:30px">暂无文章</p></div></div>
</div></div></div><div class="block20"></div>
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
<p>还没有账号？<a href="/user/user/reg.html">注册</a></p></form>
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
<p><input name="password" type="password" placeholder="密码（至少6位）" style="width:100%;padding:10px;margin:8px 0" required></p>
<p><button type="submit" style="width:100%;padding:11px;background:#ed4259;color:#fff;border:0;border-radius:4px">注册</button></p>
<p>已有账号？<a href="/user/user/login.html">登录</a></p></form>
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
<div id="shelf" style="padding:16px"></div></div></div>
</div></div></div><div class="block20"></div>
<script>
(function(){var list=[];try{list=JSON.parse(localStorage.getItem('chuxin_bookshelf_v1')||'[]')}catch(e){}
var box=document.getElementById('shelf');
if(!list.length){box.innerHTML='<p>书架还是空的，去<a href="/all.html">书库</a>挑一本吧。</p>';return;}
box.innerHTML=list.map(function(x){return '<div style="display:inline-block;width:130px;margin:10px;vertical-align:top;text-align:center">'
+'<a href="'+x.url+'"><img src="'+x.cover+'" style="width:110px;height:146px;object-fit:cover"></a>'
+'<div><a href="'+x.url+'">'+x.title+'</a></div><div style="color:#888">'+(x.author||'')+'</div></div>'}).join('');})();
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
	initAdminTemplates(funcs)
}
