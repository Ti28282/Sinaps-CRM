package maxchat

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestPhoneFlow(t *testing.T) {
	phone, e := normalizePhone("+7 (900) 000-00-00")
	if e != nil || phone != "+79000000000" {
		t.Fatal("normalization")
	}
	for _, s := range []string{"", "+0", "1234567x", "1+2345678", "+1234567891234567"} {
		if _, e := normalizePhone(s); e == nil {
			t.Fatal("invalid number accepted")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var c *Client
	c = New(nil, t.TempDir(), func(_ string, data any) {
		st := data.(Status)
		if st.CodeLength != 0 {
			if c.Code("1234") == nil || c.Code("aaaaaa") == nil {
				t.Fatal("invalid code accepted")
			}
			if err := c.Code("012345"); err != nil {
				t.Fatal(err)
			}
		}
		if st.PasswordRequired {
			if err := c.Password("test-value"); err != nil {
				t.Fatal(err)
			}
		}
	})
	call := func(_ context.Context, op int, p args, dst any) error {
		switch op {
		case 224:
			if p["identifier"] != phone || p["source"] != "auth" {
				t.Fatal("wrong verification request")
			}
			return json.Unmarshal([]byte(`{}`), dst)
		case 17:
			if p["phone"] != phone || p["type"] != "START_AUTH" || p["language"] != "ru" {
				t.Fatal("bad phone request")
			}
			return json.Unmarshal([]byte(`{"token":"temporary","codeLength":6}`), dst)
		case 18:
			if p["token"] != "temporary" || p["verifyCode"] != "012345" || p["authTokenType"] != "CHECK_CODE" {
				t.Fatal("bad check request")
			}
			return json.Unmarshal([]byte(`{"passwordChallenge":{"trackId":"id"}}`), dst)
		case 115:
			if p["trackId"] != "id" || p["password"] != "test-value" {
				t.Fatal("challenge mismatch")
			}
			return json.Unmarshal([]byte(`{"tokenAttrs":{"LOGIN":{"token":"session"}}}`), dst)
		}
		t.Fatalf("unexpected op %d", op)
		return nil
	}
	got, err := c.authorizePhone(ctx, call, phone)
	if err != nil || got != "session" || c.Status().CodeLength != 0 || c.Status().PasswordRequired {
		t.Fatal("sign-in", err)
	}
	if c.Code("012345") == nil {
		t.Fatal("stale code accepted")
	}
	cancel()
	c.emit = func(string, any) {}
	if _, err = c.waitCode(ctx, 6); !errors.Is(err, context.Canceled) || c.Status().CodeLength != 0 {
		t.Fatal("cancel", err)
	}
}
