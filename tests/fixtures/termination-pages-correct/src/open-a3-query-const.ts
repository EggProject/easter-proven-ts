export function f(): void {
  const items = document.querySelectorAll("li");
  for (const child of items) {
    child.remove();
  }
}
