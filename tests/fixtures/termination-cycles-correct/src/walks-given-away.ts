// Another program gets each walk in another way, so each one looks for a cycle first.
import * as inner from "./walks-elsewhere";

interface Tree { readonly children: readonly Tree[] }

function byName(tree: Tree): number { return tree.children.map(byName).length; }
export { byName };

function renamed(tree: Tree): number { return tree.children.map(renamed).length; }
export { renamed as other };

const constant = (tree: Tree): number => tree.children.map(constant).length;
export { constant };

function inAnObject(tree: Tree): number { return tree.children.map(inAnObject).length; }
export const tools = { inAnObject };

function underAKey(tree: Tree): number { return tree.children.map(underAKey).length; }
export const named = { walk: underAKey };

function inAList(tree: Tree): number { return tree.children.map(inAList).length; }
export const all = [inAList];

function asDefault(tree: Tree): number { return tree.children.map(asDefault).length; }
export default asDefault;

export * from "./walks-elsewhere";
export { ofAnotherFile as throughAnotherFile } from "./walks-elsewhere";
export const given = { inner };

// Nobody else can add to these lists: the types of what is exported only read.
interface Part { readonly parts: readonly Part[] }
export const parts: readonly Part[] = [{ parts: [] }];
export const whole: Part = { parts };
function countParts(part: Part): number { return part.parts.map(countParts).length; }
export function walksParts(): number { return countParts(whole); }

interface Own { readonly owns: readonly Own[] }
const owns: Own[] = [{ owns: [] }];
const own: Own = { owns };
function countOwn(one: Own): number { return one.owns.map(countOwn).length; }
export function walksOwn(): number { return countOwn(own); }
