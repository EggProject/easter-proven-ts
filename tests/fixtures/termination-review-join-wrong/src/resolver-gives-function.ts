// The function that the promise is resolved with calls the function that waits for it.
type Walk = () => Promise<number>;
let depth = 0;
async function outer(): Promise<number> {
  const { promise, resolve } = Promise.withResolvers<{ readonly walk: Walk }>();
  resolve({ walk: outer });
  const held = await promise;
  depth = depth + 1;
  return await held.walk();
}
export function start(): Promise<number> { return outer(); }
