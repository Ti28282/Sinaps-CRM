// Package maxchat imports selected personal dialogs over the unofficial MAX web protocol.
package maxchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const endpoint = "wss://api.oneme.ru/websocket"

type wire struct {
	conn *websocket.Conn
	seq  int
}
type args = map[string]any
type callFunc func(context.Context, int, args, any) error

// Requests are serialized. Ignore unrelated push events, never log frames or tokens.
func (w *wire) call(ctx context.Context, op int, payload args, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	w.seq = (w.seq + 1) % 32768
	data, err := packet(w.seq, op, payload)
	if err != nil {
		return err
	}
	if err = w.conn.Write(ctx, websocket.MessageBinary, data); err != nil {
		return errors.New("MAX: не удалось отправить запрос")
	}
	for {
		_, b, err := w.conn.Read(ctx)
		if err != nil {
			return errors.New("MAX: соединение прервано или нет ответа")
		}
		if len(b) < 10 {
			return malformed
		}
		if int(be.Uint16(b[2:])) != w.seq || int(be.Uint16(b[4:])) != op || b[1] == 0 {
			continue
		}
		raw, err := unpack(b)
		if err != nil {
			return err
		}
		if err := checkResponse(op, b[1], raw); err != nil {
			return err
		}
		if out != nil && json.Unmarshal(raw, out) != nil {
			return fmt.Errorf("изменился формат ответа MAX (%d)", op)
		}
		return nil
	}
}

func connect(ctx context.Context, device string) (*wire, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	const agent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://web.max.ru"}, "User-Agent": {agent}}})
	if err != nil {
		return nil, errors.New("не удалось подключиться к веб-сервису MAX")
	}
	conn.SetReadLimit(16 << 20)
	w := &wire{conn: conn}
	err = w.call(ctx, 6, args{"deviceId": device, "clientSessionId": long(time.Now().UnixMilli()), "userAgent": args{"deviceType": "WEB", "deviceName": "SINAPS CRM", "locale": "ru", "deviceLocale": "ru", "timezone": "Europe/Moscow", "appVersion": "26.12.4", "pushDeviceType": "WEBPUSH", "screen": "1440x900 1.0x", "headerUserAgent": agent, "osVersion": "Linux"}}, nil)
	if err != nil {
		conn.CloseNow()
		return nil, err
	}
	return w, nil
}

func authorize(ctx context.Context, call callFunc, ask func(context.Context) (string, error), show func(string)) (string, error) {
	var q struct {
		QRLink, TrackID            string
		PollingInterval, ExpiresAt int64
	}
	if err := call(ctx, 288, args{}, &q); err != nil {
		return "", err
	}
	if q.QRLink == "" || q.TrackID == "" {
		return "", errors.New("MAX не вернул QR-код")
	}
	show(q.QRLink)
	defer show("")
	delay := time.Duration(q.PollingInterval) * time.Millisecond
	if delay < time.Second || delay > 10*time.Second {
		delay = 2 * time.Second
	}
	track := args{"trackId": q.TrackID}
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
		var res struct {
			Status struct {
				LoginAvailable bool
				ExpiresAt      int64
			}
		}
		if err := call(ctx, 289, track, &res); err != nil {
			return "", err
		}
		if res.Status.LoginAvailable {
			break
		}
		if q.ExpiresAt > 1e12 && time.Now().UnixMilli() >= q.ExpiresAt {
			return "", errors.New("QR-код истёк, запросите новый")
		}
	}
	if strings.HasPrefix(q.TrackID, "qr_") {
		track = args{"token": q.TrackID}
	}
	return completeLogin(ctx, call, ask, track)
}

func completeLogin(ctx context.Context, call callFunc, ask func(context.Context) (string, error), track args) (string, error) {
	return finishAuth(ctx, call, ask, 291, track)
}

func finishAuth(ctx context.Context, call callFunc, ask func(context.Context) (string, error), op int, payload args) (string, error) {
	type response struct {
		TokenType         string
		Token             string
		TokenAttrs        struct{ Login struct{ Token string } }
		PasswordChallenge *struct{ TrackID string }
	}
	var login response
	if err := call(ctx, op, payload, &login); err != nil {
		return "", err
	}
	if challenge := login.PasswordChallenge; challenge != nil {
		if challenge.TrackID == "" {
			return "", errors.New("нет идентификатора проверки MAX")
		}
		pass, err := ask(ctx)
		if err != nil {
			return "", err
		}
		login = response{}
		if err = call(ctx, 115, args{"trackId": challenge.TrackID, "password": pass}, &login); err != nil {
			return "", errors.New("MAX не подтвердил второй фактор. Повторите вход")
		}
	}
	if login.TokenAttrs.Login.Token != "" {
		return login.TokenAttrs.Login.Token, nil
	}
	if login.Token != "" && (login.TokenType == "" || login.TokenType == "LOGIN") {
		return login.Token, nil
	}
	return "", errors.New("MAX не выдал сессию")
}

// Surface only bounded symbolic codes. Never include server text or the raw packet.
var symbolic = regexp.MustCompile(`^[a-zA-Z][a-zA-Z_.-]{0,62}$`)

func checkResponse(op int, cmd byte, raw []byte) error {
	var result struct {
		Error json.RawMessage
		Code  string
	}
	if json.Unmarshal(raw, &result) != nil {
		return malformed
	}
	if cmd != 3 && (len(result.Error) == 0 || string(result.Error) == "null" || string(result.Error) == "false" || string(result.Error) == `""`) {
		return nil
	}
	var code string
	if json.Unmarshal(result.Error, &code) != nil {
		var nested struct{ Code string }
		_ = json.Unmarshal(result.Error, &nested)
		code = nested.Code
	}
	if code == "" {
		code = result.Code
	}
	if !symbolic.MatchString(code) {
		code = ""
	}
	reason := fmt.Sprintf("MAX отклонил запрос %d", op)
	switch op {
	case 224:
		reason = "MAX не смог начать проверку. Попробуйте вход по QR"
	case 17:
		reason = "MAX не отправил код. Попробуйте вход по QR"
	case 18:
		reason = "MAX не подтвердил код. Начните вход заново"
	case 289:
		reason = "QR-код недействителен. Запросите новый код"
	case 19:
		reason = "MAX отклонил вход. Проверьте сессию в настройках MAX"
	}
	switch lower := strings.ToLower(code); {
	case strings.Contains(lower, "limit") || strings.Contains(lower, "flood"):
		reason = "MAX ограничил число попыток. Подождите перед повторным входом"
	case strings.Contains(lower, "captcha"):
		reason = "MAX не подтвердил проверку в браузере. Попробуйте вход по QR"
	case strings.Contains(lower, "outdated"):
		reason = "MAX требует обновить клиент"
	case strings.Contains(lower, "phone.invalid"):
		reason = "MAX не принял формат номера. Проверьте код страны"
	}
	if code != "" {
		reason += " (" + code + ")"
	}
	return errors.New(reason)
}
