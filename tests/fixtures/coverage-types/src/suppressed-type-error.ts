export function amount(): number {
  // @ts-ignore
  return 1;
}
export function amountWrong(): number {
  // @ts-expect-error a text is no number
  return "text";
}
