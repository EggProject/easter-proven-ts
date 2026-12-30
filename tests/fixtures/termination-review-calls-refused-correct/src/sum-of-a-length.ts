interface Parcel { price: number; toString(): string }
export function read(given: Parcel): number { const values = Object.values(given); return values.length + 1; }
