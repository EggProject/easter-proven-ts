export function start(menu: HTMLElement): void {
  document.addEventListener("keydown", (event: KeyboardEvent): void => {
    if (event.key === "Escape") {
      menu.hidden = true;
    }
  });
}
