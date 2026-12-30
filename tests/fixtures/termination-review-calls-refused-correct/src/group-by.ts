export function run(list: number[]): void { const copy: number[] = Map.groupBy(list, (one: number): number => one).get(1) ?? []; for (const one of list) { copy.push(one); } }
