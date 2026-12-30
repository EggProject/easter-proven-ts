export function show(input: HTMLInputElement, list: Element): void {
  input.addEventListener("change", (): void => {
    list.replaceChildren();
    for (const file of input.files ?? []) {
      const item = document.createElement("li");
      item.textContent = file.name;
      list.append(item);
    }
  });
}
