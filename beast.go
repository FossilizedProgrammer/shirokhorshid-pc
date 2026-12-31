package main

// Beast mode "Parallel attempts" — exact Android
// BeastModeWorkersPreference: slider with stops 10/30/100/250, steps
// 1/5/10 between stops, range 10..250, default 30, tap row for exact
// number, high/very-high warning notes. Row visible only while Beast
// mode is on (MoreOptionsPreferenceActivity setVisible).

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

const (
	beastWorkersMin     = 10
	beastWorkersMax     = 250
	beastWorkersDefault = 30
)

var (
	beastStops = []int{10, 30, 100, 250}
	beastSteps = []int{1, 5, 10}
)

func clampBeastWorkers(v int) int {
	if v < beastWorkersMin {
		return beastWorkersMin
	}
	if v > beastWorkersMax {
		return beastWorkersMax
	}
	return v
}

// progress 0..300 (100 units per segment), Android progressToValue.
func beastProgressToValue(progress int) int {
	if progress < 0 {
		progress = 0
	}
	if progress > 300 {
		progress = 300
	}
	seg := progress / 100
	if seg > 2 {
		seg = 2
	}
	f := float64(progress-seg*100) / 100
	lo, hi, step := beastStops[seg], beastStops[seg+1], beastSteps[seg]
	raw := int((float64(lo)+f*float64(hi-lo))/float64(step)+0.5) * step
	if raw < lo {
		raw = lo
	}
	if raw > hi {
		raw = hi
	}
	return clampBeastWorkers(raw)
}

func beastValueToProgress(v int) int {
	v = clampBeastWorkers(v)
	for seg := 0; seg < 3; seg++ {
		if v <= beastStops[seg+1] {
			f := float64(v-beastStops[seg]) / float64(beastStops[seg+1]-beastStops[seg])
			return seg*100 + int(f*100+0.5)
		}
	}
	return 300
}

// beastWorkersRow is the Android slider row. Tapping the title opens
// the exact-number dialog (existing edit dialog, clamped on save).
func (u *UI) beastWorkersRow() layout.Widget {
	L := func(k string) string { return tr(u.lang, k) }
	return func(gtx layout.Context) layout.Dimensions {
		cur, _ := strconv.Atoi(u.field("beast_workers").editor.Text())
		cur = clampBeastWorkers(cur)
		// Sync slider when value changed elsewhere (dialog/load).
		if !u.beastSlider.Dragging() {
			u.beastSlider.Value = float32(beastValueToProgress(cur)) / 300
		}
		if u.beastSlider.Update(gtx) {
			v := beastProgressToValue(int(u.beastSlider.Value*300 + 0.5))
			u.field("beast_workers").editor.SetText(strconv.Itoa(v))
			cur = v
		}
		return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.rowBtn("beast_title").Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if u.rowBtn("beast_title").Clicked(gtx) {
								u.openEdit(u.field("beast_workers"), L("beast_workers_t"))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, 16, colFG, L("beast_workers_t"))
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, 14, colText2, L("beast_workers_s"))
								}),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sl := material.Slider(u.th, &u.beastSlider)
						sl.Color = colGold
						return u.row(gtx, layout.Middle,
							layout.Flexed(1, sl.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.label(gtx, 16, colFG, strconv.Itoa(cur))
								})
							}),
						)
					}),
				}
				if cur >= 200 {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.label(gtx, 14, colDanger, L("beast_very_high"))
					}))
				} else if cur > 100 {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.label(gtx, 14, colDanger, L("beast_high"))
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
	}
}
