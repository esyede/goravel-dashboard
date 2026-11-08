import { hydrate, mount } from "svelte";
import { createInertiaApp } from "@inertiajs/svelte";
import { resolveLayout } from "@/lib/layouts";
import { setupI18n } from "@/lib/i18n";
import "../css/app.css";

createInertiaApp({
  resolve: async (name) => {
    const pages = import.meta.glob("./pages/**/*.svelte", { eager: true });

    return pages[`./pages/${name}.svelte`];
  },
  layout: (name) => resolveLayout(name),
  setup({ el, App, props }) {
    setupI18n(props.initialPage.props.locale);

    if (props.serverRendered) {
      hydrate(App, { target: el, props });
    } else {
      mount(App, { target: el, props });
    }
  },
});
