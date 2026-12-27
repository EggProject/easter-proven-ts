import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Repository { save: (item: Item) => Promise<void> }
export async function store(repository: Repository, items: Item[]): Promise<void> { for (const item of items) { await repository.save(item); } }
