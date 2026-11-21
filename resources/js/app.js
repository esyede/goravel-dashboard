import { hydrate, mount } from "svelte";
import { createInertiaApp } from "@inertiajs/svelte";
import { resolveLayout } from "@/lib/layouts";
import { setupI18n } from "@/lib/i18n";
import { interceptLinks } from "@/lib/navigation";
import "../css/app.css";

// Pages load on demand: each one becomes its own chunk instead of one bundle.
const pages = import.meta.glob("./pages/**/*.svelte");

createInertiaApp({
  resolve: async (name) => {
    const page = pages[`./pages/${name}.svelte`];
    if (!page) {
      throw new Error(`Unknown page: ${name}`);
    }

    return page();
  },
  layout: (name) => resolveLayout(name),
  progress: { color: "var(--color-primary)", delay: 150 },
  setup({ el, App, props }) {
    document.getElementById("app-splash")?.remove();
    setupI18n(props.initialPage.props.locale);
    interceptLinks();

    if (props.serverRendered) {
      hydrate(App, { target: el, props });
    } else {
      mount(App, { target: el, props });
    }
  },
});
