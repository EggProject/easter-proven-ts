// A part changes after its object was made, in a form that shows neither the list nor the object.
interface InGrid {
  readonly gridParts: InGrid[];
}
function walkGrid(inGrid: InGrid): number {
  let count = 1;
  for (const part of inGrid.gridParts) {
    count += walkGrid(part);
  }
  return count;
}
export function listInAList(): number {
  const row: InGrid[] = [];
  const grid: InGrid[][] = [row];
  const root: InGrid = { gridParts: row };
  for (const each of grid) {
    each.push(root);
  }
  return walkGrid(root);
}

interface InTag {
  readonly tagParts: InTag[];
}
function addTo(texts: TemplateStringsArray, list: InTag[]): number {
  list.push({ tagParts: list });
  return texts.length;
}
function walkTag(inTag: InTag): number {
  let count = 1;
  for (const part of inTag.tagParts) {
    count += walkTag(part);
  }
  return count;
}
export function listInATag(): number {
  const root: InTag = { tagParts: [{ tagParts: [] }] };
  return addTo`a${root.tagParts}` + walkTag(root);
}

interface Hidden {
  hiddenNext: Hidden | null;
}
function followHidden(hidden: Hidden | null): number {
  return hidden === null ? 0 : 1 + followHidden(hidden.hiddenNext);
}
export function falseNull(): number {
  const first: Hidden = { hiddenNext: null };
  const same = first as unknown as null;
  first.hiddenNext = same;
  return followHidden(first);
}

interface Numbered {
  "0": Numbered | null;
  [key: number]: Numbered | null;
}
function followNumbered(numbered: Numbered | null): number {
  return numbered === null ? 0 : 1 + followNumbered(numbered["0"]);
}
export function numberAsAName(): number {
  const first: Numbered = { "0": null };
  let index = 0;
  first[index] = first;
  return followNumbered(first);
}

interface Defaulted {
  defaultNext: Defaulted | null;
}
function followDefaulted(defaulted: Defaulted | null): number {
  return defaulted === null ? 0 : 1 + followDefaulted(defaulted.defaultNext);
}
export function besideADefault(): number {
  const first: Defaulted = { defaultNext: null };
  [first.defaultNext = null] = [first];
  return followDefaulted(first);
}

interface Stacked {
  readonly stackedParts: Stacked[];
}
export function filledByAFilter(root: Stacked): number {
  const stack: Stacked[] = [root];
  while (stack.length > 0) {
    const top = stack.pop();
    if (top === undefined) {
      return 1;
    }
    stack.filter((_one: Stacked, _index: number, all: Stacked[]): boolean => {
      all.push({ stackedParts: [] });
      return true;
    });
  }
  return 0;
}

export function twoNamesOfAList(box: { readonly names: string[] }): number {
  const stack = box.names;
  while (stack.length > 0) {
    const name = stack.pop();
    if (name === undefined) {
      return 1;
    }
    box.names.push(name);
  }
  return 0;
}
