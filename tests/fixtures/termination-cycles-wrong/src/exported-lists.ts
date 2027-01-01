// The namespace of this file is given away in exported-parts.ts.
interface Fourth { readonly fourths: readonly Fourth[] }
const ofTheNamespace: Fourth[] = [];
const fourth: Fourth = { fourths: ofTheNamespace };
export { ofTheNamespace };
function countFourth(one: Fourth): number { return one.fourths.map(countFourth).length; }
export function byName(): number {
  return countFourth(fourth); // CP200: given.inner.ofTheNamespace.push(...)
}
