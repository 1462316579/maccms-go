package controller

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type tvQrSearchItem struct {
	Keyword   string
	CreatedAt time.Time
}

var tvQrSearchStore = struct {
	sync.Mutex
	m map[string]tvQrSearchItem
}{m: map[string]tvQrSearchItem{}}

func tvQrSearchCleanLocked() {
	cutoff := time.Now().Add(-10 * time.Minute)
	for k, v := range tvQrSearchStore.m {
		if v.CreatedAt.Before(cutoff) {
			delete(tvQrSearchStore.m, k)
		}
	}
}

func tvQrNewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func TvQrSearchCreate(r *ghttp.Request) {
	tvQrSearchStore.Lock()
	tvQrSearchCleanLocked()
	id := tvQrNewID()
	tvQrSearchStore.m[id] = tvQrSearchItem{CreatedAt: time.Now()}
	tvQrSearchStore.Unlock()

	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if f := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); f != "" {
		host = f
	}
	url := scheme + "://" + host + "/api/tvsearch?id=" + id
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"id": id, "url": url}})
}

func TvQrSearchPoll(r *ghttp.Request) {
	id := strings.TrimSpace(r.Get("id").String())
	if id == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "missing id"})
		return
	}
	tvQrSearchStore.Lock()
	tvQrSearchCleanLocked()
	item, ok := tvQrSearchStore.m[id]
	keyword := ""
	if ok {
		keyword = item.Keyword
		if keyword != "" {
			delete(tvQrSearchStore.m, id) // one-time consume
		}
	}
	tvQrSearchStore.Unlock()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok", "data": g.Map{"keyword": keyword}})
}

func TvQrSearchPush(r *ghttp.Request) {
	id := strings.TrimSpace(r.Get("id").String())
	keyword := strings.TrimSpace(r.Get("keyword").String())
	if id == "" || keyword == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "missing id or keyword"})
		return
	}
	if len([]rune(keyword)) > 100 {
		keyword = string([]rune(keyword)[:100])
	}
	tvQrSearchStore.Lock()
	tvQrSearchCleanLocked()
	item, ok := tvQrSearchStore.m[id]
	if !ok {
		tvQrSearchStore.Unlock()
		r.Response.WriteJson(g.Map{"code": 0, "msg": "expired"})
		return
	}
	item.Keyword = keyword
	tvQrSearchStore.m[id] = item
	tvQrSearchStore.Unlock()
	r.Response.WriteJson(g.Map{"code": 1, "msg": "ok"})
}

func TvQrSearchPage(r *ghttp.Request) {
	id := strings.TrimSpace(r.Get("id").String())
	html := `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>TV搜索</title>
<style>body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:#f6f7fb;margin:0;padding:24px;color:#222}.card{max-width:520px;margin:40px auto;background:#fff;border-radius:16px;padding:24px;box-shadow:0 8px 24px rgba(0,0,0,.08)}h1{margin:0 0 8px;font-size:24px}p{color:#666;margin:0 0 20px}input{width:100%;box-sizing:border-box;padding:14px 16px;font-size:16px;border:1px solid #ddd;border-radius:12px;outline:none}button{width:100%;margin-top:14px;padding:14px 16px;font-size:16px;border:0;border-radius:12px;background:#e53935;color:#fff;font-weight:700}#msg{margin-top:12px;color:#2e7d32;min-height:20px}</style></head>
<body><div class="card"><h1>电视搜索</h1><p>输入关键词后，电视端将自动搜索。</p>
<input id="kw" placeholder="请输入搜索关键词" autofocus>
<button onclick="send()">搜索</button><div id="msg"></div></div>
<script>
const id=` + "`" + `__ID__` + "`" + `;
async function send(){const kw=document.getElementById('kw').value.trim(); if(!kw){document.getElementById('msg').style.color='#c62828';document.getElementById('msg').textContent='请输入关键词';return;}
 const r=await fetch('/api/v1/tv/qrsearch/push',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id,keyword:kw})});
 const j=await r.json().catch(()=>({}));
 document.getElementById('msg').style.color=(j.code==1?'#2e7d32':'#c62828');
 document.getElementById('msg').textContent=(j.code==1?'已发送到电视端，请在电视上查看结果':(j.msg||'发送失败'));
}
document.getElementById('kw').addEventListener('keydown',e=>{if(e.key==='Enter')send();});
</script></body></html>`
	html = strings.Replace(html, "__ID__", id, 1)
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.Write(html)
}
