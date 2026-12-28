// Another program can reach a list or an object that is a part of the walked value, and its type lets it write there: other.kids.push(other.root). The walk starts in this program, so no check stands in front of it. Every program has fields of its own, as in callers.ts.
import * as inner from "./exported-lists";
import { byName } from "./exported-lists";

interface First { readonly firsts: readonly First[] }
export const exportedAtOnce: First[] = [];
const first: First = { firsts: exportedAtOnce };
function countFirst(one: First): number { return one.firsts.map(countFirst).length; }
export function walksFirst(): number {
  return countFirst(first); // CP200: export const exportedAtOnce: First[]
}

interface Second { readonly seconds: readonly Second[] }
const exportedLater: Second[] = [];
const second: Second = { seconds: exportedLater };
export { exportedLater as underAnotherName };
function countSecond(one: Second): number { return one.seconds.map(countSecond).length; }
export function walksSecond(): number {
  return countSecond(second); // CP200: export { exportedLater as underAnotherName }
}

interface Third { readonly thirds: readonly Third[] }
const inAnObject: Third[] = [];
const third: Third = { thirds: inAnObject };
export const tools = { inAnObject };
function countThird(one: Third): number { return one.thirds.map(countThird).length; }
export function walksThird(): number {
  return countThird(third); // CP200: export const tools = { inAnObject }
}

interface Link { next: Link | undefined }
const chain: Link = { next: undefined };
export default chain;
export function walksLinks(): number {
  let count = 0;
  for (let at: Link | undefined = chain; at !== undefined; at = at.next) { // CP200: chain.next = chain
    count = 1;
  }
  return count;
}

export const given = { inner };
export function walksElsewhere(): number {
  return byName();
}
