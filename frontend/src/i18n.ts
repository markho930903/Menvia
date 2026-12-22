export type Language = {
  Locale: string;
  Choice: string;
  Messages: Record<string, string> | null;
};
export const languages = {
  "zh-Hans": "简体中文",
  "zh-Hant": "繁體中文",
  en: "English",
  ja: "日本語",
  ko: "한국어",
  fr: "Français",
  de: "Deutsch",
  es: "Español",
};
export let language: Language = {
  Locale: "zh-Hans",
  Choice: "",
  Messages: null,
};
export function setLanguage(value: Language) {
  language = value;
  document.documentElement.lang = value.Locale;
  window.dispatchEvent(new Event("language-updated"));
}
export function tr(key: string, ...values: (string | number)[]) {
  const messages = language.Messages;
  const text = messages && Object.hasOwn(messages, key) ? messages[key] : key;
  return values.length
    ? text.replace(/\{(\d+)\}/g, (_, i) => String(values[+i]))
    : text;
}
export function message(e: unknown) {
  const key = String(e instanceof Error ? e.message : e).replace(
    /^Error: /,
    "",
  );
  return tr(key);
}
