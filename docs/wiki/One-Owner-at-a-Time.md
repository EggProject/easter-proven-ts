Who may change, keep or return an object or an array, and how to repair `CP401`, `CP402` and `CP403`.

The prover knows facts about an object only while no other code can change it. So a mutable object or array has one holder that can change it at a time. No type and no comment marks the holder: the plugin reads from the body of every function what it does with its parameters.

## The rules

1. **A parameter may be read, changed, stored and returned.** What the body does decides what the caller may do afterwards. A function that only reads or changes its parameter gives the argument back.
2. **A stored argument is given away.** When the called function, or a function it calls, stores the parameter where it outlives the call, the caller cannot use the variable any more (`CP401`). The message names the line that stores it.
3. **A returned argument stays with the caller:** after `const filled = addItem(cart, item)`, `filled` and `cart` are the same object, and both may be used. Two names of one result, `const { product, draft } = load()`, can be one object too: after a change of `draft` through a type that lacks a condition of `product`, a use of `product` is `CP403`, unless every `return` of `load` shows [two separate objects](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-correct/src/separate-parts.ts). One value must not hold an object twice when a write through one of the two parts can break a condition of the other: `return { draft: item, product: item }` is [`CP403`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/one-object-in-two-parts.ts).
4. **A function that runs later holds what it captures.** That is a function passed to `setTimeout`, `.then` or an event listener, a returned or stored function, and an `async` function that awaits, also when it is written inside another function. The variable cannot be used after the capture (`CP403`), and a caller whose argument was captured cannot use it either (`CP401`).
5. **A `for...of` loop may store each element it gets.** The array is given away with them, so nothing uses `items` or `item` after the store. An array can hold one object twice, so when the place that stores the elements lacks a condition they have, the next iteration is `CP401`.
6. **An `async` function holds a parameter that it uses after an `await`** until its promise settles. The caller writes the `await` around the call, `await report(names)` or `await Promise.all([report(names)])`, before it uses the argument again, otherwise it is `CP401`. An `await` of a variable that holds the promise does not count.
7. **A variable of the module may be changed, and not given away.** To return it or to store it in another object is `CP403`; to pass it to a function that stores it is `CP402`. The same holds for [a variable that another module exports](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/imported-object.ts). An object in [a static field](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/static-field-given-away.ts) or in a `namespace` may be given away under a type with the same conditions, and not under a weaker one.
8. **One call must not get the same object twice** when it can change one of them: `emptyBoth(cart, cart.items)` is `CP403`.
9. **A function whose body is not visible borrows its argument, unless a function that can stand there does more.** That is a callback parameter, a variable that holds a function, the method of an interface, a class that is only declared. TypeScript does not show which function stands there, so the plugin looks at every function that the project writes, declares or gets from a package, and at every function type that the project writes. The argument counts as stored (`CP401`) when one of them can change such an object, or keep it, under a type that lacks one of its conditions ([both cases](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-ownership/src/argument-of-a-function-value.ts)). Give the parameter of that function, and the place where it keeps the object, the same conditions, and the call passes. No message is no proof here: when the parameter of the callback or of the interface method, or the variable that you pass, is `readonly` all the way down, a function that changes or keeps the object can stand there without a message ([#35](https://github.com/EggProject/easter-proven-ts/issues/35)). For the method of an interface, the methods with its name in the classes that fit the interface count with their own bodies: when one of them stores the argument, rule 2 holds, also under the same conditions. A `Set`, a `Map` or an array can stand behind an interface too, when it has every member of it, such as `{ add(item: Item): unknown }`. Its method stores the argument, and a further required member in the interface that they lack, such as `flush(): void`, keeps them out. When a function of the project passes its own parameter to `add` of another interface that they fit, that interface needs such a member too. The function may still hold the object after the call, so a later change through a type that lacks one of the conditions is [`CP403`](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp403). When a function of the project uses a `readonly` field of such an object after an `await`, a change of the object after the call of a callback is `CP403`, until that call is awaited; in a loop, write the `await` around the call. When a function with a visible body calls the one that is not visible, the `CP403` stays after an `await`, too. When the call returns no promise, an `await` around it can end the message, although the function still uses the object after it ([#35](https://github.com/EggProject/easter-proven-ts/issues/35)). In both cases change the object before the call, or pass a new object with the same fields. After the method of an interface, such a change can still pass without a message ([#35](https://github.com/EggProject/easter-proven-ts/issues/35)). Nothing is known about the fields of the argument afterwards but the types that the parameter declares for them, also with a `readonly` parameter, because TypeScript accepts a function there that writes them.
10. **A `readonly` parameter that is stored in a place where it can be written** is given away when the argument has a condition: the type of the place may lack it ([failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-stored-parts/src/readonly-stored-as-plain.ts)).

`this` of a method is a parameter like the others: `counter.remember()` gives `counter` away when `remember` stores `this`. In a constructor, and in the initial value of a field, `this` is the new object: to store it is `CP403`, and to pass it to a function that stores it is `CP402` ([failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/fields-give-object-away.ts)).

The rules count for every mutable object and array, also without a condition: `string[]`, `{ name: string }`, a type parameter. They do not count for numbers, strings, booleans, functions, classes as values, and types that are `readonly` all the way down, whether the variable writes its type or not ([correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-plain-types-correct/src/readonly-types.ts)). A type is not `readonly` when it has a setter, an index signature or a field under a symbol without `readonly`, a private field without `readonly`, or when it extends a type that can be written, such as `Map<string, number>` or an array ([failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-plain-types-wrong/src/written-types.ts)). `Readonly<Point>` and the other utility types count as what they stand for ([correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-correct/src/utility-types.ts)). An object that has only methods may have many holders, as long as the project puts no other function in the place of one ([correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-correct/src/shared-service.ts)). `Map` and `Set` with numbers, strings or objects of the project count as mutable, `ReadonlyMap` and `ReadonlySet` too: return a copy, `new Map(sharedPrices)` ([failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/returned-map.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/returned-map.ts)). A [`Date`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-correct-storing/src/date-kept.ts), an [element of a page](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-correct-storing/src/elements-of-page.ts) and an [`AbortController`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-correct-storing/src/abort-controller-kept.ts) may have many holders, because the library declares their class and the project has no condition in them.

## The order of repairs

```mermaid
flowchart TD
  A["CP401, CP402 or CP403"] --> B{"Does the function that gets the object change it?"}
  B -->|no| C["1. Make the type readonly all the way down"]
  B -->|yes| D{"Can the caller read what it needs before the call or the capture?"}
  D -->|yes| E["2. Move the reading before it"]
  D -->|no| F{"Is it an async function whose promise is not awaited yet?"}
  F -->|yes| G["3. Await the promise first"]
  F -->|no| H{"Are two independent objects right?"}
  H -->|yes| I["4. Pass, store or return a copy, such as [...names]"]
  H -->|no| J["5. Leave the build red and report"]
```

1. **`readonly` all the way down.** Each field and each array has to be `readonly`, also inside. Nobody can change such a value through that name, so it may have many holders (a mutable name of the same object can still change it, so the function knows only the declared type after code that can have such a name). This function puts the item into a new cart, and the caller may go on using both:

   ```ts
   export function addItem(cart: Cart, item: Item): Cart {
     return { items: [...cart.items, item] };
   }
   ```

   `Cart` and `Item` have only `readonly` fields there, and `items` is a `readonly Item[]` ([the whole program](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/shared-cart.ts)).

2. **Read first.** A number or a string read into a `const` has no holder:

   ```ts
   export function priceAfterAdding(cart: Cart, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
     const item: Item = { price };
     const added = item.price;
     addItem(cart, item);
     return added;
   }
   ```

3. **Await first.** After the `await` the called function is over:

   ```ts
   export async function clearedAfterReport(
     names: string[],
     pause: () => Promise<number>,
   ): Promise<number> {
     const count = await report(names, pause);
     names.splice(0);
     return count;
   }
   ```

4. **A copy** has its own holder. After it, a change of one is not seen in the other:

   ```ts
   export function allNames(): string[] {
     return [...sharedNames];
   }
   ```

   `[...items]` copies the array and not the objects in it. If these are mutable, the copy still holds them. `structuredClone(item)` copies them too: the original may be used after the copy is stored, without `CP401` ([the test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-library-forms-correct/src/cloned.ts)), but nothing is proven about the fields of the copy (`CP200`). Read what you need into a `const` before the copy, or write the new object out: `{ price: item.price }`.

5. **No way fits:** leave the build red. Report the code, the `file:line` and what you tried.

## What a call leaves known

| What the called function does with the argument                           | After the call the caller knows                         |
| ------------------------------------------------------------------------- | ------------------------------------------------------- |
| is proven not to change it                                                | everything it knew before                               |
| changes it                                                                | the condition of the declared type of that parameter    |
| changes it, and the type of the parameter lacks a condition the value has | nothing: what needs the condition is `CP100` or `CP200` |

What the plugin cannot decide counts as a change. A method is chosen when the program runs, so an [override whose parameter has a weaker type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-common-code/src/overriding-methods.ts) ends what the caller knew.

`clearItem(kept)` passes when its parameter is an `Item`. `clearPlain(kept)`, whose parameter is `{ price: number }`, is `CP100`, although it writes 0: the declared type of the parameter is all the caller learns ([both calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/module-object.ts)).

## Forms the rules refuse

The rules do not follow which part or which element of a value is used, nor which function stands behind a callback, so they refuse these forms on purpose, also when the code is right. Write the form of the last column.

| Code                                                                                                                                                                                                                                                                                                                                                                                                                                                           | What the plugin says | Write instead                                                                                                                                                  |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [two separate parts of one object](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/passed-together.ts) passed together, `swap(pair.first, pair.second)`                                                                                                                                                                                                                                                                | `CP403`              | [pass the whole object](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/passed-together.ts) and make the change there |
| [an object and a callback that reads it](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-inferred/src/calls.ts), passed together to a function that changes the object                                                                                                                                                                                                                                                       | `CP403`              | read what the callback needs into a `const` before the call                                                                                                    |
| [one value passed twice to a callback](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-common-code/src/services-called-together.ts), `use(names, names)`, also when the type of the value is `readonly` all the way down, as soon as a function of the project changes a parameter that can be this object, or a function type or a method of an interface that the project writes allows it; for an array, any array counts | `CP403`              | for an array of numbers or strings, pass a copy the second time, `use(names, [...names])`; for an array of objects, a copy with new objects                    |
| [a loop by index](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/index-loop.ts) that stores the elements of an array one by one                                                                                                                                                                                                                                                                                       | `CP401`              | [a `for...of` loop](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/index-loop.ts)                                    |

## What is not checked

A name whose type lacks a condition lets a wrong value into an object. A write of a wrong value through `const alias: { price: number } = item` is `CP100` ([weaker-second-name.ts](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-writes/src/weaker-second-name.ts)), and after a call that changes an object through such a parameter, a use that needs the condition is not proven. Give the second name the same type as the first.

Sources: [each error](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-errors/src/main.ts), [the documented calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-inferred/src/documented.ts), [`this`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-receiver-wrong/src/main.ts), [functions that run later](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-captures-wrong/src/main.ts) and [their correct forms](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-captures-correct/src/main.ts), [`await`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-ownership-wrong/src/main.ts) and [its correct forms](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-ownership-correct/src/main.ts), [plain types](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-plain-types-correct/src/main.ts), [JSX attributes](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-inferred/src/attributes.tsx), [facts after a call](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-facts/src/main.ts), [the rules in the code](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipwalk.go), [their tests](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go).
