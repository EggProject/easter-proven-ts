import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
export async function send(url: string, form: HTMLFormElement): Promise<number> { const body = new FormData(form); const answer = await fetch(url, { method: "POST", body }); form.reset(); return answer.status; }
