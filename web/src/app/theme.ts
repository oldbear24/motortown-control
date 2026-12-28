export type Theme = "system" | "light" | "dark";
const key = "fleet.theme";

export function currentTheme(): Theme {
  const t = localStorage.getItem(key);
  return t === "light" || t === "dark" ? t : "system";
}

export function applyTheme(theme: Theme = currentTheme()): void {
  localStorage.setItem(key, theme);
  const dark = theme === "dark" || (theme === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  window.dispatchEvent(new Event("themechange"));
}
window.matchMedia?.("(prefers-color-scheme: dark)").addEventListener("change", () => applyTheme());
