export function f(): void {
  for (let index = 0; index < localStorage.length; index += 1) {
    localStorage.setItem("new" + String(index), "1");
  }
}
