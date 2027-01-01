export function start(main: HTMLInputElement, list: Element): void {
  main.addEventListener("change", (): void => {
    for (const box of list.querySelectorAll<HTMLInputElement>("input[type=checkbox]")) {
      box.checked = main.checked;
    }
  });
}
