interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
const kinds = { run: (): void => {} };
const others = { run: (): void => {} };
const hidden: { readonly name: string } = (): void => {
  shared.count += 4;
};
function put(key: string): void {
  (others as any)[key] = hidden;
}
put("run");
function change(counted: Counted): number {
  const before = counted.count;
  kinds.run();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
