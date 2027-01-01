export function start(list: HTMLElement): void {
  list.addEventListener("click", (event: MouseEvent): void => {
    const target = event.target;
    if (target instanceof HTMLElement) {
      target.closest("li")?.classList.toggle("done");
    }
  });
}
