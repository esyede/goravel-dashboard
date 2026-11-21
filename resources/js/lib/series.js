// Helpers over [{ day, count }] daily series.

export const total = (series) => series.reduce((sum, d) => sum + d.count, 0);

// Sum of the `n` days ending `offset` days before the last bucket.
export function window(series, n, offset = 0) {
	return total(series.slice(Math.max(0, series.length - n - offset), series.length - offset));
}

export const peak = (series) => series.reduce((best, d) => (d.count > (best?.count ?? -1) ? d : best), null);

// Week-over-week change as a TrendBadge config, or null when both weeks are empty.
export function weekTrend(series) {
	const current = window(series, 7);
	const previous = window(series, 7, 7);
	if (!current && !previous) {
		return null;
	}
	if (!previous) {
		return { tone: "success", direction: "up", text: `+${current}` };
	}
	const pct = Math.round(((current - previous) * 100) / previous);
	return {
		tone: pct > 0 ? "success" : pct < 0 ? "warning" : "neutral",
		direction: pct > 0 ? "up" : pct < 0 ? "down" : "flat",
		text: `${pct > 0 ? "+" : ""}${pct}%`,
	};
}
