export function start(dialog: HTMLDialogElement, button: HTMLButtonElement): void {
  button.addEventListener("click", (): void => {
    dialog.showModal();
  });
  dialog.querySelector("button")?.addEventListener("click", (): void => {
    dialog.close();
  });
}
