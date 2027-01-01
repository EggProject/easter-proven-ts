export function f(all: NodeListOf<HTMLDetailsElement>): void {
  for (const one of all) {
    one.addEventListener("toggle", (): void => {
      for (const other of all) {
        if (other !== one) {
          other.open = false;
        }
      }
    });
  }
}
