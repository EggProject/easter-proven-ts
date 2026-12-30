export function start(all: NodeListOf<HTMLElement>): void {
  for (const head of all) {
    head.addEventListener("click", (): void => {
      const body = head.nextElementSibling;
      if (body instanceof HTMLElement) {
        body.hidden = !body.hidden;
        head.setAttribute("aria-expanded", String(!body.hidden));
      }
    });
  }
}
