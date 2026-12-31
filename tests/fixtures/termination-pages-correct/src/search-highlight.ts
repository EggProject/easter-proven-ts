export function search(input: HTMLInputElement, items: NodeListOf<HTMLElement>): void {
  input.addEventListener("input", (): void => {
    const text = input.value.toLowerCase();
    let found = 0;
    for (const item of items) {
      const isFound = item.textContent.toLowerCase().includes(text);
      item.style.display = isFound ? "" : "none";
      if (isFound) {
        found += 1;
      }
    }
    document.title = String(found);
  });
}
