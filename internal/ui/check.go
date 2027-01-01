package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/domain"
	"feedwatch/resources/locales"
)

// checkSummaryText formats the headline of a check cycle for the status row
// and the result dialog.
func checkSummaryText(p domain.CheckProgress) string {
	if p.Running {
		return locales.CheckInProgress(p.Done, p.Total)
	}
	if p.FinishedAt.IsZero() {
		return ""
	}
	timeText := p.FinishedAt.Local().Format("15:04")
	if p.Total == 0 {
		return locales.CheckNoFeeds(timeText)
	}
	counts := map[domain.FeedCheckStatus]int{}
	for _, r := range p.Results {
		counts[r.Status]++
	}
	parts := []string{locales.CheckLast(timeText)}
	if n := counts[domain.FeedCheckOK]; n > 0 {
		parts = append(parts, locales.CheckCountOK(n))
	}
	if n := counts[domain.FeedCheckUnchanged]; n > 0 {
		parts = append(parts, locales.CheckCountUnchanged(n))
	}
	if n := counts[domain.FeedCheckFailed]; n > 0 {
		parts = append(parts, locales.CheckCountFailed(n))
	}
	if n := counts[domain.FeedCheckSkipped]; n > 0 {
		parts = append(parts, locales.CheckCountSkipped(n))
	}
	if n := counts[domain.FeedCheckPending]; n > 0 {
		parts = append(parts, locales.CheckCountPending(n))
	}
	return strings.Join(parts, " · ")
}

func checkStatusLabel(status domain.FeedCheckStatus) string {
	switch status {
	case domain.FeedCheckOK:
		return locales.CheckStatusOK()
	case domain.FeedCheckUnchanged:
		return locales.CheckStatusUnchanged()
	case domain.FeedCheckFailed:
		return locales.CheckStatusFailed()
	case domain.FeedCheckSkipped:
		return locales.CheckStatusSkipped()
	default:
		return locales.CheckStatusPending()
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
			ui.Text(locales.CheckDialogTitle()).Style(s.Of(
				s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1),
			))
		})
		ui.Text(func() string { return checkSummaryText(progress.Get()) }).Style(s.Of(
			s.FontSize(12), s.TextColor(s.Palette.TextMuted),
		))
		ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
			ui.Text(locales.CheckDialogEmpty()).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		}, func() {
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(320))).
				ScrollbarInsets(s.Pad(4, 2, 4, 0)).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(0, 12, 0, 0))).Children(func() {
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
			ui.PrimaryButton(locales.CommonClose()).Style(primaryBtn).OnClick(func() { checkOpen.Set(false) })
		})
	})
}
