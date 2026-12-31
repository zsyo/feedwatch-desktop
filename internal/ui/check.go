package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/domain"
)

// checkSummaryText formats the headline of a check cycle for the status row
// and the result dialog.
func checkSummaryText(p domain.CheckProgress) string {
	if p.Running {
		return fmt.Sprintf("正在检查 %d/%d", p.Done, p.Total)
	}
	if p.FinishedAt.IsZero() {
		return ""
	}
	timeText := p.FinishedAt.Local().Format("15:04")
	if p.Total == 0 {
		return "上次检查 " + timeText + " · 没有可检查的订阅"
	}
	counts := map[domain.FeedCheckStatus]int{}
	for _, r := range p.Results {
		counts[r.Status]++
	}
	parts := []string{"上次检查 " + timeText}
	if n := counts[domain.FeedCheckOK]; n > 0 {
		parts = append(parts, fmt.Sprintf("正常 %d", n))
	}
	if n := counts[domain.FeedCheckUnchanged]; n > 0 {
		parts = append(parts, fmt.Sprintf("无变化 %d", n))
	}
	if n := counts[domain.FeedCheckFailed]; n > 0 {
		parts = append(parts, fmt.Sprintf("失败 %d", n))
	}
	if n := counts[domain.FeedCheckSkipped]; n > 0 {
		parts = append(parts, fmt.Sprintf("跳过 %d", n))
	}
	if n := counts[domain.FeedCheckPending]; n > 0 {
		parts = append(parts, fmt.Sprintf("等待 %d", n))
	}
	return strings.Join(parts, " · ")
}

func checkStatusLabel(status domain.FeedCheckStatus) string {
	switch status {
	case domain.FeedCheckOK:
		return "正常"
	case domain.FeedCheckUnchanged:
		return "无变化"
	case domain.FeedCheckFailed:
		return "失败"
	case domain.FeedCheckSkipped:
		return "跳过"
	default:
		return "等待中"
	}
}

func checkStatusColor(status domain.FeedCheckStatus) s.Color {
	switch status {
	case domain.FeedCheckFailed:
		return s.Palette.Danger
	case domain.FeedCheckSkipped:
		return s.Palette.Warning
	case domain.FeedCheckOK:
		return s.Palette.Success
	default:
		return s.Palette.TextMuted
	}
}

// checkProgressDialog renders the per-feed result summary dialog opened from
// the check status row.
func checkProgressDialog(
	checkOpen *ui.Signal[bool],
	progress *ui.Signal[domain.CheckProgress],
	results *ui.Memo[[]domain.FeedCheckResult],
) {
	ui.Dialog(checkOpen, func(panel ui.Element) {
		panel.Style(s.Width(520), s.Gap(12), s.Radius(16))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Icon(func() *ui.SVG { return svgRefresh }).Style(s.Size(18, 18), s.TextColor(s.Palette.Accent))
			ui.Text("检查进度与结果").Style(s.Of(
				s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1),
			))
		})
		ui.Text(func() string { return checkSummaryText(progress.Get()) }).Style(s.Of(
			s.FontSize(12), s.TextColor(s.Palette.TextMuted),
		))
		ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
			ui.Text("本轮没有检查任何订阅。").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		}, func() {
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(320))).
				ScrollbarInsets(s.Pad(4, 2, 4, 0)).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.For(results, func(r domain.FeedCheckResult) string { return r.Feed }, func(r domain.FeedCheckResult) {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
								ui.Text(r.Feed).Style(s.Of(
									s.FontSize(13), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true),
								))
								ui.Text(checkStatusLabel(r.Status)).Style(s.Of(
									s.FontSize(12), s.TextColor(checkStatusColor(r.Status)), s.NoShrink(true),
								))
							})
							ui.Show(func() bool { return r.Error != "" }, func() {
								ui.Text(r.Error).Style(s.Of(
									s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2),
								))
							})
						})
					})
				})
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
			ui.PrimaryButton("关闭").Style(primaryBtn).OnClick(func() { checkOpen.Set(false) })
		})
	})
}
