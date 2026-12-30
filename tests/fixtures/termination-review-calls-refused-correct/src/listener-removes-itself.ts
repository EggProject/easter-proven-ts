export function once(): void {
  const target = new EventTarget();
  const run = (): void => {
    target.removeEventListener("go", run);
  };
  target.addEventListener("go", run);
}
