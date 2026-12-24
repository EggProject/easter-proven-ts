enum Size {
  Small = "small",
  Large = "large",
}
export function label(size: Size): string {
  return size === Size.Small || size === Size.Large ? "known" : "impossible";
}
