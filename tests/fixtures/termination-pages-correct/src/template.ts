export function render(
  template: HTMLTemplateElement,
  list: Element,
  names: readonly string[],
): void {
  for (const name of names) {
    const made = document.importNode(template.content, true);
    const title = made.querySelector("h2");
    if (title !== null) {
      title.textContent = name;
    }
    list.append(made);
  }
}
