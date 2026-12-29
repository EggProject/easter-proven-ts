export function f(list: readonly number[], counter: { count: number }): void {
  if (list.length === 0) { return; }
  for (let i = 0; i < 100 / list.length; i++) { counter.count = i; }
}
export default { f };
