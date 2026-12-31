package ui

import (
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var backupFileFilters = []mygo.FileFilter{
	{Name: "JSON 文件", Extensions: []string{"json"}},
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
				Title:       "导出配置与状态",
				DefaultPath: "feedwatch-backup.json",
				Filters:     backupFileFilters,
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast("打开保存对话框失败: " + err.Error()) })
				return
			}
			if path == "" {
				return
			}
			data, err := ctrl.ExportBackup()
			if err != nil {
				ctx.Post(func() { ui.Current().Toast("导出配置与状态失败: " + err.Error()) })
				return
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				ctx.Post(func() { ui.Current().Toast("写入备份文件失败: " + err.Error()) })
				return
			}
			ctx.Post(func() { ui.Current().Toast("已导出配置与状态") })
		}()
	}
	importBackup := func() {
		go func() {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:  parent(),
				Title:   "导入配置与状态",
				Filters: backupFileFilters,
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast("打开文件对话框失败: " + err.Error()) })
				return
			}
			if len(paths) == 0 {
				return
			}
			data, err := os.ReadFile(paths[0])
			if err != nil {
				ctx.Post(func() { ui.Current().Toast("读取备份文件失败: " + err.Error()) })
				return
			}
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent:             parent(),
				Type:               mygo.MessageWarning,
				Title:              "导入配置与状态",
				Message:            "导入将覆盖当前的订阅、设置与已读记录，且无法撤销。确定要导入吗？",
				Buttons:            []string{"导入", "取消"},
				DefaultButton:      1,
				CancelButton:       1,
				DestructiveButtons: []int{0},
			})
			if err != nil {
				ctx.Post(func() { ui.Current().Toast("打开确认对话框失败: " + err.Error()) })
				return
			}
			if res.Button != 0 {
				return
			}
			if err := ctrl.ImportBackup(data); err != nil {
				ctx.Post(func() { ui.Current().Toast("导入配置与状态失败: " + err.Error()) })
				return
			}
			ctx.Post(func() {
				ui.Current().Toast("导入完成，应用即将重启")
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
		cardTitle(func() *ui.SVG { return svgInfo }, "数据备份与迁移")
		settingRow("导出配置与状态", "将订阅、设置与已读记录导出为 JSON 文件，便于备份和换机迁移；文件包含 GitHub Token 等敏感信息，请妥善保管。", func() {
			ui.PrimaryButton("导出").Style(primaryBtn).OnClick(exportBackup)
		})
		settingRow("导入配置与状态", "从 JSON 备份文件恢复订阅、设置与已读记录，导入后会覆盖当前数据并重新启动应用。", func() {
			ui.PrimaryButton("导入").Style(primaryBtn).OnClick(importBackup)
		})
	})
}
