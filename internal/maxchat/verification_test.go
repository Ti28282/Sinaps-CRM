package maxchat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestChallenge(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	c := New(nil, t.TempDir(), func(string, any) {})
	var page string
	c.OpenBrowser = func(uri string) {
		page = uri
		u, err := url.Parse(uri)
		if err != nil || u.Hostname() != "127.0.0.1" {
			t.Fatal("verification must be local")
		}
		resp, err := http.Get(uri)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || !strings.Contains(string(data), "https://test.vk.com/verify") || strings.Contains(string(data), "0000000000") {
			t.Fatal("bad challenge page")
		}
		for _, origin := range []string{"https://untrusted.example", "http://" + u.Host} {
			req, _ := http.NewRequest(http.MethodPost, uri, strings.NewReader("completed-test"))
			req.Header.Set("Origin", origin)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if origin == "https://untrusted.example" && r.StatusCode != 403 || origin == "http://"+u.Host && r.StatusCode != 204 {
				t.Fatal(r.StatusCode)
			}
		}
	}
	stop := errors.New("test finished")
	call := func(_ context.Context, op int, p args, out any) error {
		switch op {
		case 224:
			return json.Unmarshal([]byte(`{"link":"https://test.vk.com/verify"}`), out)
		case 17:
			if p["captchaToken"] != "completed-test" || p["language"] != "ru" {
				t.Fatal("missing verification result")
			}
			return stop
		}
		t.Fatal(op)
		return nil
	}
	_, err := c.authorizePhone(ctx, call, "+70000000000")
	if !errors.Is(err, stop) || c.Status().Verifying || page == "" {
		t.Fatal(err)
	}
	if r, e := http.Get(page); e == nil {
		r.Body.Close()
		t.Fatal("listener still active")
	}
}
func TestRejectForeignChallenge(t *testing.T) {
	for _, link := range []string{"https://vk.com.example.org/", "http://max.ru/", "https://vk.com@fake.com/", "javascript:void(0)"} {
		if _, err := challengeOrigin(link); err == nil {
			t.Fatal("accepted foreign link")
		}
	}
}
func TestResponseErrors(t *testing.T) {
	if err := checkResponse(17, 1, []byte(`{"error":false,"token":"test"}`)); err != nil {
		t.Fatal(err)
	}
	if err := checkResponse(17, 3, []byte(`{"error":"error.limit.violate","localizedMessage":"secret"}`)); err == nil || !strings.Contains(err.Error(), "error.limit.violate") || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	if err := checkResponse(17, 3, []byte(`{"error":"secret+12345"}`)); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	if err := checkResponse(17, 1, []byte(`[]`)); !errors.Is(err, malformed) {
		t.Fatal(err)
	}
}

func TestVerificationSwitchToQR(t *testing.T) {
	for _, browser := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		c := New(nil, t.TempDir(), func(string, any) {})
		c.OpenBrowser = func(page string) {
			if !browser {
				if err := c.SwitchToQR(); err != nil {
					t.Fatal(err)
				}
				return
			}
			u, _ := url.Parse(page)
			req, _ := http.NewRequest(http.MethodPost, page+"?qr=1", nil)
			req.Header.Set("Origin", "http://"+u.Host)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 204 {
				t.Fatal(resp.StatusCode)
			}
		}
		call := func(_ context.Context, op int, p args, out any) error {
			if op != 224 {
				t.Fatal("unexpected code request", op)
			}
			return json.Unmarshal([]byte(`{"link":"https://id.vk.ru/verify"}`), out)
		}
		_, err := c.authorizePhone(ctx, call, "+70000000000")
		cancel()
		if !errors.Is(err, errUseQR) || c.Status().Verifying || c.SwitchToQR() == nil {
			t.Fatal(err)
		}
	}
}
