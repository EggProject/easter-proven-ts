export function once(button: HTMLElement): void {
  const run = (): void => {
    button.removeEventListener("click", run);
    button.textContent = "done";
  };
  button.addEventListener("click", run);
}
