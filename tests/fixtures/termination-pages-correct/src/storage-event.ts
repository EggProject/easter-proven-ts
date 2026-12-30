export function f(): void {
  window.addEventListener("storage", (event: StorageEvent): void => {
    localStorage.setItem("seen", event.key ?? "");
  });
}
