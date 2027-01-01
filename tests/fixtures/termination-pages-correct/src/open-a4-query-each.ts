export function f(): void {
  document.querySelectorAll("li").forEach((child: Element): void => {
    child.remove();
  });
}
