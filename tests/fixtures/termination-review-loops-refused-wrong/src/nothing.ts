interface PartAskedForNothingWrong { readonly size: number }
export function fAskedForNothingWrong(first: PartAskedForNothingWrong | null): void { let next = first; next = null; while (next === null) { next = null; } }

interface PartFilledAgainWrong { readonly size: number }
export function fFilledAgainWrong(first: PartFilledAgainWrong): void { let next: PartFilledAgainWrong | null = first; while (next !== null) { next = null; next = first; } }

interface PartFilledByAFunctionWrong { readonly size: number }
export function fFilledByAFunctionWrong(first: PartFilledByAFunctionWrong): void { let next: PartFilledByAFunctionWrong | null = first; const fillFilledByAFunctionWrong = (): void => { next = first; }; while (next !== null) { next = null; fillFilledByAFunctionWrong(); } }

interface PartFilledByAPatternWrong { readonly size: number }
export function fFilledByAPatternWrong(first: readonly PartFilledByAPatternWrong[]): void { let next: PartFilledByAPatternWrong | null | undefined = first[0]; while (next !== null) { next = null; [next] = first; } }

interface PartOneBranchWrong { readonly size: number }
export function fOneBranchWrong(first: PartOneBranchWrong | null): void { let next = first; while (next !== null) { if (next.size > 1) { next = null; } } }

interface PartOrConditionWrong { readonly size: number }
export function fOrConditionWrong(first: PartOrConditionWrong | null, always: boolean): void { let next = first; while (next !== null || always) { next = null; } }

interface PartOtherNothingWrong { readonly size: number }
export function fOtherNothingWrong(first: PartOtherNothingWrong | null): void { let next: PartOtherNothingWrong | null | undefined = first; while (next !== null) { next = undefined; } }

interface PartOtherVariableWrong { readonly size: number }
export function fOtherVariableWrong(first: PartOtherVariableWrong | null, second: PartOtherVariableWrong | null): void { let next = first; let otherOtherVariableWrong = second; while (next !== null && otherOtherVariableWrong !== null) { let next = null; if (next !== null) { otherOtherVariableWrong = null; } } }
