export function start(): void {
  window.addEventListener("storage", (event: StorageEvent): void => {
    if (event.key === "theme") {
      document.documentElement.dataset["theme"] = event.newValue ?? "light";
    }
  });
}
