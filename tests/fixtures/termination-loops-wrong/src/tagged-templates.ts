// A tagged template calls its tag with a list of texts and the values, so a tag can add to a list like every other call.

export function theTagAdds(): void {
  const queue: unknown[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue.push`text${1}`;
  }
}

export function theTagAddsAtTheFront(): void {
  const queue: unknown[] = [1];
  while (queue.length > 0) {
    queue.shift();
    queue.unshift`text`;
  }
}

export function theTagIsRead(): number {
  const list: unknown[] = [1];
  let count = 0;
  for (const value of list) {
    count = list.push`${value}`;
  }
  return count;
}
