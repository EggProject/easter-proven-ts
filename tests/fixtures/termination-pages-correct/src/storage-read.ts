export function read(): string {
  return localStorage.getItem("theme") ?? "light";
}
