export function f(): void {
  window.addEventListener("hashchange", (): void => {
    document.title = location.hash;
  });
  location.hash = "a";
}
