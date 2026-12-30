export function runFillOfFunctionsCorrect(tasks: readonly (() => void)[]): number {
  const waiting: (() => void)[] = [];
  const known: Map<string, () => void> = new Map();
  for (const task of tasks) {
    waiting.push(task);
    known.set("a", task);
  }
  let count = 0;
  while (waiting.length > 0) {
    waiting.pop();
    count = known.size;
  }
  return count;
}
