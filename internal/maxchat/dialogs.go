package maxchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"sinaps-crm/internal/store"
)

type contact struct {
	ID    int64
	Names []struct{ Name, FirstName, LastName string }
}

func (c contact) display() string {
	for _, n := range c.Names {
		if n.Name != "" {
			return n.Name
		}
		if s := strings.TrimSpace(n.FirstName + " " + n.LastName); s != "" {
			return s
		}
	}
	return ""
}

type dialog struct {
	ID                  int64
	Type, Title, Status string
	Participants        map[string]json.RawMessage
	LastEventTime       int64
}
type loginData struct {
	Profile  struct{ Contact contact }
	Token    string
	Chats    []dialog
	Contacts []contact
}
type Choice struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	InCRM bool   `json:"inCrm"`
}
type Result struct {
	Chats       int `json:"chats"`
	NewMessages int `json:"newMessages"`
}

func key(owner, id int64) string { return fmt.Sprintf("%d:%d", owner, id) }
func catalog(ctx context.Context, call callFunc, l loginData) ([]Choice, error) {
	me := l.Profile.Contact.ID
	names := map[int64]string{}
	for _, c := range l.Contacts {
		names[c.ID] = c.display()
	}
	var peers []int64
	seen := map[int64]bool{}
	choices := []Choice{}
	page := l.Chats
	marker := time.Now().UnixMilli()
	// LOGIN can omit the initial page, so always allow the first explicit list request.
	for batch := range 50 {
		next := marker
		for _, d := range page {
			if d.LastEventTime > 0 && d.LastEventTime < next {
				next = d.LastEventTime
			}
			if d.Type != "DIALOG" || d.ID == 0 || seen[d.ID] || d.Status == "REMOVED" || d.Status == "LEFT" {
				continue
			}
			seen[d.ID] = true
			var peer int64
			for k := range d.Participants {
				if id, _ := strconv.ParseInt(k, 10, 64); id != me && id > 0 {
					peer = id
					break
				}
			}
			if peer == 0 {
				peer = d.ID ^ me
			}
			peers = append(peers, peer)
			choices = append(choices, Choice{Key: key(me, d.ID), Name: d.Title})
		}
		if next >= marker && (batch > 0 || len(page) > 0) {
			break
		}
		marker = next
		var more struct{ Chats []dialog }
		if err := call(ctx, 53, args{"marker": marker}, &more); err != nil {
			return nil, err
		}
		page = more.Chats
	}
	for i := 0; i < len(peers); i += 40 {
		var missing []int64
		for _, id := range peers[i:min(i+40, len(peers))] {
			if names[id] == "" && id > 0 {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			var r struct{ Contacts []contact }
			if err := call(ctx, 32, args{"contactIds": missing}, &r); err != nil {
				return nil, err
			}
			for _, c := range r.Contacts {
				names[c.ID] = c.display()
			}
		}
	}
	for i, id := range peers {
		if choices[i].Name == "" {
			choices[i].Name = names[id]
		}
		if choices[i].Name == "" {
			choices[i].Name = fmt.Sprintf("MAX · %d", id)
		}
	}
	return choices, nil
}

type message struct {
	ID           json.Number
	Sender, Time int64
	Text         string
	Attaches     []struct {
		Type string `json:"_type"`
	}
}

func history(ctx context.Context, call callFunc, id int64, limit int) ([]message, error) {
	from := time.Now().UnixMilli()
	seen := map[string]bool{}
	var rows []message
	for len(rows) < limit {
		count := min(100, limit-len(rows))
		var r struct{ Messages []message }
		err := call(ctx, 49, args{"chatId": id, "from": from, "forward": 0, "backward": count, "getMessages": true, "getChat": false, "interactive": false, "itemType": "REGULAR"}, &r)
		if err != nil {
			return nil, err
		}
		oldest := from
		for _, m := range r.Messages {
			if m.ID == "" || m.Time <= 0 {
				return nil, malformed
			}
			if m.Time < oldest {
				oldest = m.Time
			}
			if seen[m.ID.String()] {
				continue
			}
			seen[m.ID.String()] = true
			if len(m.Attaches) > 0 {
				if m.Text != "" {
					m.Text += "\n"
				}
				m.Text += "[Вложение в MAX]"
			}
			if m.Text != "" {
				rows = append(rows, m)
			}
		}
		if len(r.Messages) < count || oldest >= from {
			break
		}
		from = oldest - 1
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Time < rows[j].Time })
	return rows, nil
}

func importDialogs(ctx context.Context, st *store.Store, call callFunc, me int64, choices []Choice, limit int) (Result, error) {
	var result Result
	for _, c := range choices {
		prefix := strconv.FormatInt(me, 10) + ":"
		id, err := strconv.ParseInt(strings.TrimPrefix(c.Key, prefix), 10, 64)
		if err != nil || id == 0 || c.Key != key(me, id) {
			return result, errors.New("диалог другого аккаунта MAX")
		}
		rows, err := history(ctx, call, id, limit)
		if err != nil {
			return result, err
		}
		chat, _, err := st.UpsertChat(ctx, store.Chat{Channel: "max", ExtID: c.Key, Kind: "user", PeerID: id, Title: c.Name})
		if err != nil {
			return result, err
		}
		if err = st.UnhideChats(ctx, "max", []string{c.Key}); err != nil {
			return result, err
		}
		for _, m := range rows {
			ext := m.ID.String()
			// msgId crosses the JS bridge as a Number. Keep the exact original separately.
			added, err := st.AddMessage(ctx, store.Message{ChatID: chat, MsgID: store.MsgIDFromExt(ext) & ((1 << 53) - 1), ExtMsgID: ext, Out: m.Sender == me, Text: m.Text, Date: m.Time / 1000}, false)
			if err != nil {
				return result, err
			}
			if added {
				result.NewMessages++
			}
		}
		result.Chats++
	}
	return result, nil
}
