export function bytesListWrong(bytes: number[]): void { for (let index: number = 0; index < bytes.length; index += 1) { bytes[index + 1] = 0; } }

export function bytesOrListWrong(bytes: Uint8Array | number[]): void { for (let index: number = 0; index < bytes.length; index += 1) { bytes[index + 1] = 0; } }

export function bytesAssertedWrong(list: number[]): void { const bytes = list as unknown as Uint8Array; for (let index: number = 0; index < bytes.length; index += 1) { bytes[index + 1] = 0; } }
