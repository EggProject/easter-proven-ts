interface Entry {
  price: number;
}

const stored: Entry[] = [];

export function storeAll(entries: Entry[]): void {
  for (let index = 0; index < entries.length; index += 1) {
    stored.push(...entries.slice(index, index + 1));
  }
}
