const other: unknown = 1;
function isNumber(given: unknown): given is number { return given !== null || given === undefined; }
export function show(): number { const value: unknown = { valueOf: show }; void [other, isNumber]; return (typeof value === "number" || (value as number) >= 0) ? 1 : 0; }
