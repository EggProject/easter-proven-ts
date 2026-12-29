// The program gives one of its own lists another operation, under a name or a type that hides it.

interface Own {
  pop: () => number | undefined;
  extra: number;
}

function change(target: Own): void {
  target.pop = (): number | undefined => 1;
}

export function hiddenByType(): void {
  const queue: number[] = [1];
  change(queue as unknown as Own);
  while (queue.length > 0) {
    queue.pop();
  }
}

const shared: number[] = [1, 2];

function put(target: Record<string, unknown>, key: string, value: unknown): void {
  target[key] = value;
}

export function hiddenByRecord(name: string): void {
  put(shared as unknown as Record<string, unknown>, name, (): number => 1);
}

export function emptied(): void {
  while (shared.length > 0) {
    shared.pop();
  }
}
