export function f(): void {
  for (const child of document.querySelectorAll<HTMLElement>("li")) {
    child.hidden = true;
    child.addEventListener("click", (): void => {
      child.remove();
    });
  }
}
