package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sinaps-crm/internal/config"
	"sinaps-crm/internal/dataio"
	"sinaps-crm/internal/maxchat"
	"sinaps-crm/internal/plugins"
	"sinaps-crm/internal/store"
	"sinaps-crm/internal/telegram"
	"sinaps-crm/internal/whatsapp"
)

const version = "0.7.0"

// App — всё, что видит фронт: каждый экспортируемый метод доступен как
// window.go.main.App.<Method>() и возвращает Promise.
type App struct {
	ctx     context.Context
	dataDir string
	st      *store.Store
	tg      *telegram.Client
	wa      *whatsapp.Client
	mx      *maxchat.Client
	cfg     *config.Store

	autoOnce sync.Once

	bmu      sync.Mutex
	bc       broadcastState
	bcCancel context.CancelFunc

	pmu     sync.RWMutex
	plugins []plugins.Entry // последнее чтение папки плагинов

	ntf notifyState // плагин «Уведомления на телефон»
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	a.dataDir = filepath.Join(base, "SINAPS-CRM")
	_ = os.MkdirAll(a.dataDir, 0o700)

	dbPath := filepath.Join(a.dataDir, "crm.db")
	applyPendingRestore(dbPath)
	a.st, err = store.Open(dbPath)
	if err != nil {
		runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type: runtime.ErrorDialog, Title: "База данных", Message: err.Error(),
		})
		runtime.Quit(ctx)
		return
	}
	a.tg = telegram.New(a.st, a.dataDir, a.emit)
	a.wa = whatsapp.New(a.st, a.dataDir, a.emit)
	a.mx = maxchat.New(a.st, a.dataDir, a.emit)
	a.mx.OpenBrowser = func(page string) { runtime.BrowserOpenURL(ctx, page) }
	if a.wa.HasSession() { // подключались раньше — восстанавливаем без QR
		go func() { _ = a.wa.Start(ctx) }()
	}

	if a.cfg, err = config.Load(a.dataDir); err != nil {
		a.cfg, _ = config.Load(os.TempDir()) // крайний случай: настройки не сохранятся между запусками
	}
	a.applyWindowTheme(a.cfg.Get().Theme)

	// файлы, перетащенные в окно, — фронт откроет их в окне отправки
	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		if len(paths) > 0 {
			runtime.EventsEmit(ctx, "files:dropped", paths)
		}
	})
	a.loadPlugins()

	// ключи уже сохранены — подключаемся сразу
	if id, _ := strconv.Atoi(a.st.Get(ctx, "tg_api_id")); id != 0 {
		_ = a.tg.Start(id, a.st.Get(ctx, "tg_api_hash"))
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.ntf.quitting.Store(true)
	if a.ntf.hub != nil {
		a.ntf.hub.Stop()
	}
	a.StopBroadcast()
	if a.tg != nil {
		a.tg.Stop()
	}
	if a.mx != nil {
		a.mx.Cancel()
	}
	if a.wa != nil {
		a.wa.Stop()
	}
	if a.st != nil {
		_ = a.st.Close()
	}
}

func (a *App) emit(event string, data any) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, event, data)
	a.notifyHook(event, data)
	// после входа один раз тихо докачиваем выбранную папку
	if s, ok := data.(telegram.Status); ok && event == "tg:status" && s.State == telegram.StateReady {
		a.autoOnce.Do(func() { go a.autoSync() })
	}
}

func (a *App) autoSync() {
	if a.st.Get(a.ctx, "auto_sync") == "0" {
		return
	}
	fid, _ := strconv.Atoi(a.st.Get(a.ctx, "tg_folder_id"))
	if fid == 0 {
		return
	}
	time.Sleep(2 * time.Second)
	res, err := a.tg.Sync(a.ctx, fid, a.historyLimit())
	if err != nil {
		a.emit("sync:warn", "Автосинхронизация: "+err.Error())
		return
	}
	a.emit("sync:done", res)
}

// ---------- общее ----------

type Info struct {
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
}

func (a *App) GetInfo() Info { return Info{Version: version, DataDir: a.dataDir} }

func (a *App) OpenDataDir() error { return openPath(a.dataDir) }

// openPath открывает файл или папку программой по умолчанию.
func openPath(p string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	return cmd.Start()
}

type Settings struct {
	Background   bool   `json:"background"`
	TgAPIID      int    `json:"tgApiId"`
	HasAPIHash   bool   `json:"hasApiHash"`
	TgFolderID   int    `json:"tgFolderId"`
	TgFolderName string `json:"tgFolderName"`
	HistoryLimit int    `json:"historyLimit"`
	AutoSync     bool   `json:"autoSync"`
	DailyLimit   int    `json:"dailyLimit"`
	Template     string `json:"template"`
}

const defaultTemplate = "{name}, здравствуйте! Это Тимур, SINAPS. Делаю ботов и ИИ-автоматизацию для бизнеса: запись клиентов, ответы 24/7, заявки сразу в таблицу. Если есть что автоматизировать — подскажу бесплатно. Актуально?"

func (a *App) GetSettings() Settings {
	ctx := a.ctx
	id, _ := strconv.Atoi(a.st.Get(ctx, "tg_api_id"))
	fid, _ := strconv.Atoi(a.st.Get(ctx, "tg_folder_id"))
	tpl := a.st.Get(ctx, "bc_template")
	if tpl == "" {
		tpl = defaultTemplate
	}
	return Settings{
		Background: a.keepInBackground(),
		TgAPIID:    id, HasAPIHash: a.st.Get(ctx, "tg_api_hash") != "",
		TgFolderID: fid, TgFolderName: a.st.Get(ctx, "tg_folder_name"),
		HistoryLimit: a.historyLimit(), AutoSync: a.st.Get(ctx, "auto_sync") != "0",
		DailyLimit: a.dailyLimit(), Template: tpl,
	}
}

type SettingsPatch struct {
	Background   *bool `json:"background"`
	HistoryLimit *int  `json:"historyLimit"`
	AutoSync     *bool `json:"autoSync"`
	DailyLimit   *int  `json:"dailyLimit"`
}

func (a *App) SaveSettings(p SettingsPatch) error {
	if p.Background != nil {
		if a.cfg == nil {
			return errors.New("настройки недоступны")
		}
		if _, err := a.cfg.Update(func(cfg *config.Config) { cfg.Background = *p.Background }); err != nil {
			return err
		}
	}
	if p.HistoryLimit != nil {
		_ = a.st.Set(a.ctx, "history_limit", strconv.Itoa(clamp(*p.HistoryLimit, 20, 2000)))
	}
	if p.AutoSync != nil {
		v := "1"
		if !*p.AutoSync {
			v = "0"
		}
		_ = a.st.Set(a.ctx, "auto_sync", v)
	}
	if p.DailyLimit != nil {
		_ = a.st.Set(a.ctx, "daily_limit", strconv.Itoa(clamp(*p.DailyLimit, 1, 50)))
	}
	return nil
}

func (a *App) historyLimit() int {
	n, _ := strconv.Atoi(a.st.Get(a.ctx, "history_limit"))
	if n == 0 {
		return 200
	}
	return n
}

func (a *App) dailyLimit() int {
	n, _ := strconv.Atoi(a.st.Get(a.ctx, "daily_limit"))
	if n == 0 {
		return 20
	}
	return n
}

// ---------- Telegram ----------

func (a *App) TgStatus() telegram.Status { return a.tg.Status() }

func (a *App) TgSaveKeys(apiID int, apiHash string) error {
	apiHash = strings.TrimSpace(apiHash)
	if apiHash == "" {
		apiHash = a.st.Get(a.ctx, "tg_api_hash") // оставили поле пустым — берём сохранённый
	}
	if apiID == 0 || apiHash == "" {
		return errors.New("укажите API ID и API Hash с my.telegram.org")
	}
	_ = a.st.Set(a.ctx, "tg_api_id", strconv.Itoa(apiID))
	_ = a.st.Set(a.ctx, "tg_api_hash", apiHash)
	return a.tg.Start(apiID, apiHash)
}

func (a *App) TgSendCode(phone string) error { return a.tg.SendCode(a.ctx, phone) }
func (a *App) TgSignIn(code string) error    { return a.tg.SignIn(a.ctx, code) }
func (a *App) TgResendCode() error           { return a.tg.ResendCode(a.ctx) }
func (a *App) TgStartQR() error              { return a.tg.StartQR() }
func (a *App) TgCancelQR()                   { a.tg.CancelQR() }
func (a *App) TgPassword(pwd string) error   { return a.tg.Password(a.ctx, pwd) }

func (a *App) TgLogout() error {
	a.autoOnce = sync.Once{}
	return a.tg.Logout(a.ctx)
}

func (a *App) TgFolders() ([]telegram.Folder, error) { return a.tg.Folders(a.ctx) }

func (a *App) SyncFolder(folderID int, folderName string) (telegram.SyncResult, error) {
	_ = a.st.Set(a.ctx, "tg_folder_id", strconv.Itoa(folderID))
	_ = a.st.Set(a.ctx, "tg_folder_name", folderName)
	return a.tg.Sync(a.ctx, folderID, a.historyLimit())
}

func (a *App) FolderChats(folderID int) ([]telegram.FolderChat, error) {
	return a.tg.FolderChats(a.ctx, folderID)
}

// HideChats убирает выбранные чаты только из CRM. Папка в Telegram НЕ меняется;
// при синхронизации скрытые чаты пропускаются.
func (a *App) HideChats(chats map[string]string) (int, error) {
	n, err := a.st.HideChats(a.ctx, "tg", chats)
	a.emit("chats:changed", nil)
	return n, err
}

// UnhideChats — вернуть скрытые чаты; подтянутся при следующей синхронизации.
func (a *App) UnhideChats(extIDs []string) error {
	return a.st.UnhideChats(a.ctx, "tg", extIDs)
}

func (a *App) Resync() (telegram.SyncResult, error) {
	fid, _ := strconv.Atoi(a.st.Get(a.ctx, "tg_folder_id"))
	if fid == 0 {
		return telegram.SyncResult{}, errors.New("сначала выберите папку на экране «Подключения»")
	}
	return a.tg.Sync(a.ctx, fid, a.historyLimit())
}

// ---------- CRM ----------

func (a *App) ListChats(channel, search string) ([]store.Chat, error) {
	return a.st.Chats(a.ctx, channel, search)
}

type ChatView struct {
	Chat     store.Chat      `json:"chat"`
	Messages []store.Message `json:"messages"`
	Events   []store.Event   `json:"events"`
	// Receipts — чеки клиента; nil, если плагин «Чеки» выключен.
	Receipts []store.Receipt `json:"receipts"`
}

func (a *App) GetChat(id int64) (ChatView, error) {
	c, err := a.st.Chat(a.ctx, id)
	if err != nil {
		return ChatView{}, err
	}
	msgs, err := a.st.Messages(a.ctx, id, 500)
	if err != nil {
		return ChatView{}, err
	}
	ev, _ := a.st.Events(a.ctx, id)
	v := ChatView{Chat: c, Messages: msgs, Events: ev}
	if a.pluginActive(chekiID) {
		v.Receipts, _ = a.st.Receipts(a.ctx, id, 0)
	}
	return v, nil
}

func (a *App) UpdateChat(id int64, p store.ChatPatch) error {
	if err := a.st.PatchChat(a.ctx, id, p); err != nil {
		return err
	}
	a.emit("chats:changed", nil)
	return nil
}

func (a *App) MarkRead(id int64) error {
	if err := a.st.MarkRead(a.ctx, id); err != nil {
		return err
	}
	a.emit("chats:changed", nil)
	return nil
}

// DeleteChat убирает чат из CRM и запоминает его как скрытый,
// чтобы синхронизация не вернула. Telegram не трогается.
func (a *App) DeleteChat(id int64) error {
	c, err := a.st.Chat(a.ctx, id)
	if err != nil {
		return err
	}
	if _, err := a.st.HideChats(a.ctx, c.Channel, map[string]string{c.ExtID: c.Title}); err != nil {
		return err
	}
	a.emit("chats:changed", nil)
	return nil
}

func (a *App) SendMessage(id int64, text string) error {
	c, err := a.st.Chat(a.ctx, id)
	if err != nil {
		return err
	}
	if err := a.sendText(c, text); err != nil {
		return err
	}
	_ = a.st.LogSend(a.ctx, id, "reply")
	_ = a.st.MarkRead(a.ctx, id)
	if c.Stage == "new" {
		s := "sent"
		_ = a.st.PatchChat(a.ctx, id, store.ChatPatch{Stage: &s})
	}
	a.emit("chats:changed", nil)
	return nil
}

func (a *App) Stats() (store.Stats, error) { return a.st.Stats(a.ctx) }

// DeleteMessage — удалить сообщение у обоих в мессенджере и из CRM.
func (a *App) DeleteMessage(chatID, msgID int64) error { return a.RemoveMessage(chatID, msgID, "all") }

// RemoveMessage удаляет сообщение (своё или клиента).
//
//	mode "crm" — только из CRM: в мессенджере остаётся, синхронизация не вернёт;
//	mode "all" — у обоих в мессенджере. Telegram: в личке можно и сообщение клиента;
//	WhatsApp: только свои.
func (a *App) RemoveMessage(chatID, msgID int64, mode string) error {
	c, err := a.st.Chat(a.ctx, chatID)
	if err != nil {
		return err
	}
	if mode != "all" {
		if err := a.st.HideMessage(a.ctx, chatID, msgID); err != nil {
			return err
		}
		a.emit("message:deleted", store.DeleteResult{ChatID: chatID, Removed: []int64{msgID}, Marked: []int64{}})
		a.emit("chats:changed", nil)
		return nil
	}
	switch c.Channel {
	case "wa":
		return a.wa.DeleteMessage(a.ctx, c, msgID)
	case "tg":
		return a.tg.DeleteMessage(a.ctx, c, msgID)
	}
	return errors.New("у этого клиента нет чата в мессенджере — можно убрать только из CRM")
}

// ---------- фото ----------

// mediaHandler отдаёт фото по адресу /media/{chatId}/{msgId}.
// Файл качается из Telegram один раз при первом показе и дальше берётся с диска.
func (a *App) mediaHandler() http.Handler {
	var locks sync.Map
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) == 2 && parts[0] == "cheki-file" {
			a.serveReceiptFile(w, r, parts[1]) // плагин «Чеки»: просмотр файла чека
			return
		}
		if len(parts) != 3 || parts[0] != "media" {
			http.NotFound(w, r)
			return
		}
		chatID, err1 := strconv.ParseInt(parts[1], 10, 64)
		msgID, err2 := strconv.ParseInt(parts[2], 10, 64)
		if err1 != nil || err2 != nil || a.st == nil {
			http.NotFound(w, r)
			return
		}
		path := filepath.Join(a.dataDir, "media", parts[1], parts[2]+".jpg")

		mu, _ := locks.LoadOrStore(path, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()

		if _, err := os.Stat(path); err != nil {
			m, err := a.st.MessageByMsg(r.Context(), chatID, msgID)
			if err != nil || m.MediaKind != "photo" {
				http.NotFound(w, r)
				return
			}
			c, err := a.st.Chat(r.Context(), chatID)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
			defer cancel()
			if err := a.downloadMedia(ctx, c, m, path); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(w, r, path)
	})
}

// ---------- рассылки ----------

type broadcastState struct {
	Running   bool   `json:"running"`
	Total     int    `json:"total"`
	Done      int    `json:"done"`
	Failed    int    `json:"failed"`
	Current   string `json:"current"`
	NextAt    int64  `json:"nextAt"`
	LastError string `json:"lastError"`
}

type BroadcastInfo struct {
	broadcastState
	SentToday  int `json:"sentToday"`
	DailyLimit int `json:"dailyLimit"`
}

type BroadcastReq struct {
	Template string  `json:"template"`
	ChatIDs  []int64 `json:"chatIds"`
}

func (a *App) BroadcastStatus() BroadcastInfo {
	a.bmu.Lock()
	s := a.bc
	a.bmu.Unlock()
	return BroadcastInfo{broadcastState: s, SentToday: a.st.SentToday(a.ctx, "broadcast"), DailyLimit: a.dailyLimit()}
}

// PreviewTemplate — как сообщение увидит конкретный клиент.
func (a *App) PreviewTemplate(tpl string, chatID int64) string {
	c, err := a.st.Chat(a.ctx, chatID)
	if err != nil {
		return render(tpl, store.Chat{})
	}
	return render(tpl, c)
}

func (a *App) StartBroadcast(req BroadcastReq) error {
	if strings.TrimSpace(req.Template) == "" {
		return errors.New("шаблон пустой")
	}
	if len(req.ChatIDs) == 0 {
		return errors.New("выберите получателей")
	}
	if a.tg.Status().State != telegram.StateReady {
		return errors.New("Telegram не подключён")
	}
	_ = a.st.Set(a.ctx, "bc_template", req.Template)

	left := a.dailyLimit() - a.st.SentToday(a.ctx, "broadcast")
	if left <= 0 {
		return fmt.Errorf("дневной лимит %d сообщений исчерпан — продолжим завтра", a.dailyLimit())
	}
	ids := req.ChatIDs
	if len(ids) > left {
		ids = ids[:left]
	}

	a.bmu.Lock()
	if a.bc.Running {
		a.bmu.Unlock()
		return errors.New("рассылка уже идёт")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.bcCancel = cancel
	a.bc = broadcastState{Running: true, Total: len(ids)}
	a.bmu.Unlock()
	a.emitBroadcast()

	go a.runBroadcast(ctx, req.Template, ids)
	return nil
}

func (a *App) StopBroadcast() {
	a.bmu.Lock()
	if a.bcCancel != nil {
		a.bcCancel()
	}
	a.bmu.Unlock()
}

func (a *App) runBroadcast(ctx context.Context, tpl string, ids []int64) {
	defer func() {
		a.bmu.Lock()
		a.bc.Running, a.bc.Current, a.bc.NextAt = false, "", 0
		a.bcCancel = nil
		a.bmu.Unlock()
		a.emitBroadcast()
	}()

	for i, id := range ids {
		if ctx.Err() != nil {
			return
		}
		c, err := a.st.Chat(ctx, id)
		if err != nil {
			continue
		}
		if c.Channel != "tg" {
			continue
		}
		a.setBC(func(s *broadcastState) { s.Current, s.NextAt = c.Title, 0 })

		err = a.tg.Send(ctx, c, render(tpl, c))
		if err != nil {
			a.setBC(func(s *broadcastState) { s.Failed++; s.LastError = c.Title + ": " + err.Error() })
			_ = a.st.AddEvent(ctx, id, "broadcast", "Рассылка не ушла: "+err.Error())
			if strings.Contains(err.Error(), "PEER_FLOOD") {
				return // Telegram недоволен — останавливаемся сразу
			}
		} else {
			_ = a.st.LogSend(ctx, id, "broadcast")
			_ = a.st.AddEvent(ctx, id, "broadcast", "Отправлена рассылка")
			if c.Stage == "new" {
				s := "sent"
				_ = a.st.PatchChat(ctx, id, store.ChatPatch{Stage: &s})
			}
			a.setBC(func(s *broadcastState) { s.Done++ })
			a.emit("chats:changed", nil)
		}

		if i == len(ids)-1 {
			return
		}
		// случайная пауза 40–90 с — не похоже на бота
		wait := time.Duration(40+rand.Intn(51)) * time.Second
		a.setBC(func(s *broadcastState) { s.Current, s.NextAt = "", time.Now().Add(wait).Unix() })
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) setBC(f func(*broadcastState)) {
	a.bmu.Lock()
	f(&a.bc)
	a.bmu.Unlock()
	a.emitBroadcast()
}

func (a *App) emitBroadcast() { runtime.EventsEmit(a.ctx, "broadcast:status", a.BroadcastStatus()) }

func render(tpl string, c store.Chat) string {
	first := strings.TrimSpace(c.Title)
	if f := strings.Fields(first); len(f) > 0 {
		first = f[0]
	}
	if first == "" {
		first = "Здравствуйте"
	}
	return strings.NewReplacer("{name}", first, "{title}", c.Title, "{username}", c.Username).Replace(tpl)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---------- настройки приложения (config.json) ----------

func (a *App) GetConfig() config.Config { return a.cfg.Get() }

func (a *App) SetTheme(theme string) (config.Config, error) {
	c, err := a.cfg.Update(func(c *config.Config) { c.Theme = theme })
	a.applyWindowTheme(c.Theme)
	return c, err
}

// applyWindowTheme красит фон окна под тему, чтобы не мигало при загрузке.
func (a *App) applyWindowTheme(theme string) {
	if theme == config.ThemeLight {
		runtime.WindowSetBackgroundColour(a.ctx, 245, 246, 248, 255)
		runtime.WindowSetLightTheme(a.ctx)
		return
	}
	runtime.WindowSetBackgroundColour(a.ctx, 13, 14, 17, 255)
	runtime.WindowSetDarkTheme(a.ctx)
}

// ---------- файлы ----------

type FileInfo struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	IsImage bool   `json:"isImage"`
	TooBig  bool   `json:"tooBig"`
}

func (a *App) FileInfo(path string) (FileInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return FileInfo{}, err
	}
	if st.IsDir() {
		return FileInfo{}, errors.New("это папка — выберите файл")
	}
	return FileInfo{Path: path, Name: filepath.Base(path), Size: st.Size(),
		IsImage: telegram.IsImage(path), TooBig: st.Size() > telegram.MaxUpload}, nil
}

// PickFile — системный диалог выбора файла (скрепка). Пустая строка — отмена.
func (a *App) PickFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Отправить файл"})
}

// SendFile отправляет файл в чат. Прогресс — событие upload:progress.
func (a *App) SendFile(chatID int64, path, caption string, asPhoto bool) error {
	c, err := a.st.Chat(a.ctx, chatID)
	if err != nil {
		return err
	}
	last := time.Time{}
	if c.Channel == "max" {
		return errors.New("MAX доступен только для чтения")
	}
	send := a.tg.SendFile
	if c.Channel == "wa" {
		send = a.wa.SendFile
	}
	err = send(a.ctx, c, path, caption, asPhoto, func(done, total int64) {
		if time.Since(last) > 150*time.Millisecond || done == total {
			last = time.Now()
			runtime.EventsEmit(a.ctx, "upload:progress", map[string]any{"chatId": chatID, "done": done, "total": total})
		}
	})
	if err != nil {
		return err
	}
	_ = a.st.LogSend(a.ctx, chatID, "reply")
	_ = a.st.MarkRead(a.ctx, chatID)
	if c.Stage == "new" {
		s := "sent"
		_ = a.st.PatchChat(a.ctx, chatID, store.ChatPatch{Stage: &s})
	}
	a.emit("chats:changed", nil)
	return nil
}

// OpenAttachment скачивает файл из сообщения (один раз) и открывает его.
func (a *App) OpenAttachment(chatID, msgID int64) error {
	m, err := a.st.MessageByMsg(a.ctx, chatID, msgID)
	if err != nil || m.MediaKind != "file" {
		return errors.New("в сообщении нет файла")
	}
	c, err := a.st.Chat(a.ctx, chatID)
	if err != nil {
		return err
	}
	name := safeName(m.FileName)
	path := filepath.Join(a.dataDir, "media", strconv.FormatInt(chatID, 10), fmt.Sprintf("%d_%s", msgID, name))
	if _, err := os.Stat(path); err != nil {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Minute)
		defer cancel()
		if err := a.downloadMedia(ctx, c, m, path); err != nil {
			return err
		}
	}
	return openPath(path)
}

func safeName(n string) string {
	n = filepath.Base(strings.TrimSpace(n))
	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, n)
	if n == "" || n == "." || n == ".." {
		n = "file"
	}
	return n
}

// ---------- экспорт / импорт ----------

var exportFormats = map[string]struct{ ext, name, pattern string }{
	"csv":    {".csv", "CSV (Excel, Google Таблицы)", "*.csv"},
	"xlsx":   {".xlsx", "Excel", "*.xlsx"},
	"sqlite": {".db", "База SQLite", "*.db;*.sqlite"},
}

type ExportResult struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// ExportData спрашивает, куда сохранить, и выгружает. Пустой Path — пользователь отменил.
func (a *App) ExportData(format string) (ExportResult, error) {
	f, ok := exportFormats[format]
	if !ok {
		return ExportResult{}, fmt.Errorf("неизвестный формат %q", format)
	}
	home, _ := os.UserHomeDir()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Экспорт SINAPS CRM",
		DefaultDirectory: home,
		DefaultFilename:  "sinaps-crm-" + time.Now().Format("2006-01-02") + f.ext,
		Filters:          []runtime.FileFilter{{DisplayName: f.name, Pattern: f.pattern}},
	})
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	if filepath.Ext(path) == "" {
		path += f.ext
	}
	n := 0
	switch format {
	case "csv":
		n, err = dataio.ExportCSV(a.ctx, a.st, path)
	case "xlsx":
		n, err = dataio.ExportXLSX(a.ctx, a.st, path)
	case "sqlite":
		err = dataio.ExportSQLite(a.ctx, a.st, path)
	}
	return ExportResult{Path: path, Count: n}, err
}

// PickImportFile — выбор файла для импорта. Пустая строка — отмена.
func (a *App) PickImportFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Импорт в SINAPS CRM",
		Filters: []runtime.FileFilter{
			{DisplayName: "Таблицы и базы (*.csv, *.xlsx, *.db)", Pattern: "*.csv;*.xlsx;*.xlsm;*.db;*.sqlite;*.sqlite3"},
		},
	})
}

// PreviewImport показывает, что изменится. Ничего не записывает.
func (a *App) PreviewImport(path string) (dataio.Preview, error) {
	k, err := dataio.Kind(path)
	if err != nil {
		return dataio.Preview{}, err
	}
	if k == "sqlite" {
		return dataio.PreviewSQLite(path)
	}
	return dataio.PreviewTable(a.ctx, a.st, path)
}

// ImportTable добавляет/обновляет клиентов из CSV или Excel.
func (a *App) ImportTable(path string) (dataio.Result, error) {
	res, err := dataio.ApplyTable(a.ctx, a.st, path)
	a.emit("chats:changed", nil)
	return res, err
}

// RestoreDatabase заменяет базу файлом SQLite. Текущая база сохраняется
// как crm.db.bak-<дата>; замена происходит при перезапуске приложения.
func (a *App) RestoreDatabase(path string) error {
	if _, _, err := store.ValidateDB(path); err != nil {
		return err
	}
	dbPath := filepath.Join(a.dataDir, "crm.db")
	if err := copyFile(path, dbPath+".restore"); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err == nil {
		_ = exec.Command(exe).Start()
	}
	runtime.Quit(a.ctx)
	return nil
}

// applyPendingRestore выполняется до открытия базы: подменяет её восстановленной.
func applyPendingRestore(dbPath string) {
	restore := dbPath + ".restore"
	if _, err := os.Stat(restore); err != nil {
		return
	}
	bak := dbPath + ".bak-" + time.Now().Format("20060102-150405")
	if _, err := os.Stat(dbPath); err == nil {
		if err := os.Rename(dbPath, bak); err != nil {
			return // не трогаем ничего, если не удалось сохранить текущую базу
		}
		for _, sfx := range []string{"-wal", "-shm"} {
			_ = os.Rename(dbPath+sfx, bak+sfx)
		}
	}
	_ = os.Rename(restore, dbPath)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// ShowInFolder открывает папку с файлом.
func (a *App) ShowInFolder(path string) error { return openPath(filepath.Dir(path)) }

// ---------- маршрутизация по каналу ----------

func (a *App) sendText(c store.Chat, text string) error {
	if c.Channel == "max" {
		return errors.New("MAX доступен только для чтения")
	}
	switch c.Channel {
	case "wa":
		return a.wa.Send(a.ctx, c, text)
	case "tg":
		return a.tg.Send(a.ctx, c, text)
	}
	return errors.New("у этого клиента нет чата в мессенджере")
}

func (a *App) downloadMedia(ctx context.Context, c store.Chat, m store.Message, path string) error {
	if c.Channel == "max" {
		return errors.New("вложения MAX не загружаются")
	}
	if c.Channel == "wa" {
		return a.wa.DownloadMedia(ctx, m, path)
	}
	return a.tg.DownloadMedia(ctx, c, m, path)
}

// ---------- WhatsApp ----------

func (a *App) WaStatus() whatsapp.Status { return a.wa.Status() }

// WaConnect — подключиться (покажет QR, если входа ещё не было).
func (a *App) WaConnect() error { return a.wa.Start(a.ctx) }

// WaLogout — отвязать устройство. Переписка в CRM остаётся.
func (a *App) WaLogout() error { return a.wa.Logout(a.ctx) }

func (a *App) WaKnownChats() ([]whatsapp.KnownChat, error) { return a.wa.KnownChats(a.ctx) }

type WaAddResult struct {
	Added    int `json:"added"`
	Messages int `json:"messages"`
}

// WaAddChats — добавить выбранные чаты WhatsApp в CRM (WhatsApp не меняется).
func (a *App) WaAddChats(jids []string) (WaAddResult, error) {
	n, m, err := a.wa.AddChats(a.ctx, jids)
	return WaAddResult{Added: n, Messages: m}, err
}

// WaHideChats — убрать чаты WhatsApp из CRM.
func (a *App) WaHideChats(chats map[string]string) (int, error) {
	n, err := a.st.HideChats(a.ctx, "wa", chats)
	a.emit("chats:changed", nil)
	return n, err
}
