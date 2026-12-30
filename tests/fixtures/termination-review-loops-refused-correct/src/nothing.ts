interface PartLeavesInsideCorrect { readonly size: number }
export function fLeavesInsideCorrect(first: PartLeavesInsideCorrect | null): number { let next = first; let sizeLeavesInsideCorrect = 0; for (;;) { if (next === null) { return sizeLeavesInsideCorrect; } sizeLeavesInsideCorrect = next.size; next = null; } }

interface PartLooseCorrect { readonly size: number }
export function fLooseCorrect(first: PartLooseCorrect | null): void { let next: PartLooseCorrect | null | undefined = first; while (next != null) { next = undefined; } }

interface PartNullCorrect { readonly size: number }
export function fNullCorrect(first: PartNullCorrect | null): void { let next = first; while (next !== null) { next = null; } }

interface PartUndefinedByTheValueCorrect { readonly size: number }
export function fUndefinedByTheValueCorrect(first?: PartUndefinedByTheValueCorrect): void { let next = first; while (next) { next = undefined; } }
