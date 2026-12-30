interface BasketFieldsOfTwoParametersCorrect { readonly items: number[] }
export function addFromFieldsOfTwoParametersCorrect(to: BasketFieldsOfTwoParametersCorrect, from: BasketFieldsOfTwoParametersCorrect): void { for (const value of from.items) { to.items.push(value); } }

class BasketPrivateFieldFunctionCorrect { private readonly items: number[] = [1]; public static move(to: BasketPrivateFieldFunctionCorrect, from: BasketPrivateFieldFunctionCorrect): void { for (const value of from.items) { to.items.push(value); } } } export function fPrivateFieldFunctionCorrect(): void { BasketPrivateFieldFunctionCorrect.move(new BasketPrivateFieldFunctionCorrect(), new BasketPrivateFieldFunctionCorrect()); }

export class BasketThisAndParameterIndexCorrect { readonly #items: number[] = [1]; public addFrom(other: BasketThisAndParameterIndexCorrect): void { for (let i = 0; i < other.#items.length; i++) { this.#items.push(i); } } }

class BasketTwoIndexCorrect { readonly #items: number[] = [1]; public addFrom(other: BasketTwoIndexCorrect): void { for (let i = 0; i < other.#items.length; i++) { this.#items.push(i); } } } export function fTwoIndexCorrect(): void { const a = new BasketTwoIndexCorrect(); const bTwoIndexCorrect = new BasketTwoIndexCorrect(); a.addFrom(bTwoIndexCorrect); bTwoIndexCorrect.addFrom(a); }

class BasketTwoNewIndexCorrect { readonly #items: number[] = [1]; public addFrom(other: BasketTwoNewIndexCorrect): void { for (let i = 0; i < other.#items.length; i++) { this.#items.push(i); } } } export function fTwoNewIndexCorrect(): void { new BasketTwoNewIndexCorrect().addFrom(new BasketTwoNewIndexCorrect()); }

class BasketTwoNewOfCorrect { readonly #items: number[] = [1]; public addFrom(other: BasketTwoNewOfCorrect): void { for (const value of other.#items) { this.#items.push(value); } } } export function fTwoNewOfCorrect(): void { new BasketTwoNewOfCorrect().addFrom(new BasketTwoNewOfCorrect()); }

class BasketTwoOfCorrect { readonly #items: number[] = [1]; public addFrom(other: BasketTwoOfCorrect): void { for (const value of other.#items) { this.#items.push(value); } } } export function fTwoOfCorrect(): void { const a = new BasketTwoOfCorrect(); const bTwoOfCorrect = new BasketTwoOfCorrect(); a.addFrom(bTwoOfCorrect); bTwoOfCorrect.addFrom(a); }
