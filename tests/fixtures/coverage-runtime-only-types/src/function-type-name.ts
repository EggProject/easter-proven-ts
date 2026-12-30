export function described(value: Function): string {
  return typeof value === "function" ? "function" : "impossible";
}
