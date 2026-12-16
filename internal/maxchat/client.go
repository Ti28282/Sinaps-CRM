package maxchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"sinaps-crm/internal/store"
)

type session struct {
	Device, Token string
	Owner         int64
}
type Status struct {
	Verifying        bool   `json:"verifying"`
	Saved            bool   `json:"saved"`
	Busy             bool   `json:"busy"`
	CodeLength       int    `json:"codeLength"`
	PasswordRequired bool   `json:"passwordRequired"`
	QR               string `json:"qr"`
	Name             string `json:"name"`
}
type Client struct {
	OpenBrowser  func(string)
	verifyURL    string
	verification chan verificationResult
	st           *store.Store
	path         string
	emit         func(string, any)
	mu           sync.Mutex
	status       Status
	cancel       context.CancelFunc
	code         chan string
	password     chan string
	choices      []Choice
}

func New(st *store.Store, dir string, emit func(string, any)) *Client {
	c := &Client{st: st, path: filepath.Join(dir, "max-session.json"), emit: emit}
	_, err := os.Stat(c.path)
	c.status.Saved = err == nil
	return c
}
func (c *Client) Status() Status { c.mu.Lock(); defer c.mu.Unlock(); return c.status }
func (c *Client) Cancel() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
}

var busy = errors.New("дождитесь завершения операции MAX")

// The second factor is delivered once to the active login, never to disk or status events.
func (c *Client) Password(p string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p != "" && c.password != nil {
		select {
		case c.password <- p:
			return nil
		default:
		}
	}
	return errors.New("MAX не ожидает пароль")
}

func (c *Client) askPassword(ctx context.Context) (string, error) {
	ch := make(chan string, 1)
	c.mu.Lock()
	c.password = ch
	c.status.PasswordRequired = true
	c.status.QR = ""
	c.mu.Unlock()
	c.emit("max:status", c.Status())
	defer func() {
		c.mu.Lock()
		c.password = nil
		c.status.PasswordRequired = false
		c.mu.Unlock()
		c.emit("max:status", c.Status())
	}()
	select {
	case p := <-ch:
		return p, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (c *Client) Forget() error {
	c.mu.Lock()
	if c.status.Busy {
		c.mu.Unlock()
		return busy
	}
	if err := os.Remove(c.path); err != nil && !os.IsNotExist(err) {
		c.mu.Unlock()
		return err
	}
	c.status = Status{}
	c.choices = nil
	c.mu.Unlock()
	c.emit("max:status", c.Status())
	return nil
}

func (c *Client) save(s session) error {
	f, err := os.CreateTemp(filepath.Dir(c.path), ".max-session-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	e := f.Close()
	if err != nil {
		return err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), c.path)
}

func (c *Client) run(parent context.Context, allowLogin bool, phone string, fn func(context.Context, callFunc, loginData) error) error {
	c.mu.Lock()
	if c.status.Busy {
		c.mu.Unlock()
		return busy
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	c.cancel = cancel
	c.status.Busy = true
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		c.cancel = nil
		c.status.Busy = false
		c.status.QR = ""
		c.mu.Unlock()
		c.emit("max:status", c.Status())
	}()
	c.emit("max:status", c.Status())
	var s session
	data, err := os.ReadFile(c.path)
	if os.IsNotExist(err) && allowLogin {
		s.Device = uuid.NewString()
	} else if err != nil || json.Unmarshal(data, &s) != nil || s.Token == "" || s.Device == "" || s.Owner == 0 {
		return errors.New("войдите в MAX заново через «Подключения»")
	}
	if phone != "" && s.Token != "" {
		return errors.New("сначала удалите текущую сессию MAX")
	}
	w, err := connect(ctx, s.Device)
	if err != nil {
		return err
	}
	defer w.conn.CloseNow()
	if s.Token == "" {
		loginCtx, stop := context.WithTimeout(ctx, 3*time.Minute)
		if phone != "" {
			s.Token, err = c.authorizePhone(loginCtx, w.call, phone)
		} else {
			s.Token, err = authorize(loginCtx, w.call, c.askPassword, func(q string) {
				c.mu.Lock()
				c.status.QR = q
				c.mu.Unlock()
				c.emit("max:status", c.Status())
			})
		}
		stop()
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("Время входа в MAX истекло. Начните вход заново")
		}
		if err != nil {
			return err
		}
	}
	var l loginData
	if err = w.call(ctx, 19, args{"token": s.Token, "interactive": true, "chatsCount": 40, "chatsSync": 0, "contactsSync": 0, "presenceSync": -1, "draftsSync": 0}, &l); err != nil {
		return err
	}
	owner := l.Profile.Contact.ID
	if owner == 0 || s.Owner != 0 && owner != s.Owner {
		return errors.New("MAX не подтвердил аккаунт")
	}
	if l.Token != "" {
		s.Token = l.Token
	}
	s.Owner = owner
	if err = c.save(s); err != nil {
		return err
	}
	c.mu.Lock()
	c.status.Saved = true
	c.status.Name = l.Profile.Contact.display()
	c.mu.Unlock()
	return fn(ctx, w.call, l)
}

func (c *Client) List(ctx context.Context) ([]Choice, error) {
	return c.list(ctx, "")
}
func (c *Client) list(ctx context.Context, phone string) ([]Choice, error) {
	var list []Choice
	err := c.run(ctx, true, phone, func(ctx context.Context, call callFunc, l loginData) error {
		rows, err := catalog(ctx, call, l)
		if err != nil {
			return err
		}
		saved, err := c.st.Chats(ctx, "max", "")
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, v := range saved {
			known[v.ExtID] = true
		}
		for i := range rows {
			rows[i].InCRM = known[rows[i].Key]
		}
		c.choices = rows
		list = rows
		return nil
	})
	if phone != "" && errors.Is(err, errUseQR) && ctx.Err() == nil {
		// Start a distinct QR login after closing the phone connection.
		return c.List(ctx)
	}
	return list, err
}

// nil selection is reserved for refreshing existing CRM cards of this account.
func (c *Client) Import(ctx context.Context, keys []string, limit int) (Result, error) {
	var result Result
	err := c.run(ctx, false, "", func(ctx context.Context, call callFunc, l loginData) error {
		owner := l.Profile.Contact.ID
		var selected []Choice
		if keys == nil {
			saved, err := c.st.Chats(ctx, "max", "")
			if err != nil {
				return err
			}
			for _, v := range saved {
				if strings.HasPrefix(v.ExtID, fmt.Sprintf("%d:", owner)) {
					selected = append(selected, Choice{Key: v.ExtID, Name: v.Title})
				}
			}
		} else {
			want := map[string]bool{}
			for _, k := range keys {
				want[k] = true
			}
			for _, v := range c.choices {
				if want[v.Key] {
					selected = append(selected, v)
					delete(want, v.Key)
				}
			}
			if len(want) > 0 {
				return errors.New("обновите список MAX и выберите чаты заново")
			}
		}
		if len(selected) == 0 {
			return errors.New("сначала выберите диалоги MAX в «Подключениях»")
		}
		var err error
		defer c.emit("chats:changed", nil)
		result, err = importDialogs(ctx, c.st, call, owner, selected, max(1, min(limit, 2000)))
		if err != nil {
			return fmt.Errorf("MAX: обработано %d из %d чатов, %w", result.Chats, len(selected), err)
		}
		return nil
	})
	return result, err
}
