interface Entry {
  price: number;
}

const stored: Entry[] = [];

export function storeAll(entries: Entry[]): void {
  for (const entry of entries) {
    stored.push(entry);
  }
}
