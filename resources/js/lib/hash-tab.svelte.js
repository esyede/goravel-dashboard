// Keeps a tab selection in the URL hash (#security) so tabs are linkable and
// survive a reload. Call during component init.
export function hashTab(tabs, fallback = tabs[0]) {
	const tab = $state({ value: fallback });

	$effect(() => {
		const fromHash = window.location.hash.slice(1);
		if (tabs.includes(fromHash)) {
			tab.value = fromHash;
		}
	});

	return {
		get value() {
			return tab.value;
		},
		set value(next) {
			tab.value = next;
			// Keep Inertia's history state; only the fragment changes.
			window.history.replaceState(window.history.state, "", `#${next}`);
		},
	};
}
