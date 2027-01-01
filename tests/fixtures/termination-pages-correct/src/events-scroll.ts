export function start(bar: HTMLElement): void {
  window.addEventListener(
    "scroll",
    (): void => {
      bar.style.width = `${String(window.scrollY)}px`;
    },
    { passive: true },
  );
}
