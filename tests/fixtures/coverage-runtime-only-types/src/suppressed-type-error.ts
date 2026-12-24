export function amount(): number {
  // @ts-expect-error a text is no number
  return "text";
}
