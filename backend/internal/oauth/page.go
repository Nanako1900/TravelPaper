package oauth

import (
	"bytes"
	"html/template"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type page struct {
	Login, Offline, Local                      bool
	Nonce, CSRF, RequestID, User, Client, Host string
	Books                                      []book
}

func render(w http.ResponseWriter, r *http.Request, view page) {
	view.Nonce = core.RandomToken()
	var html bytes.Buffer
	if err := consentPage.Execute(&html, view); err != nil {
		failure(w, r, "render consent page", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; "+
		"form-action 'none'; connect-src 'self'; style-src 'nonce-"+view.Nonce+"'; script-src 'nonce-"+view.Nonce+"'")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(html.Bytes())
}

var consentPage = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
{{if not .Login}}<meta name="csrf-token" content="{{.CSRF}}">{{end}}
<title>连接旅书</title>
<style nonce="{{.Nonce}}">
* { box-sizing:border-box }
body { margin:0; color:#1e3732; background:#f6f6ef; font:1rem/1.65 system-ui,sans-serif }
main { max-width:36rem; margin:auto; padding:1.2rem }
h1 { font-size:1.55rem; margin:.6rem 0 }
p { margin:.6rem 0 }
bdi { overflow-wrap:anywhere }
fieldset { margin:1rem 0; padding:.65rem 1rem; border:1px solid #c4d1c9; background:white; border-radius:.7rem; min-width:0 }
legend { font-weight:bold }
label { display:block; padding:.5rem 0; cursor:pointer }
input { accent-color:#125a49; font:inherit }
input[type=text] { display:block; width:100%; margin:.35rem 0; padding:.6rem }
footer { display:flex; gap:.8rem; margin-top:1.2rem }
button { padding:.6rem 1.25rem; color:#125a49; background:white; border:1px solid #125a49; border-radius:.45rem; font:inherit; cursor:pointer }
button:last-child { background:#125a49; color:white }
button:disabled { opacity:.6 }
small { color:#3f5e57 }
[role=alert] { color:#9a2d10 }
</style>
</head>
<body>
<main>
{{if .Login}}
<h1>登录旅书</h1>
<p>当前为本地开发模式。输入名字后，再选择要授权的旅书和权限。</p>
<form method="post">
<label>名字<input name="name" type="text" required autocomplete="off"></label>
<footer><button type="submit">登录并继续</button></footer>
</form>
<p role="alert" hidden>登录未成功，请检查名字后再试。</p>
{{else}}
<h1>允许这个应用连接旅书吗？</h1>
{{if .User}}<p>当前账号为 <bdi>{{.User}}</bdi>。</p>{{end}}
<p>应用自称为 <bdi>{{.Client}}</bdi>，旅书未核实它的身份。</p>
<p>操作后将返回 <strong><bdi dir="ltr">{{.Host}}</bdi></strong>。请核对地址，只授权给你信任的应用。如果没有发起这次连接，请直接关闭页面。</p>
{{if .Local}}<p>这是本机地址。请确认你已在当前设备上打开要连接的应用。</p>{{end}}
{{if .Offline}}<p>你离线时，应用也能继续访问。你可以随时断开连接。</p>{{else}}<p>本次授权有效期为一小时。你可以随时断开连接。</p>{{end}}
<form method="post">
<input type="hidden" name="request_id" value="{{.RequestID}}">
<fieldset>
<legend>允许访问哪些旅书？</legend>
<small>最多选择一百本。不勾选时，应用无法访问已有旅书。</small>
{{range .Books}}<label><input type="checkbox" name="book_ids" value="{{.ID}}"> <bdi>{{.Title}}</bdi></label>
{{else}}<p>暂时没有可以选择的旅书。</p>{{end}}
</fieldset>
<fieldset>
<legend>允许做什么？</legend>
<small>只读也能查看所选旅书的行程、预订和账目，包括你自己的个人花费。</small>
<label><input type="radio" name="access" value="read" checked> 只读</label>
<label><input type="radio" name="access" value="write"> 可以修改</label>
<label><input type="checkbox" disabled name="can_create_books" value="true"> 可以替我开新书（需同时选择“可以修改”）</label>
<label><input type="checkbox" name="hold_changes" value="true"> 改动先等我确认</label>
<small>未开启确认时，普通改动会立即生效，同行人也能看到。大批改动和涉及已结清账目的改动仍需确认。</small>
</fieldset>
<footer>
<button type="submit" name="decision" value="deny">拒绝</button>
<button type="submit" name="decision" value="allow">同意连接</button>
</footer>
</form>
<p role="alert" hidden>未能完成授权。请检查所选旅书，或从应用重新发起连接。</p>
{{end}}
<noscript>请启用浏览器脚本后重试。</noscript>
</main>
<script nonce="{{.Nonce}}">
const form = document.querySelector('form')
{{if not .Login}}
const createBooks = form.elements.namedItem('can_create_books')
function syncBookCreation() {
  createBooks.disabled = form.elements.namedItem('access').value !== 'write'
  if (createBooks.disabled) createBooks.checked = false
}
form.addEventListener('change', syncBookCreation)
syncBookCreation()
{{end}}
form.addEventListener('submit', async event => {
  event.preventDefault()
  const data = new FormData(form)
  const buttons = form.querySelectorAll('button')
  buttons.forEach(button => button.disabled = true)
  const options = {method:'POST', credentials:'same-origin', redirect:'error'}
  try {
    {{if .Login}}
    options.headers = {'Content-Type':'application/json'}
    options.body = JSON.stringify({name:data.get('name')})
    const response = await fetch('/auth/dev-login', options)
    if (response.status !== 204) throw new Error()
    location.reload()
    {{else}}
    data.set('decision', event.submitter.value)
    if (data.get('decision') === 'allow' && data.getAll('book_ids').length > 100) throw new Error()
    options.headers = {'X-TP-CSRF':document.querySelector('meta[name=csrf-token]').content}
    options.body = new URLSearchParams(data)
    const response = await fetch('/oauth/authorize', options)
    if (!response.ok) throw new Error()
    const result = await response.json()
    location.assign(result.redirect_to)
    {{end}}
  } catch {
    document.querySelector('[role=alert]').hidden = false
    buttons.forEach(button => button.disabled = false)
  }
})
</script>
</body>
</html>`))
