export function start(button: HTMLButtonElement): void {
  button.addEventListener("click", (): void => {
    const next = document.documentElement.dataset["theme"] === "dark" ? "light" : "dark";
    document.documentElement.dataset["theme"] = next;
    localStorage.setItem("theme", next);
  });
}
