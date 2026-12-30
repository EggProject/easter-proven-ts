export function start(tabs: HTMLElement): void {
  tabs.addEventListener("keydown", (event: KeyboardEvent): void => {
    const next = document.activeElement?.nextElementSibling;
    if (event.key === "ArrowRight" && next instanceof HTMLElement) {
      next.focus();
    }
  });
}
