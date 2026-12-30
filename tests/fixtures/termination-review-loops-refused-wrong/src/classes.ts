const listErrorMessageConvertedWrong: number[] = [1];
class PriceErrorErrorMessageConvertedWrong extends Error {
  public constructor(message: unknown) {
    super(message as string, { cause: 1 });
  }
}
export function runErrorMessageConvertedWrong(): number {
  let count = 0;
  for (const _ of listErrorMessageConvertedWrong) {
    new PriceErrorErrorMessageConvertedWrong({ toString(): string { listErrorMessageConvertedWrong.push(1); return "a"; } });
    count = 1;
  }
  return count;
}
