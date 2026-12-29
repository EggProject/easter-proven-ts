// Another program has the value, or a part of it, before the walk begins, and its type lets that
// program close a cycle. No check stands in front of such a walk.
interface Local {
  localParts: Local[];
}
function walkLocal(local: Local): number {
  let count = 1;
  for (const part of local.localParts) {
    count += walkLocal(part);
  }
  return count;
}
export function givenLocal(give: (local: Local) => void): number {
  const local: Local = { localParts: [] };
  give(local);
  return walkLocal(local);
}

interface Inner {
  innerParts: Inner[];
}
function walkInner(inner: Inner): number {
  let count = 1;
  for (const part of inner.innerParts) {
    count += walkInner(part);
  }
  return count;
}
export function givenPart(give: (inner: Inner) => void): number {
  const part: Inner = { innerParts: [] };
  const whole: Inner = { innerParts: [part] };
  give(part);
  return walkInner(whole);
}

interface Tagged {
  taggedParts: Tagged[];
}
function walkTagged(tagged: Tagged): number {
  let count = 1;
  for (const part of tagged.taggedParts) {
    count += walkTagged(part);
  }
  return count;
}
export function givenToATag(give: (texts: TemplateStringsArray, tagged: Tagged) => void): number {
  const tagged: Tagged = { taggedParts: [] };
  give`a${tagged}`;
  return walkTagged(tagged);
}

interface Held {
  heldParts: Held[];
}
function walkHeld(held: Held): number {
  let count = 1;
  for (const part of held.heldParts) {
    count += walkHeld(part);
  }
  return count;
}
export const holder: { readonly held: Held } = { held: { heldParts: [] } };
export function exportedInABox(): number {
  return walkHeld(holder.held);
}

interface Chosen {
  chosenParts: Chosen[];
}
function walkChosen(chosen: Chosen): number {
  let count = 1;
  for (const part of chosen.chosenParts) {
    count += walkChosen(part);
  }
  return count;
}
export const chosen: Chosen | undefined = Math.random() > -1 ? { chosenParts: [] } : undefined;
export function exportedOrUndefined(): number {
  return chosen === undefined ? 0 : walkChosen(chosen);
}

interface Later {
  laterParts: Later[];
}
function walkLater(later: Later): number {
  let count = 1;
  for (const part of later.laterParts) {
    count += walkLater(part);
  }
  return count;
}
export function afterTheCall(later: Later): () => number {
  return (): number => walkLater(later);
}

interface Gathered {
  gatheredParts: Gathered[];
}
function gather(gathered: Gathered, found: Gathered[]): number {
  let count = 0;
  found.push({ gatheredParts: [] });
  for (const part of gathered.gatheredParts) {
    count += gather(part, found);
  }
  return count;
}
export function listGivenAway(gathered: Gathered, give: (found: Gathered[]) => void): number {
  const found: Gathered[] = [];
  give(found);
  return gather(gathered, found);
}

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
export function shorthandGivenAway(give: (list: Short[], short: Short) => void): number {
  const shortParts: Short[] = [];
  const short: Short = { shortParts };
  give(shortParts, short);
  return walkShort(short);
}
