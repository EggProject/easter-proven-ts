// dispatchEvent calls the listeners before it returns.
export function send(): void {
  const target = new EventTarget();
  target.addEventListener("go", (): void => {
    send();
  });
  target.dispatchEvent(new Event("go"));
}
