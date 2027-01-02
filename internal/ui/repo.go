package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"feedwatch/internal/catalog"
	"feedwatch/internal/config"
	"feedwatch/internal/domain"
	"feedwatch/internal/filter"
	"feedwatch/resources/locales"
)

// iconButton is a compact icon-only button with a hover tooltip.
func iconButton(icon func() *ui.SVG, tip string, color s.Color, onClick func()) ui.Element {
	return ui.Row().Style(iconBtnStyle).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Size(16, 16), s.TextColor(color))
	})
}

// repoIcon chooses the line icon for a subscription's source type.
func repoIcon(t string) func() *ui.SVG {
	if t == "atom" {
		return func() *ui.SVG { return svgRss }
	}
	return func() *ui.SVG { return svgGithub }
}

// repoListItem renders one subscription in the left list of the "my
// subscriptions" page. Clicking it selects the subscription on the right.
func repoListItem(
	r config.RepoConfig,
	selected *ui.Signal[string],
	onSelect func(string),
	lastChecked *ui.Signal[map[string]time.Time],
	unreadFeeds *ui.Signal[map[string]bool],
	feedErrors *ui.Signal[map[string]domain.FeedError],
) {
	chosen := func() bool { return selected.Get() == r.Name }
	ui.Row().Style(s.Of(
		repoItemStyle, s.Gap(10), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if !chosen() {
				return s.Attr{}
			}
			return s.Background(s.Palette.Selection)
		}),
	)).OnClick(func() { onSelect(r.Name) }).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(32), s.Height(32), s.Radius(9), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				if chosen() {
					return s.Background(s.Palette.Surface)
				}
				return s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.05)))
			}),
		)).Children(func() {
			ui.Icon(repoIcon(r.Type)).Style(s.Size(16, 16), s.TextColor(func() s.Color {
				if chosen() {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}))
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				ui.Text(r.Name).Style(s.Of(
					s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true),
				))
				ui.Show(func() bool { return unreadFeeds.Get()[r.Name] }, func() {
					ui.Text(locales.SubsNewBadge()).Style(newBadgeStyle)
				})
				ui.Show(func() bool { return feedErrors.Get()[r.Name].Kind != "" }, func() {
					errorBadge(feedErrors.Get()[r.Name])
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(5), s.Align(s.Center))).Children(func() {
				ui.Text(typeLabel(r.Type)).Style(s.Of(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
				))
				if g := strings.TrimSpace(r.Group); g != "" {
					ui.Text("· " + truncateProcessLabel(g, 10)).Style(s.Of(
						s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
					)).Tooltip(g)
				}
				if !r.Enabled {
					ui.Text(locales.SubsDisabled()).Style(s.Of(
						s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
					))
				}
				if d := r.Interval.D(); d > 0 {
					ui.Text(func() string { return "· " + intervalName(d.String()) }).Style(s.Of(
						s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
					))
				}
				ui.Box().Style(s.Grow(1))
				ui.Text(func() string {
					if err := feedErrors.Get()[r.Name]; err.Kind != "" {
						if err.At.IsZero() {
							return locales.SubsCheckFailed()
						}
						return locales.SubsCheckFailedAt(err.At.Local().Format("01-02 15:04"))
					}
					t := lastChecked.Get()[r.Name]
					if t.IsZero() {
						return locales.SubsUnchecked()
					}
					return t.Local().Format("01-02 15:04")
				}).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)))
			})
		})
	})
}

// releaseRow renders one release of the selected subscription. Clicking the
// row marks it read and opens the full release message in a dialog. A read
// release also offers a button that marks it unread again.
func releaseRow(rel domain.Release, unread *ui.Signal[bool], viewing *ui.Signal[*domain.Release], onRead, onUnread func(domain.Release)) {
	title := rel.Title
	if title == "" {
		title = rel.Version
	}
	if title == "" {
		title = rel.ID
	}
	row := ui.Row().Style(s.Of(
		releaseRowStyle, s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if !unread.Get() {
				return s.Attr{}
			}
			return s.Background(s.LightDark(s.RGBA(37, 99, 235, 0.06), s.RGBA(96, 165, 250, 0.10)))
		}),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Width(3), s.Align(s.Stretch), s.Radius(2), s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				if !unread.Get() {
					return s.Background(s.Transparent)
				}
				return s.Background(s.Palette.Accent)
			}),
		))
		ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1),
				))
				ui.Show(func() bool { return unread.Get() }, func() {
					ui.Text(locales.SubsNewBadge()).Style(newBadgeStyle)
				})
			})
			if t := rel.EffectiveTime(); !t.IsZero() {
				ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Children(func() {
					ui.Icon(func() *ui.SVG { return svgClock }).Style(s.Size(13, 13), s.TextColor(s.Palette.TextMuted))
					ui.Text(t.Local().Format("2006-01-02 15:04")).Style(s.Of(
						s.FontSize(12), s.TextColor(s.Palette.TextMuted),
					))
				})
			}
		})
		ui.Show(func() bool { return !unread.Get() }, func() {
			ui.Button(locales.ReleaseMarkUnread()).Style(unreadBtnStyle).OnClick(func() {
				if onUnread != nil {
					onUnread(rel)
				}
			})
		})
		ui.Text(locales.ReleaseViewNote()).Style(s.Of(badgeStyle, s.NoShrink(true)))
	})
	row.OnClick(func() {
		if onRead != nil {
			onRead(rel)
		}
		viewing.Set(&rel)
	})
}

func typeLabel(t string) string {
	switch t {
	case "atom":
		return "Atom"
	case "gitee":
		return "Gitee"
	case "gitcode":
		return "GitCode"
	case "cnb.cool":
		return "CNB"
	default:
		return "GitHub"
	}
}

func errorBadgeLabel(kind string) string {
	switch kind {
	case domain.FeedErrorNotFound:
		return locales.FeedErrorNotFound()
	case domain.FeedErrorGone:
		return locales.FeedErrorGone()
	case domain.FeedErrorDMCA:
		return locales.FeedErrorDMCA()
	case domain.FeedErrorRedirect:
		return locales.FeedErrorRedirect()
	default:
		return locales.FeedErrorUnavailable()
	}
}

func errorBadgeDescription(kind string) string {
	switch kind {
	case domain.FeedErrorNotFound:
		return locales.FeedErrorNotFoundDesc()
	case domain.FeedErrorGone:
		return locales.FeedErrorGoneDesc()
	case domain.FeedErrorDMCA:
		return locales.FeedErrorDMCADesc()
	case domain.FeedErrorRedirect:
		return locales.FeedErrorRedirectDesc()
	default:
		return locales.FeedErrorUnavailableDesc()
	}
}

// errorBadge renders the red badge for a feed with a current fetch error.
func errorBadge(err domain.FeedError) ui.Element {
	label := errorBadgeLabel(err.Kind)
	tip := errorBadgeDescription(err.Kind)
	if !err.At.IsZero() {
		tip += locales.FeedErrorLastFailedAt(err.At.Local().Format("01-02 15:04"))
	}
	return ui.Row().Style(s.Of(s.Gap(5), s.Align(s.Center))).Tooltip(tip).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Children(func() {
			ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(999), s.Background(s.Palette.Danger)))
			ui.Text(label).Style(errorBadgeStyle)
		})
}

// Signal aliases keep the form helper signatures readable.
type strSignal = *ui.Signal[string]

// parseRuleLines splits a textarea into trimmed, non-empty rule patterns.
func parseRuleLines(raw string) []string {
	var out []string
	for line := range strings.SplitSeq(raw, "\n") {
		if p := strings.TrimSpace(line); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// filterTestMessage runs the form's current filter rules against a sample
// release title and returns a human-readable result.
func filterTestMessage(fType, title, include, exclude, versionPattern string) string {
	if !config.IsReleasesSource(fType) {
		return ""
	}
	sample := strings.TrimSpace(title)
	if sample == "" {
		return locales.FilterTestPrompt()
	}
	rules := filter.Rules{
		TrustSourceStability: true,
		Include:              parseRuleLines(include),
		Exclude:              parseRuleLines(exclude),
		VersionPattern:       strings.TrimSpace(versionPattern),
	}
	res, err := filter.Test(rules, sample)
	if err != nil {
		return locales.FilterTestInvalidRegex(err.Error())
	}
	version := res.Version
	if version == "" {
		version = locales.FilterTestUnparsed()
	}
	if !res.Kept {
		return locales.FilterTestIgnored(res.Reason, version)
	}
	if !res.VersionMatched {
		return locales.FilterTestKeptFallback(version)
	}
	return locales.FilterTestKept(version)
}

var repoIntervalOptions = []string{"", "5m", "10m", "15m", "30m", "1h", "2h", "6h", "12h"}

func repoIntervalName(v string) string {
	if strings.TrimSpace(v) == "" {
		return locales.FormIntervalFollowGlobal()
	}
	return intervalName(v)
}

// discoverFormState groups the feed discovery signals and actions used by the
// address field of the subscription form.
type discoverFormState struct {
	note     *ui.Signal[string]
	results  *ui.Signal[[]domain.FeedCandidate]
	onRun    func()
	onAuto   func()
	onChange func()
	onPick   func(domain.FeedCandidate)
}

// candidateName suggests a subscription name for a discovered feed.
func candidateName(c domain.FeedCandidate) string {
	if config.IsReleasesSource(c.Type) {
		return c.URL
	}
	if title := strings.TrimSpace(c.Title); title != "" {
		return title
	}
	return c.URL
}

// candidateLabel renders one discovered feed as a button label.
func candidateLabel(c domain.FeedCandidate) string {
	label := c.URL
	if title := strings.TrimSpace(c.Title); title != "" {
		label = title + " · " + c.URL
	}
	if runes := []rune(label); len(runes) > 56 {
		label = string(runes[:55]) + "…"
	}
	return label
}

// repoForm renders the add/edit subscription form, shown inside a dialog.
// When catalogPreset is non-nil the form edits a catalog subscription: the
// source type is limited to the preset's options and the address stays in
// sync with the chosen type as a read-only field without discovery controls.
func repoForm(
	formOpen *ui.Signal[bool],
	formEdit strSignal,
	catalogPreset *ui.Signal[*catalog.Preset],
	fName, fType, fURL, fToken, fScope, fInclude, fExclude, fVersionPattern, fTestTitle, fNotifyMode, fInterval, fGroup strSignal,
	formErr *ui.Memo[string],
	groups *ui.Memo[[]string],
	discover discoverFormState,
	saveForm func(*ui.Context),
) {
	preset := catalogPreset.Get()
	catalogMode := preset != nil

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
		ui.Icon(func() *ui.SVG { return svgRss }).Style(s.Size(18, 18), s.TextColor(s.Palette.Accent))
		ui.Text(func() string {
			if formEdit.Get() == "" {
				return locales.SubsAdd()
			}
			return locales.SubsEdit()
		}).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1)))
	})

	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(360))).
		ScrollbarInsets(s.Pad(4, 2, 4, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 0, 0)).Children(func() {
			ui.Form(func() {
				ui.Field(locales.FormFieldName(), func() {
					ui.TextInput(fName).Placeholder(locales.FormNamePlaceholder())
				})
				ui.Field(locales.FormFieldType(), func() {
					if catalogMode {
						ui.Select(fType, catalogSourceTypes(*preset)).OnChange(func() {
							fURL.Set(catalogSourceURL(*preset, fType.Get()))
						})
						return
					}
					ui.Select(fType, []string{"github", "atom", "gitee", "gitcode", "cnb.cool"}).OnChange(discover.onChange)
				})
				ui.Field(locales.FormFieldURL(), func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Show(func() bool { return config.IsReleasesSource(fType.Get()) }, func() {
							input := ui.TextInput(fURL).Placeholder(locales.FormURLGitHubPlaceholder())
							if catalogMode {
								input.ReadOnly(true)
							} else {
								input.OnFocusLeave(discover.onAuto).OnChange(discover.onChange)
							}
						}, func() {
							input := ui.TextInput(fURL).Placeholder(locales.FormURLAtomPlaceholder())
							if catalogMode {
								input.ReadOnly(true)
							} else {
								input.OnFocusLeave(discover.onAuto).OnChange(discover.onChange)
							}
						})
						ui.Show(func() bool { return !catalogMode }, func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Text(func() string {
									if config.IsReleasesSource(fType.Get()) {
										return locales.FormURLGitHubNote()
									}
									return locales.FormURLAtomNote()
								}).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
									ui.Button(locales.FormDiscover()).Style(primaryBtn).OnClick(discover.onRun)
									ui.Text(func() string { return discover.note.Get() }).Style(s.Of(
										s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1),
									))
								})
								ui.Show(func() bool { return len(discover.results.Get()) > 0 }, func() {
									ui.Row().Style(s.Of(
										s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true),
									)).Children(func() {
										ui.For(discover.results,
											func(c domain.FeedCandidate) string { return c.Type + "|" + c.URL },
											func(c domain.FeedCandidate) {
												ui.Button(candidateLabel(c)).Style(primaryBtn).
													OnClick(func() { discover.onPick(c) })
											})
									})
								})
							})
						})
					})
				})
				ui.Field(locales.FormFieldNotifyMode(), func() {
					ui.SelectNamed(fNotifyMode, repoNotifyModeOptions, repoNotifyModeName)
				})
				ui.Field(locales.FormFieldInterval(), func() {
					ui.SelectNamed(fInterval, repoIntervalOptions, repoIntervalName)
				})
				ui.Field(locales.FormFieldGroup(), func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.TextInput(fGroup).Placeholder(locales.FormGroupPlaceholder())
						ui.Show(func() bool { return len(groups.Get()) > 0 }, func() {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true))).Children(func() {
								ui.For(groups, func(g string) string { return g }, func(g string) {
									ui.Button(g).Style(primaryBtn).OnClick(func() {
										if strings.TrimSpace(fGroup.Get()) == g {
											fGroup.Set("")
											return
										}
										fGroup.Set(g)
									})
								})
							})
						})
					})
				})
				ui.Show(func() bool { return config.IsReleasesSource(fType.Get()) }, func() {
					ui.Field(locales.FormFieldReleaseScope(), func() {
						ui.SelectNamed(fScope, []string{
							config.ReleaseScopeStable,
							config.ReleaseScopePrerelease,
							config.ReleaseScopeAll,
						}, scopeName)
					})
					ui.Show(func() bool { return fType.Get() == "github" }, func() {
						ui.Field(locales.FormFieldToken(), func() {
							ui.TextInput(fToken).Placeholder(locales.FormTokenPlaceholder()).Password(true)
						})
					})
					ui.Field(locales.FormFieldVersionPattern(), func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.TextInput(fVersionPattern).Placeholder(`(\d+\.\d+\.\d+(?:\.\d+)?)`)
							ui.Text(locales.FormVersionPatternNote()).Style(s.Of(
								s.FontSize(11), s.TextColor(s.Palette.TextMuted),
							))
						})
					})
					ui.Field(locales.FormFieldInclude(), func() {
						ui.TextArea(fInclude).Placeholder(locales.FormIncludePlaceholder()).Lines(2, 4).Style(s.Width(s.Fill))
					})
					ui.Field(locales.FormFieldExclude(), func() {
						ui.TextArea(fExclude).Placeholder(locales.FormExcludePlaceholder()).Lines(2, 4).Style(s.Width(s.Fill))
					})
					ui.Field(locales.FormFieldRuleTest(), func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.TextInput(fTestTitle).Placeholder(locales.FormTestTitlePlaceholder())
							ui.Text(func() string {
								return filterTestMessage(fType.Get(), fTestTitle.Get(), fInclude.Get(), fExclude.Get(), fVersionPattern.Get())
							}).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
						})
					})
				})
				ui.Show(func() bool { return fType.Get() == "atom" }, func() {
					ui.Field(locales.FormFieldReleaseItems(), func() {
						ui.Text(locales.FormAtomNote()).Style(s.Of(
							s.FontSize(12), s.TextColor(s.Palette.TextMuted),
						))
					})
				})
			})
		})
	})

	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
		ui.Text(formErr).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1)))
		ui.Button(locales.CommonCancel()).Style(primaryBtn).OnClick(func() { formOpen.Set(false) })
		ui.PrimaryButton(locales.CommonSave()).Style(primaryBtn).OnClick(func() { saveForm(ui.Current()) })
	})
}

func scopeName(v string) string {
	switch v {
	case config.ReleaseScopeStable:
		return locales.FormScopeStable()
	case config.ReleaseScopePrerelease:
		return locales.FormScopePrerelease()
	default:
		return locales.FormScopeAll()
	}
}
