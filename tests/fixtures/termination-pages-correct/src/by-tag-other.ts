export function f(list: Element): void {
  for (const title of document.getElementsByTagName("h2")) {
    const item = document.createElement("li");
    item.textContent = title.textContent;
    list.append(item);
  }
}
