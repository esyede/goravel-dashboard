import { page, router } from "@inertiajs/svelte";

// Every page renders plain <a href> links (incl. <Button href>). Without this,
// each click is a full page reload. Route same-origin links through Inertia
// instead, and leave the browser alone for anything that is not a page visit:
// downloads, new tabs, modifier clicks, in-page anchors, external URLs, and
// links that opt out with data-native.
export function interceptLinks() {
	document.addEventListener("click", (event) => {
		if (
			event.defaultPrevented ||
			event.button !== 0 ||
			event.metaKey ||
			event.ctrlKey ||
			event.shiftKey ||
			event.altKey
		) {
			return;
		}

		const anchor = event.target instanceof Element ? event.target.closest("a[href]") : null;
		if (!anchor || anchor.hasAttribute("download") || anchor.hasAttribute("data-native")) {
			return;
		}
		if (anchor.target && anchor.target !== "_self") {
			return;
		}

		const url = new URL(anchor.href, window.location.href);
		if (url.origin !== window.location.origin) {
			return;
		}
		if (url.hash && url.pathname === window.location.pathname && url.search === window.location.search) {
			return;
		}
		// Pages already moved to the server-rendered UI load as full pages.
		if (isMigrated(url.pathname)) {
			return;
		}

		event.preventDefault();
		router.visit(url.pathname + url.search + url.hash);
	});
}

// isMigrated: the path is served by the server-rendered UI (page.props.
// migratedPaths, "*" = one segment, sub-paths included) — load it fully.
function isMigrated(path) {
	const segments = path.split("/");
	return (page.props?.migratedPaths ?? []).some((pattern) => {
		const want = pattern.split("/");
		return segments.length >= want.length && want.every((part, i) => part === "*" || part === segments[i]);
	});
}

// isActive reports whether a nav item matches the current Inertia URL:
// exact items match only their own path, the rest also match sub-paths.
export function isActive(currentUrl, href, exact = false) {
	const path = (currentUrl || "").split(/[?#]/)[0].replace(/\/+$/, "") || "/";
	const target = href.replace(/\/+$/, "") || "/";

	return exact ? path === target : path === target || path.startsWith(`${target}/`);
}
