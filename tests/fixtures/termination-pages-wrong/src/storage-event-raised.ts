export function f(): void {
  window.addEventListener("storage", (): void => {
    window.dispatchEvent(new StorageEvent("storage"));
  });
  window.dispatchEvent(new StorageEvent("storage"));
}
