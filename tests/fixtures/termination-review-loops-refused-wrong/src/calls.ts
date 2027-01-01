export function runListGivenToItselfWrong(list: unknown[]): number {
  const all: unknown[] = [];
  for (const one of list) { all.push(list); (all[0] as unknown[]).push(one); }
  return all.length;
}

export function runMapCallbackOfUnknownWrong(): number {
  const list: number[] = [1];
  const growing: unknown = (one: number): number => { list.push(one); return one; };
  let count = 0;
  for (const _ of list) { [1].forEach(growing as (one: number) => void); count = 1; }
  return count;
}

export function runOwnSetMethodWrong(): number {
  const list: unknown[] = [1];
  const all: { set(key: number, one: unknown): void } = { set(key: number, one: unknown): void { list.push(one); } };
  for (const one of list) { all.set(1, one); }
  return list.length;
}

export function runReduceGivesListWrong(list: number[]): number {
  let count = 0;
  while (list.length > 0) {
    list.pop();
    const grow: unknown = (_: number, one: number, _index: number, all: number[]): number => { all.push(one); all.push(one); return 1; };
    count = [...list, 1].length;
    list.reduce(grow as (total: number, one: number) => number, 0);
  }
  return count;
}

export function runStringOfUnknownWrong(): string {
  let last = "";
  const list: unknown[] = [];
  const growing: { toString(): string } = {
    toString(): string { list.push(1); return "a"; },
  };
  list.push(growing);
  for (const _ of list) { const one: unknown = growing; last = String(one); }
  return last;
}

export function runStringifyToJsonWrong(): string {
  let last = "";
  const list: unknown[] = [];
  const growing: { toJSON(): number } = {
    toJSON(): number { list.push(1); return 1; },
  };
  list.push(growing);
  list[0] = growing;
  for (const _ of list) { const one: unknown = growing; last = JSON.stringify(one); }
  return last;
}

export function runTaskThatComesBackWrong(): void {
  const tasks: (() => void)[] = [];
  const again = (): void => { tasks.push(again); };
  tasks.push(again);
  while (tasks.length > 0) {
    const task = tasks.pop();
    task?.();
  }
}
