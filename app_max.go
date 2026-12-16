package main

import (
	"errors"
	"sinaps-crm/internal/maxchat"
)

func (a *App) MaxStatus() maxchat.Status             { return a.mx.Status() }
func (a *App) MaxDialogs() ([]maxchat.Choice, error) { return a.mx.List(a.ctx) }
func (a *App) MaxCancel()                            { a.mx.Cancel() }
func (a *App) MaxForget() error                      { return a.mx.Forget() }
func (a *App) MaxImport(keys []string) (maxchat.Result, error) {
	if len(keys) == 0 {
		return maxchat.Result{}, errors.New("выберите хотя бы один чат MAX")
	}
	return a.mx.Import(a.ctx, keys, a.historyLimit())
}
func (a *App) MaxSync() (maxchat.Result, error) { return a.mx.Import(a.ctx, nil, a.historyLimit()) }

func (a *App) MaxPassword(p string) error { return a.mx.Password(p) }

func (a *App) MaxLoginPhone(phone string) ([]maxchat.Choice, error) {
	return a.mx.LoginPhone(a.ctx, phone)
}
func (a *App) MaxCode(code string) error { return a.mx.Code(code) }

func (a *App) MaxSwitchToQR() error       { return a.mx.SwitchToQR() }
func (a *App) MaxOpenVerification() error { return a.mx.OpenVerification() }
