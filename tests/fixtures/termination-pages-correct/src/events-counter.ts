export function start(button: HTMLButtonElement, output: HTMLOutputElement): void {
  let count = 0;
  button.addEventListener("click", (): void => {
    count += 1;
    output.value = String(count);
  });
}
