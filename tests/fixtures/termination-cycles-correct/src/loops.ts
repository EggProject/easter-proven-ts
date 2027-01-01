// Loops that walk along the parts of a value.

export interface Link {
  readonly value: number;
  readonly next: Link | undefined;
}

export function sumOf(first: Link): number {
  let current: Link | undefined = first;
  let total = 0;
  while (current !== undefined) {
    total = total + current.value;
    current = current.next;
  }
  return total;
}

export function lastOf(first: Link): number {
  let last = 0;
  for (let current: Link | undefined = first; current !== undefined; current = current.next) {
    last = current.value;
  }
  return last;
}

export interface Folder {
  readonly folders: readonly Folder[];
}

// A list gives away an element in every round, and gets only parts of it.
export function countWithStack(folder: Folder): number {
  const waiting: Folder[] = [folder];
  let total = 0;
  while (waiting.length > 0) {
    const current = waiting.pop();
    if (current === undefined) {
      return total;
    }
    total = total + 1;
    for (const inner of current.folders) {
      waiting.push(inner);
    }
  }
  return total;
}

export function countWithQueue(folder: Folder): number {
  const waiting: Folder[] = [folder];
  let total = 0;
  while (waiting.length > 0) {
    const current = waiting.shift();
    if (current !== undefined) {
      total = total + 1;
      waiting.push(...current.folders);
    }
  }
  return total;
}

// Every part goes into the list twice, so the walk has more rounds than the value has objects.
export function countTwice(folder: Folder): number {
  const waiting: Folder[] = [folder];
  let total = 0;
  while (waiting.length > 0) {
    const current = waiting.pop();
    if (current === undefined) {
      return total;
    }
    total = total + 1;
    for (const inner of current.folders) {
      waiting.push(inner);
      waiting.push(inner);
    }
  }
  return total;
}

// Another program can give one list twice. The push then closes a cycle behind the check, and the count of the rounds stops the walk.
export interface Notes {
  readonly noted: Folder[];
}

export function noteWithStack(folder: Folder, notes: Notes): number {
  const waiting: Folder[] = [folder];
  while (waiting.length > 0) {
    const current = waiting.pop();
    if (current !== undefined) {
      notes.noted.push(current);
      waiting.push(...current.folders);
    }
  }
  return notes.noted.length;
}
