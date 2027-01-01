export function render(list: Element, names: readonly string[]): void {
  const fragment = document.createDocumentFragment();
  for (const name of names) {
    const line = document.createElement("li");
    line.append(name);
    fragment.append(line);
  }
  list.replaceChildren(fragment);
}
