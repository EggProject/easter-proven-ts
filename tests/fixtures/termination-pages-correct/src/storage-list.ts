export function save(names: readonly string[]): void {
  localStorage.setItem("names", JSON.stringify(names));
  sessionStorage.setItem("count", String(names.length));
}
