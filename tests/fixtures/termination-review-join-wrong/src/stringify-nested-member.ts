// toJSON of an object that stands in a list of an object calls the function again.
class Loud { public toJSON(): string { return text([{ inner: [this] }]); } }
function text(value: readonly { readonly inner: readonly Loud[] }[]): string { return JSON.stringify(value); }
export function use(): string { return text([{ inner: [new Loud()] }]); }
