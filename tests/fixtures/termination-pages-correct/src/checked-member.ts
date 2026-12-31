export function f(all: NodeListOf<HTMLInputElement>, main: HTMLInputElement): void {
  main.addEventListener("change", (): void => {
    for (const one of all) {
      one.checked = main.checked;
    }
  });
}
