// The resolving function reads then of its argument, a getter that calls the function again.
function again(): number {
  const { resolve } = Promise.withResolvers<number>();
  const held = { get then(): number { return again(); } };
  resolve(held as unknown as number);
  return 1;
}
export function start(): number { return again(); }
