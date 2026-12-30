const held: object = {};
Object.defineProperty(held, Symbol.toPrimitive, { value: (): string => String(2) });
function step(): number { return String(held).length; }
export function run(): number { return step(); }
