export function start(box: HTMLElement): void {
  setInterval((): void => {
    box.textContent = new Date().toLocaleTimeString();
  }, 1000);
}
