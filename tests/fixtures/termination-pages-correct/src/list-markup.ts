export function render(list: Element, names: readonly string[]): void {
  list.innerHTML = names.map((name: string): string => `<li>${name}</li>`).join("");
}
