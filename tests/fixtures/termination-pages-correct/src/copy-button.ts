export function start(button: HTMLButtonElement, input: HTMLInputElement): void {
  button.addEventListener("click", (): void => {
    input.select();
    navigator.clipboard
      .writeText(input.value)
      .then((): void => {
        button.textContent = "copied";
      })
      .catch((caught: unknown): void => {
        console.error(caught);
      });
  });
}
