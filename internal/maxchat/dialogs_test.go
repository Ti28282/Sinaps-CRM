package maxchat

import (
	"context"
	"encoding/json"
	"github.com/pierrec/lz4/v4"
	"path/filepath"
	"sinaps-crm/internal/store"
	"testing"
)

func TestCompressedFrame(t *testing.T) {
	b, err := packet(320, 49, args{"id": long(9007199254741999), "text": "test test test test test test test test test test test test"})
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, lz4.CompressBlockBound(len(b)-10))
	n, err := lz4.CompressBlock(b[10:], data, nil)
	if err != nil || n == 0 {
		t.Fatal("compress", err)
	}
	b = append(b[:10], data[:n]...)
	be.PutUint32(b[6:], uint32(n))
	b[6] = 8
	raw, err := unpack(b)
	if err != nil {
		t.Fatal(err)
	}
	var m message
	if err = json.Unmarshal(raw, &m); err != nil || m.ID.String() != "9007199254741999" {
		t.Fatalf("id %s: %v", m.ID, err)
	}
	if _, err = unpack(b[:len(b)-1]); err == nil {
		t.Fatal("truncated frame accepted")
	}
}
func TestSelectedDialogs(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var l loginData
	err = json.Unmarshal([]byte(`{"profile":{"contact":{"id":22}},"chats":[{"id":81,"type":"DIALOG","participants":{"22":0,"71":0},"lastEventTime":200},{"id":90,"type":"CHANNEL"}]}`), &l)
	if err != nil {
		t.Fatal(err)
	}
	call := func(ctx context.Context, op int, p args, dst any) error {
		switch op {
		case 53:
			if p["marker"] == int64(200) {
				return json.Unmarshal([]byte(`{"chats":[{"id":51,"type":"DIALOG","title":"second","lastEventTime":100}]}`), dst)
			}
			return json.Unmarshal([]byte(`{"chats":[]}`), dst)
		case 32:
			return json.Unmarshal([]byte(`{"contacts":[{"id":71,"names":[{"name":"First"}]}]}`), dst)
		case 49:
			if p["chatId"] != int64(81) {
				t.Fatal("unselected chat")
			}
			return json.Unmarshal([]byte(`{"messages":[{"id":"9007199254741099","time":1700000002000,"sender":22,"text":"out"},{"id":123,"time":1700000001000,"sender":71,"text":"in"}]}`), dst)
		default:
			t.Fatal(op)
		}
		return nil
	}
	list, err := catalog(ctx, call, l)
	if err != nil || len(list) != 2 || list[0].Name != "First" {
		t.Fatal(list, err)
	}
	load := func(want int) {
		r, e := importDialogs(ctx, db, call, 22, list[:1], 200)
		if e != nil || r.Chats != 1 || r.NewMessages != want {
			t.Fatal(r, e)
		}
	}
	load(2)
	rows, err := db.Chats(ctx, "max", "")
	if err != nil || len(rows) != 1 || rows[0].LastMsg != "out" {
		t.Fatal(rows, err)
	}
	id := rows[0].ID
	stage, note, amt := "deal", "keep", int64(4500)
	if err = db.PatchChat(ctx, id, store.ChatPatch{Stage: &stage, Note: &note, Amount: &amt}); err != nil {
		t.Fatal(err)
	}
	load(0)
	c, err := db.Chat(ctx, id)
	if err != nil || c.Stage != stage || c.Note != note || c.Amount != amt {
		t.Fatal(c, err)
	}
	m, err := db.Messages(ctx, id, 50)
	if err != nil || len(m) != 2 || m[0].Out || !m[1].Out || m[1].ExtMsgID != "9007199254741099" {
		t.Fatal(m, err)
	}
	if err = db.HideMessage(ctx, id, m[0].MsgID); err != nil {
		t.Fatal(err)
	}
	load(0)
	if _, err = importDialogs(ctx, db, call, 23, list[:1], 200); err == nil {
		t.Fatal("wrong account accepted")
	}
}

func TestSecondFactor(t *testing.T) {
	ctx := context.Background()
	call := func(_ context.Context, op int, p args, dst any) error {
		if op == 291 {
			return json.Unmarshal([]byte(`{"passwordChallenge":{"trackId":"test"}}`), dst)
		}
		if op != 115 || p["trackId"] != "test" || p["password"] != "fake" {
			t.Fatal("invalid challenge")
		}
		return json.Unmarshal([]byte(`{"tokenAttrs":{"LOGIN":{"token":"ok"}}}`), dst)
	}
	got, err := completeLogin(ctx, call, func(context.Context) (string, error) { return "fake", nil }, args{})
	if err != nil || got != "ok" {
		t.Fatal(err)
	}
}
