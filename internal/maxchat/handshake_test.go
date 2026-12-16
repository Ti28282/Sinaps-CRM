//go:build max_live

package maxchat

import (
	"context"
	"github.com/google/uuid"
	"testing"
)

func TestHandshakeLocal(t *testing.T) {
	w, err := connect(context.Background(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	defer w.conn.CloseNow()
	var q struct {
		QRLink, TrackID string
		PollingInterval int64
	}
	if err = w.call(context.Background(), 288, args{}, &q); err != nil {
		t.Fatal(err)
	}
	if q.QRLink == "" || q.TrackID == "" {
		t.Fatal("no QR")
	}
	t.Log("QR received", q.PollingInterval)
	var poll struct {
		Status *struct{ LoginAvailable bool }
	}
	if err = w.call(context.Background(), 289, args{"trackId": q.TrackID}, &poll); err != nil || poll.Status == nil {
		t.Fatal("poll", err)
	}
}
