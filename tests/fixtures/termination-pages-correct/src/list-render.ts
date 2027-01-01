interface Item {
  readonly name: string;
  readonly isDone: boolean;
}
export function render(list: Element, items: readonly Item[]): void {
  list.innerHTML = "";
  items.forEach((item: Item): void => {
    const line = document.createElement("li");
    line.textContent = item.name;
    if (item.isDone) {
      line.classList.add("done");
    }
    list.appendChild(line);
  });
}
