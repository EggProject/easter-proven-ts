// Adding and removing a listener calls none.
export function listen(): void {
  const target = new EventTarget();
  target.addEventListener("go", (): void => {
    listen();
  });
}
