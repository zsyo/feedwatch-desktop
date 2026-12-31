package ui

import (
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"feedwatch/resources/data/locales"
)

func backupFileFilters() []mygo.FileFilter {
	return []mygo.FileFilter{
		{Name: locales.BackupFilterJSON(), Extensions: []string{"json"}},
	}
}

// backupCard renders the export and import section of the settings page. The
// native dialogs and file IO run on a worker goroutine: Dialog blocks until it
// is dismissed and must not run on the UI thread.
func backupCard(win func() *mygo.Window, ctrl Controller, ctx *ui.Context) ui.Element {
	parent := func() *mygo.Window {
		if win == nil {
			return nil
		}
		return win()
	}
	exportBackup := func() {
		go func() {
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      parent(),
				Title:       locales.BackupExportTitle(),
				DefaultPath: "feedwatch-backup.json",
				Filters:     backupFileFilters(),
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupExportOpenFailed(err.Error())) })
				return
			}
			if path == "" {
				return
			}
			data, err := ctrl.ExportBackup()
			if err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupExportFailed(err.Error())) })
				return
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupExportWriteFailed(err.Error())) })
				return
			}
			ctx.Post(func() { ui.Current().Toast(locales.BackupExportDone()) })
		}()
	}
	importBackup := func() {
		go func() {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:  parent(),
				Title:   locales.BackupImportTitle(),
				Filters: backupFileFilters(),
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupImportOpenFailed(err.Error())) })
				return
			}
			if len(paths) == 0 {
				return
			}
			data, err := os.ReadFile(paths[0])
			if err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupImportReadFailed(err.Error())) })
				return
			}
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent:             parent(),
				Type:               mygo.MessageWarning,
				Title:              locales.BackupImportTitle(),
				Message:            locales.BackupImportConfirmMessage(),
				Buttons:            []string{locales.BackupImportButton(), locales.CommonCancel()},
				DefaultButton:      1,
				CancelButton:       1,
				DestructiveButtons: []int{0},
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupImportConfirmOpenFailed(err.Error())) })
				return
			}
			if res.Button != 0 {
				return
			}
			if err := ctrl.ImportBackup(data); err != nil {
				ctx.Post(func() { ui.Current().Toast(locales.BackupImportFailed(err.Error())) })
				return
			}
			ctx.Post(func() {
				ui.Current().Toast(locales.BackupImportDone())
				// Give the toast a moment to show, then relaunch so every
				// setting and view loads from the imported data.
				go func() {
					time.Sleep(700 * time.Millisecond)
					mygo.App.Relaunch()
				}()
			})
		}()
	}
	return ui.Column().Style(cardStyle).Children(func() {
		cardTitle(func() *ui.SVG { return svgInfo }, locales.BackupCardTitle())
		settingRow(locales.BackupExportTitle(), locales.BackupExportSubtitle(), func() {
			ui.PrimaryButton(locales.BackupExportButton()).Style(primaryBtn).OnClick(exportBackup)
		})
		settingRow(locales.BackupImportTitle(), locales.BackupImportSubtitle(), func() {
			ui.PrimaryButton(locales.BackupImportButton()).Style(primaryBtn).OnClick(importBackup)
		})
	})
}
