// Nobody else can close a cycle in these values.
interface Fixed {
  readonly fixedParts: readonly Fixed[];
}
function walkFixed(fixed: Fixed): number {
  let count = 1;
  for (const part of fixed.fixedParts) {
    count += walkFixed(part);
  }
  return count;
}
export const root: Fixed = { fixedParts: [{ fixedParts: [] }] };
export function exported(): number {
  return walkFixed(root);
}
export function given(give: (fixed: Fixed) => void): number {
  const fixed: Fixed = { fixedParts: [] };
  give(fixed);
  return walkFixed(fixed);
}

interface Open {
  openParts: Open[];
}
function walkOpen(open: Open): number {
  let count = 1;
  for (const part of open.openParts) {
    count += walkOpen(part);
  }
  return count;
}
export function givenBehindTheWalk(give: (open: Open) => void): number {
  const open: Open = { openParts: [] };
  const count = walkOpen(open);
  give(open);
  return count;
}

// The declaration shows no writable field, although that of its type does.
interface Written {
  writtenParts: readonly Written[];
}
function walkWritten(written: Readonly<Written>): number {
  let count = 1;
  for (const part of written.writtenParts) {
    count += walkWritten(part);
  }
  return count;
}
export const written: Readonly<Written> = { writtenParts: [] };
export function exportedReadonly(): number {
  return walkWritten(written);
}

interface Optional {
  readonly optionalParts?: readonly Optional[];
}
export function orNothing(optional: Optional): number {
  let count = 1;
  for (const part of optional.optionalParts ?? []) {
    count += orNothing(part);
  }
  return count;
}

export function onlyLooked(first: Fixed): number {
  const stack: Fixed[] = [first];
  let count = 0;
  while (stack.length > 0) {
    const top = stack.pop();
    if (top === undefined || stack.includes(top) || stack.some((one: Fixed): boolean => one === top)) {
      return count;
    }
    count++;
    stack.push(...top.fixedParts);
  }
  return count;
}

interface Emptied {
  emptiedNext: Emptied | null;
}
function followEmptied(emptied: Emptied | null): number {
  return emptied === null ? 0 : 1 + followEmptied(emptied.emptiedNext);
}
export function trueNull(): number {
  const first: Emptied = { emptiedNext: null };
  let none = null;
  none = null;
  first.emptiedNext = none;
  return followEmptied(first);
}

export function declaredThis(first: Fixed): number {
  let count = 1;
  const visit = function (this: void, fixed: Fixed): void {
    count++;
    fixed.fixedParts.forEach(visit);
  };
  first.fixedParts.forEach(visit);
  return count;
}

// Nobody else has the list, although its variable stands without a name of a field.
interface Short {
  readonly shortParts: readonly Short[];
}
function walkShort(short: Short): number {
  let count = 1;
  for (const part of short.shortParts) {
    count += walkShort(part);
  }
  return count;
}
export function shorthand(): number {
  const shortParts: Short[] = [];
  shortParts.push({ shortParts: [] });
  const short: Short = { shortParts };
  return walkShort(short);
}
