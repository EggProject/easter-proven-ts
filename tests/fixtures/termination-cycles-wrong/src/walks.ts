// Walks that are not proven to end, whatever value they get: the program changes a part of an object that was already made, or a step does not go to a part. The message stands at the recursion or at the loop.

interface Linked { linked: Linked | undefined }
function walkLinked(one: Linked | undefined): number { return one === undefined ? 0 : walkLinked(one.linked); } // CP200
export function writesAField(): number {
  const one: Linked = { linked: undefined };
  one.linked = one;
  return walkLinked(one);
}

interface Grown { grown: Grown[] }
function countGrown(one: Grown): number { return one.grown.map(countGrown).length; } // CP200
export function growsThroughAnotherName(): number {
  const one: Grown = { grown: [] };
  const other = one.grown;
  other.push(one);
  return countGrown(one);
}

interface Indexed { indexed: Indexed[] }
function countIndexed(one: Indexed): number { return one.indexed.map(countIndexed).length; } // CP200
export function writesAnElement(): number {
  const one: Indexed = { indexed: [] };
  one.indexed[0] = one;
  return countIndexed(one);
}

interface Pattern { pattern: Pattern | undefined }
function walkPattern(one: Pattern | undefined): number { return one === undefined ? 0 : walkPattern(one.pattern); } // CP200
export function writesByAPattern(): number {
  const one: Pattern = { pattern: undefined };
  [one.pattern] = [one];
  return walkPattern(one);
}

const got = { get read(): Read { return got; } };
interface Read { readonly read: Read }
function walkRead(one: Read): number { return walkRead(one.read); } // CP200: the part has code of its own
export function readsAGetter(): number { return walkRead(got); }

interface During { readonly during: During[] }
function growDuring(one: During): number {
  let total = 1;
  for (const each of one.during) { // CP200
    each.during.push({ during: [] });
    total = total + growDuring(each); // CP200: every step makes new parts
  }
  return total;
}
export function growsDuringTheWalk(): number { return growDuring({ during: [{ during: [] }] }); }

interface Wrapped { readonly wrapped: readonly Wrapped[] }
function countWrapped(one: Wrapped): number {
  return one.wrapped.map((each: Wrapped): number => countWrapped({ wrapped: [each] })).length; // CP200: a new object is no part
}
export function wrapsEveryPart(): number { return countWrapped({ wrapped: [{ wrapped: [] }] }); }

interface Stacked { readonly stacked: readonly Stacked[] }
export function putsBack(one: Stacked): number {
  const waiting: Stacked[] = [one];
  let total = 0;
  while (waiting.length > 0) { // CP200: the element goes back into the list
    const current = waiting.pop();
    if (current === undefined) { return total; }
    total = 1;
    waiting.push(current);
  }
  return total;
}

export function takesFromAVariable(one: Stacked): number {
  const waiting: Stacked[] = [one];
  let total = 0;
  while (waiting.length > 0) { // CP200: the variable has another value when its parts go into the list
    var current = waiting.pop();
    if (current === undefined) { return total; }
    total = 1;
    current = { stacked: [one] };
    waiting.push(...current.stacked);
  }
  return total;
}

export function makesTheListLonger(one: Stacked): number {
  const waiting: (Stacked | undefined)[] = [one];
  let total = 0;
  while (waiting.length > 0) { // CP200: an empty place is an element too
    const current = waiting.pop();
    total = current === undefined ? 0 : 1;
    waiting.length = 5;
  }
  return total;
}

interface Next { readonly next: Next | undefined }
export function keepsAnEarlierRound(first: Next, keeps: boolean): number {
  let current: Next | undefined = first;
  let total = 0;
  while (current !== undefined) { // CP200: a variable of var has its value from the round before
    if (keeps) { var kept: Next = current; }
    total = 1;
    current = kept!.next;
  }
  return total;
}

export function skipsTheStep(first: Next, skips: boolean): number {
  let current: Next | undefined = first;
  let total = 0;
  while (current !== undefined) { // CP200: a round can leave the variable as it is
    total = 1;
    if (skips) { continue; }
    current = current.next;
  }
  return total;
}

export async function walksWithoutAStack(one: Next | undefined): Promise<number> {
  if (one === undefined) { return 0; }
  await Promise.resolve();
  return walksWithoutAStack(one.next); // CP200: other programs can change the value between the calls, and no stack gets full
}
