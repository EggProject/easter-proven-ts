export function label(name: Uppercase<"tea"> | Lowercase<"MILK"> | Capitalize<"bread"> | Uncapitalize<"Salt">): string {
  return name === "TEA" || name === "milk" || name === "Bread" || name === "salt" ? "known" : "impossible";
}
