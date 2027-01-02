package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/assets"
	"feedwatch/internal/config"
	"feedwatch/resources/locales"
)

const (
	logWindowMaxLines   = 1000
	logWindowPollPeriod = 500 * time.Millisecond
)

var (
	logWindowMu sync.Mutex
	logWindow   *LogWindow
)

// LogWindow is the live log viewer window. Closing it stops tailing and
// discards the buffered lines; opening it again starts with a fresh buffer.
type LogWindow struct {
	*mygo.Window
	state *logWindowState
}

// logEntry is one formatted line shown in the log viewer.
type logEntry struct {
	seq     int64
	time    string
	level   string
	message string
}

// logRow is one visible log line and its position among the visible lines,
// which gives it its stripe.
type logRow struct {
	entry logEntry
	index int
}

// logWindowState holds the window's controls and the tailing lifecycle.
type logWindowState struct {
	path       string
	entries    *ui.Signal[[]logEntry]
	level      *ui.Signal[string]
	filter     *ui.Signal[string]
	autoScroll *ui.Signal[bool]
	pin        *ui.Signal[bool]

	window    *mygo.Window
	startOnce sync.Once
	stopOnce  sync.Once
	stop      chan struct{}
}

// LocateLogFile reveals path in the system file manager, or opens its
// directory when the file has not been created yet.
func LocateLogFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("log file path is empty")
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return mygo.Shell.RevealItem(path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return mygo.Shell.OpenPath(dir)
}

// OpenLogWindow shows the log viewer for path, focusing the existing window
// when it is still open.
func OpenLogWindow(path string) {
	logWindowMu.Lock()
	defer logWindowMu.Unlock()
	if logWindow != nil && !logWindow.IsDestroyed() {
		logWindow.Restore()
		logWindow.Show()
		logWindow.Focus()
		return
	}
	win := NewLogWindow(path)
	logWindow = win
	win.Restore()
	win.Show()
	win.Focus()
}

// NewLogWindow creates the live log viewer window for path.
func NewLogWindow(path string) *LogWindow {
	st := &logWindowState{
		path:       path,
		entries:    ui.NewSignalFunc([]logEntry(nil), nil),
		level:      ui.NewSignal(config.LogLevelInfo),
		filter:     ui.NewSignal(""),
		autoScroll: ui.NewSignal(true),
		pin:        ui.NewSignal(false),
		stop:       make(chan struct{}),
	}
	lw := &LogWindow{state: st}
	// The view runs once NewWindow returns; pass a getter so the custom title
	// bar reaches the live window instead of the nil value captured here.
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:             locales.LogWindowTitle(),
		Width:             780,
		Height:            520,
		MinWidth:          640,
		MinHeight:         420,
		StateKey:          "log-viewer",
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		AutoHideMenuBar:   true,
		// The same combination as the main window keeps the native UI on the
		// DirectComposition path, which avoids NVIDIA overlay flicker and
		// stutter on Windows 11.
		Vibrancy: mygo.VibrancySidebar,
		Content:  ui.View(st.view(func() *mygo.Window { return win })),
	})
	if err := win.SetIcon(assets.WindowIcon()); err != nil {
		log.Println("window icon:", err)
	}
	lw.Window = win
	st.window = win
	win.OnClose(func(*mygo.CloseEvent) { st.close() })
	return lw
}

// close stops tailing and clears the local buffer.
func (st *logWindowState) close() {
	st.stopOnce.Do(func() {
		close(st.stop)
		st.entries.Set(nil)
	})
}

// start launches the tail goroutine once the view has a context to post on.
func (st *logWindowState) start(ctx *ui.Context) {
	st.startOnce.Do(func() {
		go st.tailLoop(ctx)
	})
}

// tailLoop polls latest.log and appends new lines to the window buffer.
func (st *logWindowState) tailLoop(ctx *ui.Context) {
	ticker := time.NewTicker(logWindowPollPeriod)
	defer ticker.Stop()
	var (
		offset   int64
		partial  string
		lastInfo os.FileInfo
		nextSeq  int64
	)
	st.poll(ctx, &offset, &partial, &lastInfo, &nextSeq)
	for {
		select {
		case <-st.stop:
			return
		case <-ticker.C:
			st.poll(ctx, &offset, &partial, &lastInfo, &nextSeq)
		}
	}
}

// poll reads the bytes appended to the log file since the last call. A
// replaced or truncated file restarts reading from its beginning.
func (st *logWindowState) poll(ctx *ui.Context, offset *int64, partial *string, lastInfo *os.FileInfo, nextSeq *int64) {
	if st.path == "" {
		return
	}
	f, err := os.Open(st.path)
	if err != nil {
		if os.IsNotExist(err) {
			*offset = 0
			*partial = ""
			*lastInfo = nil
		}
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	if (*lastInfo != nil && !os.SameFile(*lastInfo, info)) || info.Size() < *offset {
		*offset = 0
		*partial = ""
	}
	*lastInfo = info
	if info.Size() == *offset {
		return
	}
	if _, err := f.Seek(*offset, io.SeekStart); err != nil {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, info.Size()-*offset))
	if err != nil {
		return
	}
	*offset += int64(len(data))
	content := *partial + string(data)
	lines := strings.Split(content, "\n")
	if strings.HasSuffix(content, "\n") {
		lines = lines[:len(lines)-1]
		*partial = ""
	} else {
		*partial = lines[len(lines)-1]
		lines = lines[:len(lines)-1]
	}
	parsed := make([]logEntry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		*nextSeq++
		parsed = append(parsed, parseLogLine(line, *nextSeq))
	}
	if len(parsed) == 0 {
		return
	}
	select {
	case <-st.stop:
		return
	default:
	}
	ctx.Post(func() {
		if len(parsed) > logWindowMaxLines {
			parsed = parsed[len(parsed)-logWindowMaxLines:]
		}
		next := append(slices.Clone(st.entries.Peek()), parsed...)
		if len(next) > logWindowMaxLines {
			next = next[len(next)-logWindowMaxLines:]
		}
		st.entries.Set(next)
	})
}

// parseLogLine turns one JSON Lines record into a display entry. Lines that
// are not JSON records, such as panic output, are shown verbatim.
func parseLogLine(raw string, seq int64) logEntry {
	entry := logEntry{seq: seq}
	var fields map[string]any
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields) == 0 {
		entry.message = raw
		return entry
	}
	if v, ok := fields["time"].(string); ok {
		delete(fields, "time")
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			entry.time = t.Local().Format("15:04:05")
		} else {
			entry.time = v
		}
	}
	if v, ok := fields["level"].(string); ok {
		delete(fields, "level")
		entry.level = strings.ToUpper(strings.TrimSpace(v))
	}
	msg, _ := fields["msg"].(string)
	delete(fields, "msg")
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(msg)
	for _, k := range keys {
		b.WriteByte(' ')
		b.WriteString(k)
		b.WriteByte('=')
		if text, ok := fields[k].(string); ok {
			b.WriteString(text)
		} else {
			b.WriteString(fmt.Sprint(fields[k]))
		}
	}
	entry.message = b.String()
	if entry.message == "" {
		entry.message = raw
	}
	return entry
}

// logCopyJSON renders one log line as the three-key JSON object copied when
// the row is double-clicked. Non-JSON lines have an empty time and level.
func logCopyJSON(e logEntry) string {
	b, err := json.Marshal(struct {
		Time    string `json:"time"`
		Level   string `json:"level"`
		Message string `json:"message"`
	}{
		Time:    e.time,
		Level:   e.level,
		Message: e.message,
	})
	if err != nil {
		return ""
	}
	return string(b)
}

// logCopyPart is one selected text part with the row it belongs to.
type logCopyPart struct {
	text string
	row  int64
	ok   bool
}

// logCopyText builds the clipboard text of a selection over the log lines:
// the time, level and message of one row stay on one line separated by
// spaces, and rows are joined by newlines.
func logCopyText(parts []ui.SelectedText, rowOf map[uint64]int64) string {
	items := make([]logCopyPart, 0, len(parts))
	for _, p := range parts {
		seq, ok := rowOf[p.Element.ID()]
		items = append(items, logCopyPart{
			text: logSelectionSlice(p.Text, p.Start, p.End),
			row:  seq,
			ok:   ok,
		})
	}
	return joinLogSelection(items)
}

func logSelectionSlice(text string, start, end int) string {
	runes := []rune(text)
	start = max(0, min(start, len(runes)))
	end = max(0, min(end, len(runes)))
	if start > end {
		start, end = end, start
	}
	return string(runes[start:end])
}

func joinLogSelection(parts []logCopyPart) string {
	var b strings.Builder
	var prevRow int64
	haveRow := false
	for _, p := range parts {
		if p.text == "" {
			continue
		}
		if b.Len() > 0 {
			if p.ok && haveRow && p.row == prevRow {
				b.WriteByte(' ')
			} else {
				b.WriteByte('\n')
			}
		}
		b.WriteString(p.text)
		if p.ok {
			prevRow, haveRow = p.row, true
		} else {
			haveRow = false
		}
	}
	return b.String()
}

// logLevelRank maps a level name to its severity for the "show level"
// threshold. Unknown levels, including non-JSON lines, count as info.
func logLevelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case config.LogLevelDebug:
		return 0
	case config.LogLevelWarn:
		return 2
	case config.LogLevelError:
		return 3
	default:
		return 1
	}
}

func logLevelCell(level string) string {
	switch level {
	case "ERROR":
		return "ERROR"
	case "WARN":
		return "WARN "
	case "INFO":
		return "INFO "
	case "DEBUG":
		return "DEBUG"
	default:
		return level
	}
}

func logLevelColor(level string) s.Color {
	switch level {
	case "ERROR":
		return s.Palette.Danger
	case "WARN":
		return s.Palette.Warning
	case "INFO":
		return s.Palette.Accent
	default:
		return s.Palette.TextMuted
	}
}

// scrollKey changes when the visible rows or the scrolling controls change,
// so the viewer can follow the newest line while auto-scroll is on.
type scrollKey struct {
	seq    int64
	auto   bool
	level  string
	filter string
}

// view builds the log viewer's content. win returns the live window for the
// custom title bar's controls.
func (st *logWindowState) view(win func() *mygo.Window) func() {
	return func() {
		ctx := ui.Current()
		appIcon, err := ui.DecodeBitmap(assets.WindowIcon())
		if err != nil {
			log.Println("app icon:", err)
		}
		ctx.SetThemes(appThemes())
		ctx.SetTooltipStyle(s.Of(
			s.Background(s.Palette.Surface),
			s.TextColor(s.Palette.Text),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Radius(10),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.08)}),
		))
		vibrant := ctx.Vibrancy()
		ctx.Root().Style(s.Dynamic(func() s.Attr {
			if vibrant.Get() {
				return s.Background(s.Transparent)
			}
			return s.Attr{}
		}))
		st.start(ctx)

		scroll := ui.NewScrollState()
		visible := ui.NewMemoFunc(func() []logRow {
			list := st.entries.Get()
			threshold := logLevelRank(st.level.Get())
			needle := strings.ToLower(strings.TrimSpace(st.filter.Get()))
			rows := make([]logRow, 0, len(list))
			for _, e := range list {
				if logLevelRank(e.level) < threshold {
					continue
				}
				if needle != "" && !strings.Contains(strings.ToLower(e.message), needle) {
					continue
				}
				rows = append(rows, logRow{entry: e, index: len(rows)})
			}
			return rows
		}, func(a, b []logRow) bool { return slices.Equal(a, b) })

		ui.Watch(func() scrollKey {
			rows := visible.Get()
			key := scrollKey{auto: st.autoScroll.Get(), level: st.level.Get(), filter: st.filter.Get()}
			if len(rows) > 0 {
				key.seq = rows[len(rows)-1].entry.seq
			}
			return key
		}, func(key, _ scrollKey) {
			if key.auto && key.seq > 0 {
				scroll.ScrollTo(0, math.MaxFloat32)
			}
		})

		togglePin := func() {
			next := !st.pin.Get()
			st.pin.Set(next)
			if st.window != nil {
				st.window.SetAlwaysOnTop(next)
			}
		}

		labelStyle := s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true))
		ui.Column().Style(rootStyle).Children(func() {
			customTitleBar(win, func() string { return locales.LogWindowTitle() }, appIcon)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Grow(1), s.Height(s.Fill),
				s.Padding(12, 14), s.Gap(10),
				s.Background(s.Palette.Background),
			)).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.NoShrink(true))).Children(func() {
					ui.Text(locales.LogWindowLevelLabel()).Style(labelStyle)
					ui.SelectNamed(st.level, logLevelOptions, logLevelName).Style(s.Width(110)).Label(locales.LogWindowLevelLabel())
					ui.Checkbox(st.autoScroll, locales.LogWindowAutoScroll())
					ui.Button(locales.LogWindowClear()).Style(primaryBtn).OnClick(func() { st.entries.Set(nil) })
					ui.Text(locales.LogWindowFilterLabel()).Style(labelStyle)
					ui.TextInput(st.filter).Placeholder(locales.LogWindowFilterPlaceholder()).Style(s.Grow(1))
					ui.Show(func() bool { return st.pin.Get() }, func() {
						ui.PrimaryButton(locales.LogWindowPin()).Style(primaryBtn).OnClick(togglePin)
					}, func() {
						ui.Button(locales.LogWindowPin()).Style(primaryBtn).OnClick(togglePin)
					})
				})

				ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
						ui.Text(func() string {
							if len(st.entries.Get()) == 0 {
								return locales.LogWindowEmpty()
							}
							return locales.LogWindowNoMatch()
						}).Style(s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted)))
					})
				}, func() {
					rowOf := make(map[uint64]int64)
					ui.ScrollView().Style(s.Of(
						s.Width(s.Fill), s.Grow(1), s.Radius(10),
						s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					)).TrackScroll(scroll).ScrollbarInsets(s.Pad(8, 2, 8, 0)).Children(func() {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(4),
							s.Padding(8, 12, 8, 14),
						)).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
							return transfer.TextData(logCopyText(parts, rowOf))
						}).Children(func() {
							ui.For(visible, func(r logRow) int64 { return r.entry.seq }, func(r logRow) {
								logRowView(r, ctx, rowOf)
							})
						})
					})
				})
			})
		})
	}
}

// logRowView renders one log line with its time, level and message. All
// three texts share one font size and line height so their first lines sit
// on the same baseline when the message wraps. Double-clicking a row copies
// it as JSON; rowOf records each text's row so a copied selection keeps a
// row's parts on one line.
func logRowView(r logRow, ctx *ui.Context, rowOf map[uint64]int64) {
	e := r.entry
	color := logLevelColor(e.level)
	style := s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Start))
	if r.index%2 == 1 {
		style = s.Of(style, s.Radius(6), s.Background(s.LightDark(
			s.RGBA(0, 0, 0, 0.07), s.RGBA(255, 255, 255, 0.10),
		)))
	}
	ui.Row().Style(style).ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks == 2 {
			ctx.WriteClipboard(logCopyJSON(e))
			ctx.Toast(locales.LogWindowCopied())
		}
	}).Children(func() {
		timeEl := ui.Text(e.time).Style(s.Of(
			s.FontSize(12), s.TextColor(s.Palette.TextMuted),
			s.Width(60), s.NoShrink(true), s.NoWrap(true),
		))
		levelEl := ui.Text(logLevelCell(e.level)).Style(s.Of(
			s.FontSize(12), s.TextColor(color),
			s.Width(46), s.NoShrink(true), s.NoWrap(true),
		))
		msgEl := ui.Text(e.message).Style(s.Of(
			s.FontSize(12), s.TextColor(s.Palette.Text), s.Grow(1),
		))
		ids := []uint64{timeEl.ID(), levelEl.ID(), msgEl.ID()}
		for _, id := range ids {
			rowOf[id] = e.seq
		}
		ui.OnCleanup(func() {
			for _, id := range ids {
				delete(rowOf, id)
			}
		})
	})
}
