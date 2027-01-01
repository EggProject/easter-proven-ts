export function start(dialog: HTMLDialogElement): void {
  dialog.addEventListener("click", (event: MouseEvent): void => {
    if (event.target === dialog) {
      dialog.close();
    }
  });
  dialog.addEventListener("close", (): void => {
    console.log(dialog.returnValue);
  });
}
