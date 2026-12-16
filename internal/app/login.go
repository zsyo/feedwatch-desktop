package app

import "github.com/egoist/mygo"

// OpenAtLogin implements ui.Controller.
func (a *App) OpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

// SetOpenAtLogin implements ui.Controller.
func (a *App) SetOpenAtLogin(open bool) error {
	return mygo.App.SetOpenAtLogin(open)
}
