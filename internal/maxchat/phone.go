package maxchat

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var phoneFormat = regexp.MustCompile(`^\+?[1-9][0-9]{6,14}$`)

func normalizePhone(raw string) (string, error) {
	phone := strings.NewReplacer(" ", "", "(", "", ")", "", "-", "", "\u00a0", "").Replace(strings.TrimSpace(raw))
	if !phoneFormat.MatchString(phone) {
		return "", errors.New("введите номер с кодом страны, например +7 900 000 00 00")
	}
	return "+" + strings.TrimPrefix(phone, "+"), nil
}

// Verification codes are scoped to the current connection. Do not persist or emit them.
func (c *Client) Code(code string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.code == nil {
		return errors.New("MAX не ожидает код")
	}
	code = strings.TrimSpace(code)
	if len(code) != c.status.CodeLength || strings.Trim(code, "0123456789") != "" {
		return errors.New("проверьте количество цифр в коде")
	}
	select {
	case c.code <- code:
		return nil
	default:
		return errors.New("код уже отправлен")
	}
}

func (c *Client) waitCode(ctx context.Context, n int) (string, error) {
	ch := make(chan string, 1)
	c.mu.Lock()
	c.code = ch
	c.status.CodeLength = n
	c.mu.Unlock()
	c.emit("max:status", c.Status())
	defer func() {
		c.mu.Lock()
		c.code = nil
		c.status.CodeLength = 0
		c.mu.Unlock()
		c.emit("max:status", c.Status())
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case code := <-ch:
		return code, nil
	}
}

func (c *Client) authorizePhone(ctx context.Context, call callFunc, phone string) (string, error) {
	var challenge struct{ Link string }
	if err := call(ctx, 224, args{"source": "auth", "identifier": phone}, &challenge); err != nil {
		return "", err
	}
	request := args{"phone": phone, "type": "START_AUTH", "language": "ru"}
	if challenge.Link != "" {
		proof, err := c.verify(ctx, challenge.Link)
		if err != nil {
			return "", err
		}
		request["captchaToken"] = proof
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var start struct {
		CallOutParams *struct{}
		Token         string
		CodeLength    int
	}
	if err := call(ctx, 17, request, &start); err != nil {
		return "", err
	}
	if start.CallOutParams != nil {
		return "", errors.New("MAX требует подтверждения звонком. Для этого аккаунта войдите по QR")
	}
	if start.Token == "" {
		return "", errors.New("MAX не выдал запрос кода. Попробуйте вход по QR")
	}
	if start.CodeLength == 0 {
		start.CodeLength = 6
	}
	if start.CodeLength < 4 || start.CodeLength > 10 {
		return "", malformed
	}
	code, err := c.waitCode(ctx, start.CodeLength)
	if err != nil {
		return "", err
	}
	return finishAuth(ctx, call, c.askPassword, 18, args{"token": start.Token, "verifyCode": code, "authTokenType": "CHECK_CODE"})
}

func (c *Client) LoginPhone(ctx context.Context, raw string) ([]Choice, error) {
	phone, err := normalizePhone(raw)
	if err != nil {
		return nil, err
	}
	return c.list(ctx, phone)
}
