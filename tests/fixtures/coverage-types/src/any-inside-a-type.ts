export function listWrong(values: any[]): number[] {
  return values;
}
export function mapWrong(prices: Map<string, any>): Map<string, number> {
  return prices;
}
export function fieldWrong(item: { price: any }): { price: number } {
  return item;
}
export function bodyWrong(response: Response): Promise<number> {
  return response.json();
}
export function resultWrong(read: () => any): () => number {
  return read;
}
function isNumberList(values: readonly unknown[]): values is number[] {
  return values.every((value: unknown): boolean => typeof value === "number");
}
export function tested(values: any[]): readonly number[] {
  return isNumberList(values) ? values : [];
}
export function unknownList(values: any[]): unknown[] {
  return values;
}
export function empty(): Map<string, number> {
  return new Map();
}
