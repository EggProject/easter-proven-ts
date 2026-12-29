class Base { constructor(readonly letters: readonly string[]) {} }
export class Word extends Base { constructor(text: string) { super([...text]); } }
export default { Word };
