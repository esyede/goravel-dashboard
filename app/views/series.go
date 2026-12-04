package views

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"goravel/app/support"
)

// Series is a zero-filled daily series, oldest day first (support.DailyCounts).
type Series []support.DayCount

func (s Series) Total() int64 {
	var sum int64
	for _, day := range s {
		sum += day.Count
	}

	return sum
}

// Window sums the n days ending offset days before the last bucket.
func (s Series) Window(n, offset int) int64 {
	end := len(s) - offset
	start := max(0, end-n)
	if end <= 0 {
		return 0
	}

	return s[start:end].Total()
}

// Today is the last bucket's count.
func (s Series) Today() int64 {
	if len(s) == 0 {
		return 0
	}

	return s[len(s)-1].Count
}

// Peak is the busiest day (first one on ties); ok is false when all are zero.
func (s Series) Peak() (support.DayCount, bool) {
	best := support.DayCount{Count: -1}
	for _, day := range s {
		if day.Count > best.Count {
			best = day
		}
	}

	return best, best.Count > 0
}

func (s Series) Counts() []int64 {
	out := make([]int64, len(s))
	for i, day := range s {
		out[i] = day.Count
	}

	return out
}

// Trend is a change badge: tone is a template color (success, warning,
// danger, muted), Up/Down pick the arrow.
type Trend struct {
	Tone string
	Up   bool
	Down bool
	Text string
	Hint string // tooltip: what the change is measured against
}

// WeekTrend compares the last 7 days with the 7 before; nil when both are empty.
func (s Series) WeekTrend(p *Page) *Trend {
	trend := s.weekTrend()
	if trend != nil {
		trend.Hint = p.T("ui.trend.week")
	}

	return trend
}

func (s Series) weekTrend() *Trend {
	current, previous := s.Window(7, 0), s.Window(7, 7)
	switch {
	case current == 0 && previous == 0:
		return nil
	case previous == 0:
		return &Trend{Tone: "success", Up: true, Text: fmt.Sprintf("+%d", current)}
	}

	pct := (current - previous) * 100 / previous
	trend := &Trend{Tone: "muted", Text: fmt.Sprintf("%d%%", pct)}
	if pct > 0 {
		trend = &Trend{Tone: "success", Up: true, Text: fmt.Sprintf("+%d%%", pct)}
	} else if pct < 0 {
		trend = &Trend{Tone: "warning", Down: true, Text: fmt.Sprintf("%d%%", pct)}
	}

	return trend
}

// Added is a "+n" badge for a creation series (nil when nothing was added).
func (s Series) Added(p *Page) *Trend {
	if total := s.Total(); total > 0 {
		return &Trend{Tone: "success", Up: true, Text: fmt.Sprintf("+%d", total), Hint: p.Tf("ui.trend.added", map[string]string{"count": strconv.Itoa(len(s))})}
	}

	return nil
}

// sparklinePaths draws counts into the template's 100×34 sparkline box:
// the filled area and the line on top.
func sparklinePaths(counts []int64) (area, line string) {
	if len(counts) == 0 {
		return "", ""
	}

	var peak int64 = 1
	for _, count := range counts {
		peak = max(peak, count)
	}

	points := make([]string, len(counts))
	for i, count := range counts {
		x := 100.0
		if len(counts) > 1 {
			x = float64(i) * 100 / float64(len(counts)-1)
		}
		y := 32 - float64(count)*29/float64(peak)
		points[i] = strconv.FormatFloat(x, 'f', 1, 64) + "," + strconv.FormatFloat(y, 'f', 1, 64)
	}

	line = "M" + strings.Join(points, " L")

	return line + " L100,34 L0,34 Z", line
}

// ChartSeries is one line of AdminLTE.lineChart.
type ChartSeries struct {
	Name      string  `json:"name"`
	Data      []int64 `json:"data"`
	ClassName string  `json:"className,omitempty"`
}

// chartConfig is the JSON public/ui/app.js passes to AdminLTE.lineChart.
func chartConfig(label string, height int, labels []string, series ...ChartSeries) string {
	config := map[string]any{"label": label, "height": height, "labels": labels, "series": series}
	// The template tags the last point ("2 Dec · 0"); at zero that tag sits
	// on the x-axis labels and says nothing the stat band does not.
	if len(series) > 0 && len(series[0].Data) > 0 && series[0].Data[len(series[0].Data)-1] == 0 {
		config["marker"] = false
	}
	raw, _ := json.Marshal(config)

	return string(raw)
}

// shortDays turns "2026-11-30" into "30 Nov" for chart labels.
func shortDays(s Series) []string {
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	labels := make([]string, len(s))
	for i, day := range s {
		labels[i] = shortDay(day.Day, months)
	}

	return labels
}

func shortDay(day string, months []string) string {
	parts := strings.Split(day, "-")
	if len(parts) != 3 {
		return day
	}
	month, err := strconv.Atoi(parts[1])
	if err != nil || month < 1 || month > 12 {
		return day
	}

	return strings.TrimLeft(parts[2], "0") + " " + months[month-1]
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
