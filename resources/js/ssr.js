import { createInertiaApp } from "@inertiajs/svelte";
import createServer from "@inertiajs/svelte/server";
import { render } from "svelte/server";
import { resolveLayout } from "@/lib/layouts";
import { setupI18n } from "@/lib/i18n";

createServer((page) =>
  createInertiaApp({
    page,
    resolve: (name) => {
      const pages = import.meta.glob("./pages/**/*.svelte", {
        eager: true,
      });
      return pages[`./pages/${name}.svelte`];
    },
    layout: (name) => resolveLayout(name),
    setup({ App, props }) {
      setupI18n(props.initialPage.props.locale);

      return render(App, { props });
    },
  })
);
