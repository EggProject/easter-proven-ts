export function deepWrong(raw: any): number {
  return raw.deep;
}
export function storedWrong(raw: any, item: { price: number }): void {
  item.price = raw.deep;
}
export function textWrong(text: string): number {
  return JSON.parse(text).deep;
}
export function unionWrong(raw: any[] | undefined): number[] | undefined {
  return raw;
}
export function statedWrong(raw: any[]): Promise<number[]> {
  return Promise.resolve<number[]>(raw);
}
export function deep(raw: any): number {
  const part = raw.deep;
  return typeof part === "number" ? part : 1;
}
