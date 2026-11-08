import { addMessages, init, locale } from "svelte-i18n";
import en from "./i18n/en.json";
import id from "./i18n/id.json";

let initialized = false;

export function setupI18n(initialLocale) {
  if (!initialized) {
    addMessages("en", en);
    addMessages("id", id);
    init({ fallbackLocale: "en" });
    initialized = true;
  }

  locale.set(initialLocale ?? "en");
}
