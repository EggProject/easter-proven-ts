export function f(): string {
  return JSON.stringify({ a: 1 }, (): object => ({ a: 1 }));
}
