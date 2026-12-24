export function described(value: object): string {
  return typeof value === "object" ? "object" : "impossible";
}
