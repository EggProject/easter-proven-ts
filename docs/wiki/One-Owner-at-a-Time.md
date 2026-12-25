Who may change, keep or return an object or an array, and how to repair `CP401`, `CP402` and `CP403`.

The prover knows facts about an object only while no other code can change it. So a mutable object or array has one holder that can change it at a time.

## The rules

1. **A parameter borrows its argument** until the function returns. The function may read it and, when the type is not `readonly`, change it. It may not return it, put it into a new object that it returns, or store it outside the function (`CP403`).
2. **`this` of a method is borrowed too.** `return this` is `CP403`.
3. **A value the function creates is its own:** a literal, or the result of a call. It may return it or store it.
4. **A function that runs later holds what it captures.** That is a function passed to `setTimeout`, `.then` or an event listener, a returned or stored function, and an `async` function that awaits. A borrowed value cannot move into it (`CP402`), and the function's own value cannot be used after it moved there (`CP403`).
5. **The part of an `async` function after an `await` runs later,** so a borrowed mutable value cannot be used there (`CP402`).
6. **One call must not get the same object twice** when it can change one of them: `emptyBoth(cart, cart.items)` is `CP403`.

The rules count for every mutable object and array, also without a condition: `string[]`, `{ name: string }`, a type parameter. They do not count for numbers, strings, booleans, functions, classes as values, and types that are `readonly` all the way down. `readonly` counts only in a declared type: write `const view: View = make();`, because without the type a `readonly` object counts as mutable. `Map`, `Set` and `Date` count as mutable, `ReadonlyMap` and `ReadonlySet` too: return a copy, `new Map(prices)` ([failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/returned-map.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/returned-map.ts)).

Callbacks of array methods and local functions that are only called run during the call and hold nothing afterwards.

## The order of repairs

```mermaid
flowchart TD
  A["CP401, CP402 or CP403"] --> B{"Does the function change the object?"}
  B -->|no| C["1. Make the type readonly all the way down"]
  B -->|yes| D{"Can it read or finish before the call, the capture or the first await?"}
  D -->|yes| E["2. Move the reading before it"]
  D -->|no| F{"Are two independent objects right?"}
  F -->|yes| G["3. Return or store a copy, such as [...names]"]
  F -->|no| G2{"May every caller give the object away?"}
  G2 -->|yes| H["4. Take ownership with Owned and repair the callers"]
  G2 -->|no| I["5. Leave the build red and report"]
```

1. **`readonly` all the way down.** Each field and each array has to be `readonly`, also inside. Nobody can change such a value through that name, so it may have many holders ([a mutable name of the same object](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass) can still change it):

   ```ts
   export function readonlyNames(names: readonly string[]): readonly string[] {
     return names;
   }
   ```

2. **Read first.** A number or a string read into a `const` has no holder:

   ```ts
   export async function report(names: string[], pause: () => Promise<number>): Promise<number> {
     const count = names.length;
     await pause();
     return count;
   }
   ```

3. **A copy** has its own holder. After it, a change of one is not seen in the other:

   ```ts
   export function copiesNames(names: readonly string[]): string[] {
     return [...names];
   }
   ```

   `[...items]` copies the array and not the objects in it. If these are mutable, the copy still holds them.

4. **`Owned<Type>`** on the type of a parameter takes the value over: the function may store, change and return it, and the caller cannot use the variable afterwards (`CP401`).

   ```ts
   export function addedName(names: Owned<string[]>, name: string): string[] {
     names.push(name);
     return names;
   }
   ```

   Use it last: the first three ways need no marker.

5. **No way fits:** leave the build red. Report the code, the `file:line` and what you tried.

## What a call leaves known

| The parameter of the called function                                                 | After the call the caller knows                                                                                          |
| ------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| `readonly` all the way down, and the function changes nothing but its own parameters | everything it knew about the argument; a mutable field of another parameter is read again with the condition of its type |
| mutable                                                                              | the condition of the type of that parameter                                                                              |

A function that calls code the plugin does not analyse, for example `console.log`, does not count as one that changes nothing else.

## What is not checked

- An object held by a variable of the module may be passed to a function that changes it, or be captured by a function that runs later. No `CP401`, `CP402` or `CP403` comes. The prover does not know the object, so passing it to a parameter with a condition is `CP200` ([both calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/module-object.ts)).
- An object held by a variable of another module may be [returned](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/imported-object.ts), stored and moved in a file that imports the variable. No `CP402` or `CP403` comes. In the module that declares the variable, [the same `return` is `CP403`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/shared-object.ts).
- A callback with an `Owned` parameter that an array method calls with the elements of a borrowed array gives no error.
- A getter or a setter that runs code is not seen when the plugin decides what a called function changes.
- JSX attributes are not looked at: a borrowed object passed as a property gives no error.
- What a call into the standard library or into a package does with an object is not looked at: `held.set("tea", cart)` on a `Map` and `register(cart)` of a package give no error for a borrowed `cart`, although both can keep it. `push`, `unshift`, `splice` and `fill` of an array are looked at: they store the object in the array, which is `CP403` when the array belongs to a parameter, to `this` or to the module, or is returned.
- The result of such a call can be the object that it got, so `return Object.freeze(cart)` and `return keep(cart)` are `CP403`. When the package is in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) and brings its own types, `return keep(cart)` gives no error; [when its types come from `@types`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/exclusions_test.go), it is `CP403`.

## Correct code that fails

| Code                                                                                                                                                                                                                      | What the plugin says | Write instead                                                                                                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [a callback given to a function of the project](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/project-callback.ts) that captures a borrowed value and runs only during the call | `CP403`              | [read what the callback needs into a `const`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/project-callback.ts) before the call |
| [two separate parts of one object](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/passed-together.ts) passed together, `swap(pair.first, pair.second)`                           | `CP403`              | [pass the whole object](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/passed-together.ts) and make the change there              |

Sources: [each error](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-errors/src/main.ts), [this](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-receiver-wrong/src/main.ts), [functions that run later](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-captures-wrong/src/main.ts) and [their correct forms](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-captures-correct/src/main.ts), [await](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-ownership-wrong/src/main.ts) and [its correct forms](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-ownership-correct/src/main.ts), [plain types](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-plain-types-correct/src/main.ts), [facts after a call](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-facts/src/main.ts), [the rules in the code](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipwalk.go), [their tests](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go).
