interface Item {
  readonly name: string;
  readonly children: readonly Item[];
}
export function render(item: Item): HTMLElement {
  const line = document.createElement("li");
  line.textContent = item.name;
  for (const child of item.children) {
    line.append(render(child));
  }
  return line;
}
