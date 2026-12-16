package maxchat

import (
	"context"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Only the provider's interactive challenge goes to the browser. The MAX
// connection, phone, login code, password and session stay in the desktop app.
var checkPage = template.Must(template.New("check").Parse(`<!doctype html>
<html lang="ru"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Проверка MAX · SINAPS CRM</title>
<style>body{background:#101216;color:#eef0f5;font:16px system-ui;margin:6vh auto;width:min(92vw,540px)}h1{font-size:24px}p{color:#bbc2cd;line-height:1.5}button{font:inherit;background:#c8f25a;color:#101216;border:0;border-radius:12px;padding:12px 18px;cursor:pointer;margin-bottom:16px}iframe{width:100%;height:540px;border:none;background:white;border-radius:18px}</style>
<h1>Вход в MAX</h1>
<p id="state" role="status">Загружаем проверку MAX… Если она недоступна, можно перейти на QR в CRM.</p>
<button id="qr" type="button">Перейти на QR в CRM</button>
<iframe hidden title="Проверка MAX" referrerpolicy="no-referrer" sandbox="allow-scripts allow-same-origin allow-forms"></iframe>
<script nonce="{{.Nonce}}">
const frame=document.querySelector('iframe'), state=document.querySelector('#state'), target=new URL({{.Link}})
target.searchParams.set('origin',location.origin)
target.searchParams.set('variant','block')
target.searchParams.set('lang_id','0')
target.searchParams.set('scheme','light')
let done=false
const qr=document.querySelector('#qr')
function unavailable(){
 if(done)return
 frame.hidden=true
 state.textContent='Проверка MAX не загрузилась. Перейдите на QR и откройте в приложении MAX на телефоне «Настройки → Устройства».'
}
const timeout=setTimeout(unavailable,12000)
window.addEventListener('securitypolicyviolation',e=>{if(e.effectiveDirective==='frame-src')unavailable()})
window.addEventListener('message',event=>{
 if(done || event.origin!==target.origin || event.source!==frame.contentWindow || event.data?.type!=='vk-sak-sdk')return
 const {handler,params}=event.data
 if(handler==='common: load'||handler==='common: resize'){
   clearTimeout(timeout)
   state.textContent='Пройдите проверку и вернитесь в SINAPS CRM. Вводите код и пароль только в CRM.'
   frame.hidden=false
   if(Number.isFinite(params?.height))frame.style.height=Math.max(280,Math.min(850,params.height))+'px'
 }
 if(['VKCaptchaCloseCaptcha','common: close','common: error'].includes(handler))unavailable()
 if(handler==='VKCaptchaGetResult' && typeof params?.token==='string' && params.token)finish(params.token,false)
})
qr.onclick=()=>finish('',true)
async function finish(result,switchQR){
 if(done)return
 done=true
 clearTimeout(timeout)
 qr.hidden=true
 frame.remove()
 try{
 const reply=await fetch(location.pathname+(switchQR?'?qr=1':''),{method:'POST',headers:{'Content-Type':'text/plain'},body:result||''})
 if(!reply.ok)throw Error()
 state.textContent=switchQR?'Вернитесь в SINAPS CRM. Отсканируйте QR-код в разделе «Подключения → MAX».':'Проверка завершена. Вернитесь в SINAPS CRM. Эту вкладку можно закрыть.'
 }catch{state.textContent='Сеанс проверки завершён. Начните вход заново в SINAPS CRM.'}
}
frame.src=target.href
</script></html>`))

func challengeOrigin(link string) (string, error) {
	u, err := url.Parse(link)
	if err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" {
		for _, domain := range []string{"max.ru", "oneme.ru", "vk.com", "vk.ru", "vkcaptcha.ru"} {
			if u.Hostname() == domain || strings.HasSuffix(u.Hostname(), "."+domain) {
				return "https://" + u.Host, nil
			}
		}
	}
	return "", errors.New("неизвестный адрес проверки MAX. Используйте вход по QR")
}

var errUseQR = errors.New("выбран вход по QR")

type verificationResult struct {
	token string
	qr    bool
}

func (c *Client) SwitchToQR() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.verification != nil {
		select {
		case c.verification <- verificationResult{qr: true}:
			return nil
		default:
		}
	}
	return errors.New("проверка уже завершена")
}

func (c *Client) verify(ctx context.Context, link string) (string, error) {
	provider, err := challengeOrigin(link)
	if err != nil {
		return "", err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", errors.New("не удалось открыть локальную страницу проверки MAX")
	}
	host := listener.Addr().String()
	origin := "http://" + host
	path := "/" + uuid.NewString()
	answers := make(chan verificationResult, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method == http.MethodGet {
			nonce := uuid.NewString()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; frame-src "+provider+"; connect-src 'self'; style-src 'unsafe-inline'; script-src 'nonce-"+nonce+"'")
			_ = checkPage.Execute(w, struct{ Nonce, Link string }{nonce, link})
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Origin") != origin {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
		if err != nil {
			w.WriteHeader(400)
			return
		}
		select {
		case answers <- verificationResult{token: string(b), qr: r.URL.Query().Get("qr") == "1"}:
			w.WriteHeader(204)
		default:
			w.WriteHeader(409)
		}
	})
	srv := http.Server{Handler: handler, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if srv.Shutdown(stop) != nil {
			_ = srv.Close()
		}
		c.mu.Lock()
		c.verification = nil
		c.status.Verifying = false
		c.verifyURL = ""
		c.mu.Unlock()
		c.emit("max:status", c.Status())
	}()
	go func() { _ = srv.Serve(listener) }()
	c.mu.Lock()
	c.verification = answers
	c.status.Verifying = true
	c.verifyURL = origin + path
	c.mu.Unlock()
	c.emit("max:status", c.Status())
	if err := c.OpenVerification(); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-answers:
		if answer.qr {
			return "", errUseQR
		}
		if answer.token == "" {
			return "", errors.New("проверка MAX не завершена")
		}
		return answer.token, nil
	}
}

func (c *Client) OpenVerification() error {
	c.mu.Lock()
	page := c.verifyURL
	c.mu.Unlock()
	if page == "" || c.OpenBrowser == nil {
		return errors.New("проверка MAX недоступна")
	}
	c.OpenBrowser(page)
	return nil
}
