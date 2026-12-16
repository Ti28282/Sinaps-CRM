package main

import (
	"context"
	"testing"

	"sinaps-crm/internal/config"
)

func TestWindowSettings(t *testing.T) {
	dir := t.TempDir()
	load := func() *App {
		cfg, err := config.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return &App{cfg: cfg}
	}
	a := load()
	if a.beforeClose(context.Background()) {
		t.Fatal("default close must exit")
	}
	for _, bg := range []bool{true, false} {
		if err := a.SaveSettings(SettingsPatch{Background: &bg}); err != nil {
			t.Fatal(err)
		}
		a = load()
		if a.keepInBackground() != bg {
			t.Fatal("setting lost across restart")
		}
		if !bg && a.beforeClose(context.Background()) {
			t.Fatal("close prevented when disabled")
		}
		a.ntf.quitting.Store(true)
		if a.beforeClose(context.Background()) {
			t.Fatal("explicit quit prevented")
		}
	}
}
