export function f(): void {
  const items = document.querySelectorAll("li");
  for (let index = 0; index < items.length; index += 1) {
    items[index]?.remove();
  }
}
