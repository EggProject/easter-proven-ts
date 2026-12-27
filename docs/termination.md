# The proof that every function ends

The plugin proves at build time that every function of the checked project ends. This document describes the method, says why each rule is right, and names its limits. What a message means and what to write instead stands in the wiki: [Reading an error](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error) and [Work without an end](https://github.com/EggProject/easter-proven-ts/wiki/Work-Without-an-End).

A function has ended when it returns or when it throws an `Error`. A function that always throws ends too; one with the return type `never` that loops does not. Three things can repeat code: a loop, a call that comes back to the same function, and a value that hands out elements while something reads them. Code that has none of them ends when everything that it calls ends.

```mermaid
flowchart TD
  A["A function, a field initializer or the top level of a module"] --> B{"What repeats code in it?"}
  B -->|"a loop"| C["A value of the loop has to rise or fall in every round"]
  B -->|"a call that can come back"| D["The arguments have to become smaller around every circle of calls"]
  B -->|"a traversal: for...of, a spread, Array.from"| E["The values have to come to an end, and nothing may add new ones"]
  B -->|"a callback or an async function that starts itself"| F["What stands between two rounds decides"]
  B -->|nothing| G(["It ends"])
  C --> H{"Is it proven?"}
  D --> H
  E --> H
  F --> H
  H -->|yes| G
  H -->|"the opposite is proven, and the program reaches it"| I(["CP100 with the values"])
  H -->|"neither"| J(["CP200 with the reason"])
```

The plugin proposes what could rise or fall, in a fixed order, and z3 only checks it. So a wrong proposal costs time and proves nothing. Every number in a query is a Float64, as everywhere in the plugin.

## A loop

### A value that rises or falls in every round

A round of the loop starts at its head with any values that the invariants of the loop allow, and it comes back to the head. When one value is strictly larger, or strictly smaller, at the end of every such round, the loop ends. For each candidate the plugin asks z3 whether a round exists that comes back to the head and in which the value is not strictly larger (or smaller). The answer `unsat` is the proof.

```mermaid
flowchart TD
  A["The state at the head of the loop: any values that the proven invariants allow"] --> B["One round: the condition holds and the path comes back to the head, also through continue"]
  B --> C{"Does any path come back?"}
  C -->|no| Z(["The loop has one round and ends"])
  C -->|yes| D["The next candidate: a list that is emptied or filled, a number, a text that gets shorter, a pair"]
  D --> E{"z3: is there a round in which it does not rise or fall?"}
  E -->|unsat| Z
  E -->|"sat or unknown, and a candidate is left"| D
  E -->|"sat or unknown, and none is left"| F{"Is it proven that the loop never leaves, and that it is reached?"}
  F -->|yes| G(["CP100"])
  F -->|no| H(["CP200"])
```

**Why this is enough for a number.** Float64 has a finite number of values, so a chain in which each value is strictly larger than the one before it is finite. No smallest step and no bound has to be proven. The comparison has to be strict on the Float64 values themselves:

- `2 ** 53 + 1 === 2 ** 53`. A counter that has reached 2^53 stays there, so `count < limit` with `limit: PositiveOrZeroNumber` is not proven. With an integer type of the library, which ends at 2^53 - 1, or with a constant it is.
- `NaN` compares false with everything, so a value that can be `NaN` neither rises nor falls.
- `value * 0.1` reaches 0 after 324 rounds from 1, and `value * 0.9` stays at the number 2.5e-323 for ever, because the result is rounded up to the same number. z3 tells the two apart, because it calculates with the rounding.

**Why it is not enough for a `bigint`.** It has no largest value, so a rising `bigint` needs a proven bound. The plugin does not calculate with `bigint`, so a loop that ends only because of one is `CP200`.

### A search that goes through a text

Two loops go from one place of a text to the next, and no number of the program shows it to z3, because the position comes from a function of ECMAScript:

```typescript
for (let found = pattern.exec(text); found !== null; found = pattern.exec(text)) {}
while ((position = text.indexOf(" ", position + 1)) !== -1) {}
```

**`exec` with the flag `g` or `y` begins at `lastIndex`, and a match sets `lastIndex` to its end** ([RegExpBuiltinExec](https://tc39.es/ecma262/multipage/text-processing.html#sec-regexpbuiltinexec)). A match that has at least one letter ends behind the place where the search began, so `lastIndex` rises in every round and never passes the length of the text. When nothing is found, the result is `null` and the loop leaves. A match of the empty text leaves `lastIndex` where it is, and the loop never ends, so the plugin reads the regular expression: `[a-z]+` always has a letter, `[a-z]*`, `a|b?`, `(?=a)`, `\b` and `\1` can have none. What this search does not know counts as empty.

**`indexOf` with a start gives a position from this start on, or -1** ([String.prototype.indexOf](https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.indexof)). Behind `position + 1` the next position is larger, and it is smaller than the length of the text. The text that is searched has to be a constant that is not empty, because the empty one is found at every place, also at the end. The step is a number of at least 1 or the length of such a constant, as in `position + separator.length`.

Both need the same form around the call, because a second search in one round could begin again at the start of the text:

- the condition asks for the result: `found !== null`, `found`, `position !== -1`, `position >= 0`;
- the loop has one place that writes the result, every round runs it, and no function inside of the loop writes it;
- the text does not change in the loop;
- the regular expression is a constant with a literal, in the same function and in front of the loop. The loop uses it only for this call, and nothing else gets it. One of the module can be used by other code in between, so it is `CP200`.

A program that can give all texts or all regular expressions another method, for example through `RegExp.prototype` or `Object.getPrototypeOf`, gets `CP200` for both.

The rules of `exec` and `indexOf` hold for a text, and a type does not prove that a value is one: `value as string` can be an object whose `indexOf` never says -1, or whose `toString` gives a longer text to every `exec`. So the emitted code checks the searched value with `typeof` in every round, as [the next chapter](#code-that-the-program-does-not-show) says.

### The length of something that can grow

In `for (let index = 0; index < values.length; index++) { values.push(1); }` the index rises in every round, and it is a Float64. The loop ends only when the memory does. The argument above does not fail here because of the number: it fails because the proof that `index + 1` is larger than `index` needs an upper bound, and the only one comes from `index < values.length`, where the plugin knows that a length is at most 2^32 - 1. That bound is true, but no program reaches it.

So **the upper bound of a length is no hypothesis of the check when the repetition can make a list, a set, a map or a text longer.** The same holds for every value that is made during such a repetition, because the bound can hide behind it: the result of `size(values)` with the return type `PositiveOrZeroInteger`, a getter, an element. Values that exist before the repetition and do not change keep their bounds. What is left as a proof does not use the bound:

- a list that only one variable holds loses an element in every round, and the condition asks whether one is left;
- a list that only one variable holds gets an element in every round, and the condition keeps its length below a fixed limit, as in `while (values.length < 10) { values.push(1); }`;
- a text gets shorter in every round, or longer while the condition keeps it below a fixed limit;
- a search goes on behind the last place that it found in a text, as the section above says;
- another number of the loop rises or falls by itself.

`push` without an argument or with a spread can add nothing, and `pop` of an empty list takes nothing away, so neither counts as such a round. When code that the plugin does not see can change the list, the change is not known. An `await` and a `yield` are such places: other code runs there, and it can hold the same list, also when the parameter is `readonly`. The search for what can grow counts every kind of syntax that it does not know as such code, and every call of a function that a value holds: the type of a `push` that is bound to a list does not say that it changes this list.

**Two names can mean one list.** A loop that reads `from` and fills `to` never ends when both are the same list, and no type says that they differ. Every call in the program has to show that the two are different: the call makes one of them, as in `copy(values, [])`, or one of them is a new list that a single variable of the caller holds. A call that does not show it, or a function that is given away as a value, makes the loop `CP200`. A call of another program is not known. The emitted code stops the loop then, as [the section about it](#code-that-the-program-does-not-show) says.

The same holds for a parameter and a list of a module, as in `for (const entry of entries) { stored.push(entry); }` with `const stored: Entry[] = [];` outside of the function. Every call in the program has to give the function a list that it makes, or name a constant that makes another list. `storeAll(stored)` makes the loop `CP200`, also through a second function, a second name, `.call`, a callback or a default. When the module gives the list to other code in another way, the emitted code stops a loop that gets it back. The same holds for a list in a field, such as `basket.prices` or `this.all`, and under a key, such as `groups[key]`: [the next section](#which-objects-two-expressions-can-stand-for) says how the plugin tells them apart.

**A list that the same call has made is another one than a parameter,** because the function got the parameter before its code began. A variable holds such a list when its declaration and every assignment give it a new one: `[]`, `new Map()`, `{ ... }` or a copy. The same holds for `groups.get(key)`, where `groups` is a constant with `new Map()` of the same call and every use of it reads it or is the statement `groups.set(key, value)` with a value that the call has made. So the usual grouping is proven:

```typescript
for (const name of names) {
  const group = groups.get(name.slice(0, 1)) ?? [];
  group.push(name);
  groups.set(name.slice(0, 1), group);
}
```

This rule says nothing when `groups` comes from outside, when it has a second name or goes to a function that puts something in, or when the parameter is assigned: then [the ways of the values](#which-objects-two-expressions-can-stand-for) decide. When the list that is read goes into the `Map`, the loop is `CP200`. A getter or a setter that a value brings with it can belong to an earlier call, whose lists are older than the parameter, so the rule does not count the lists that such code names from outside.

**A list that only a class can reach is another one than a parameter too.** `this.#items` is such a list when the field is made with the object, for example with `[]`, and no code of the class gives it away: it is not returned, not passed on, and not replaced. Then `this.#items.push(value)` and a method `this.#add(value)` can add nothing to the list that is read. The word `private` does not say this, because it is a rule of TypeScript only: another program can write `basket["add"] = ...` and `basket.addAll(basket["items"])`. So a `private` member counts like one with `#` only when no other code can ever hold an object of the class:

- the class is not exported, has no decorator and no base class, and no class extends it;
- each object is made for a constant that is not exported, or for one call, as in `new Basket().addAll(values)`;
- the constant and `this` stand only in front of the name of a member, and a method is only called. A field that holds a function is not called, because it would get the object as its `this`.

Where this rule proves the end, no check is needed. The field of an exported class needs `#` for it; with `private`, the next section decides, and the emitted code counts.

### Which objects two expressions can stand for

`for (const basket of baskets) { basket.prices.push(1); }` ends unless `prices` of a basket is the list `baskets` itself. The types answer nothing: an empty list is a value of every type of a list, and an assertion or `any` can lie. So the plugin follows the values through the whole program, from every place that makes an object to every expression that can hold it, and reads no type for it. A loop or a recursion [along the parts of a value](#a-walk-along-the-parts-of-a-value) that fills a list on its way asks the same question. This is a [points-to analysis by inclusion](https://www.cs.cornell.edu/courses/cs6120/2019fa/blog/tbaa), the one that the [call graph](#which-code-can-run-which) uses too. Two expressions that no object reaches together are two objects.

```mermaid
flowchart TD
  A["The loop reads one expression and adds to another"] --> B{"Is one of the two not known?"}
  B -->|yes| Z(["They can be one list: CP200"])
  B -->|no| C{"Does an object that the program makes reach both?"}
  C -->|yes| Z
  C -->|no| D{"Do two ways from the same parameter or answer lead to one value?"}
  D -->|"the same names, or a name that is not known"| Z
  D -->|"different names"| E{"Is one of them an answer of other code, and did the program hand the other one out?"}
  E -->|yes| Z
  E -->|no| F(["Two lists for the program, and the emitted code counts"])
```

**A value of another program has no place that makes it.** Each way to such a value counts as an object of its own: the parameter `baskets`, an element of it, the field `prices` of this element. The program reaches such an object a second time only by the same way, by writing it somewhere, by asking other code for it, or through a function of the library, and each of these is followed:

- What the program writes to a member can be read on every way that leads to this member. A name that is not known, as in `page[name]`, can be each name.
- What the program hands to other code can come back: with the result of every call of such code, and as an argument of every function that such code gets.
- A function of the library gives what its clause says: `find` an element, `sort` the list itself, `slice` a new list with the same elements. A function that the plugin does not know, such as `Object.defineProperty` or a method behind `any`, can write everything that it gets to everything that it gets.
- A function that [`bind`](https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-bound-function-exotic-objects-construct-argumentslist-newtarget) gives keeps the object and the arguments that `bind` got, and its calls name neither: after `const put = groups.set.bind(groups)`, the call `put("a", names)` writes `names` to `groups`. A step of an iterator, such as `Iterator.from(lists).next()`, gives what the iterator reads.
- The result of [`JSON.parse`](https://tc39.es/ecma262/multipage/structured-data.html#sec-json.parse) without a second argument is a new tree, in which no two ways meet.

**What is left is code of another program,** which can put one list at two such ways: `addAll(store.all)` for a `private` field, or `copy(list, { prices: list })`. The program contains no such code, and the emitted code stops the loop, as for [every other thing that only such code can do](#code-that-the-program-does-not-show). Where a loop has no place for a check, it stays `CP200`.

**The ways have limits.** After four steps, after the second step by a name, and when a name comes back, as in `node.next.next`, one value stands for everything behind it. After 2,000,000 steps of the search every two expressions can be one object; a project of 116 files with loops needed 79,810. All three limits only add `CP200`, and they are numbers of steps and not of seconds, so that the answer is the same on every computer.

### Which code `new` and an async function run

`new Line(price)` runs the initializers of the fields, the constructor and the same of [each base class](https://tc39.es/ecma262/multipage/abstract-operations.html#sec-initializeinstanceelements), and the plugin reads all of them. A class with a decorator, a class that a variable or a function gives, and a base class of the library count as code that nobody knows, and so does every base class in a program that names `setPrototypeOf` or `__proto__`, because both can put another class in its place. Two kinds of base classes are known: an error that gets texts and numbers, and `Array`, `Set` or `Map` without an argument; with an argument, `new Set(values)` calls the `add` that the class of the project can replace.

`all.push(load(id))` with an async function runs `load` until its first `await`, and the rest only when the caller waits. The plugin reads the whole body, and an `await` in the loop itself still counts as a place where other code runs. Two fields are read at once, before anything waits: [`constructor` and `then`](https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-resolve-functions) of what the function waits for or returns. A getter with one of these names is code like every other getter.

### Which code a field runs

An interface does not say whether a field is a getter or a setter, so the plugin goes by the name: every getter and every setter of the program with this name can stand behind it, and so can a `Proxy` and a decorator for every name. **A read runs only getters, and a plain `=` runs only setters** ([OrdinaryGet](https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinaryget), [OrdinarySetWithOwnDescriptor](https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinarysetwithowndescriptor)). `+=`, `??=` and `++` read the field first, so they run both. A pattern reads the fields that it names, also in an assignment such as `({ price: last } = box)`, and writes its targets.

Being there is not enough: **the plugin reads the code of each such getter and setter, and only one that can make the list longer counts.** What such code calls is followed in the same way, and a call that the plugin cannot follow counts as an addition. A `Proxy` and a decorator are never read, so they always count.

**`Object.defineProperty(box, "price", ...)` and `open["pri" + "ce"] = value` change one object.** Such a line counts only for a read whose object [can be this one](#which-objects-two-expressions-can-stand-for) or can inherit from it, and with a name that is written in the call only for this name. So one such line in a file refuses no loop about other objects. An object of another program can be one of every class of the program and can inherit from everything; a change of an object literal does not reach it unless the program hands the literal out.

Three forms read fields that no name in the type shows. `{ ...box }` and `const { weight, ...rest } = box` copy [every field that the object itself has](https://tc39.es/ecma262/multipage/abstract-operations.html#sec-copydataproperties), so each getter in an object literal of the program counts, also one that the type of `box` does not name. `prices[name]` with the type `Record<string, number>` names no field at all, so every getter of the program counts.

### Two values in an order

`left` falls, or it stays the same and `right` falls. Such a pair cannot go on for ever either: `left` can fall only finitely often, and between two of its falls `right` can fall only finitely often. **It has to be the same pair in the same order on every path.** When one path lowers `left` and raises `right`, and another does the opposite, each of them falls sometimes, and the loop never ends.

### When a loop is reported as endless

`CP100` says that the program is wrong, so it needs a proof of its own: that no proof of an end was found is not enough. A loop never ends exactly when there is a set of states that the program reaches and that no round leaves. The plugin finds two forms of it:

- **No round can leave.** The invariants prove that every round comes back to the head, and nothing in the body can throw. `for (;;) {}` is the simplest one.
- **A round that changes nothing.** The state at the start of the loop comes back unchanged. The comparison is `=` of SMT-LIB and not `===`: `0 === -0`, but `1 / 0` and `1 / -0` differ, so a loop can leave with one and stay with the other. The comparison covers everything that the round reads or changes.

In both cases the program has to reach the loop with these values, so the code in front of the loop and in it has to be known exactly. A value that the plugin only knows by its type, for example the result of a call, may never occur, so a loop behind it is `CP200` and not `CP100`. A loop in which one number stays and another one changes, such as a counter of pages beside a step of 0, is `CP200` as well: no state comes back.

## Recursion

### Which code can run which

The call graph has an edge from each piece of code to each piece that it can run. A missing edge would hide an endless recursion, so the graph follows the values and not their types: a function that goes through `any` or a cast keeps its edges. What it follows: variables, parameters, results, fields by their name, elements of lists. Besides the visible calls, code runs through a getter and a setter, `toString`, `toLocaleString`, `valueOf`, `Symbol.toPrimitive` and `toJSON`, an iterator, a constructor with the initializers of its fields and its base classes, the default value of a parameter, a tagged template, `instanceof`, `using` and the `then` of an awaited object or of a value that a function of `Promise` gets.

A function that is given away runs at once or later:

| Runs at once: an edge                                                                                                                                | Runs later: no edge                                                  |
| ---------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| the callback of an array method, the executor of `new Promise`, the listeners of an event when `dispatchEvent`, `abort`, `emit` or `click` is called | `setTimeout`, `setInterval`, `setImmediate`, `requestAnimationFrame` |
| `then`, `catch`, `finally`, `queueMicrotask`, `process.nextTick`: they run later, but before anything else gets its turn, so they repeat like a call |                                                                      |

**A call whose target is not known is `CP200`.** The field-based call graphs of the literature leave out computed names, `call`, `apply` and reflection on purpose and are incomplete by design. Here each of them has to be an edge or `CP200`.

`Reflect.apply(walk, undefined, [value])` and `Reflect.construct(Item, [value])` are edges like `walk.apply(undefined, [value])` and `new Item(value)`, because both [call the function with the elements of the list](https://tc39.es/ecma262/multipage/reflection.html#sec-reflect.apply) and do nothing else that can run code. They count only when nothing is hidden: `Reflect` is the global one and the program does not write to it, the function is code of the project, and the list is an array literal in the call. **Everything else stays `CP200`:**

- a list in a variable, because [its `length` and its elements are read](https://tc39.es/ecma262/multipage/abstract-operations.html#sec-createlistfromarraylike) and a getter can stand behind them,
- a third argument of `Reflect.construct`, because its `prototype` is read,
- a function from outside or of the library.

### The arguments become smaller around every circle

Only functions that can come back to themselves matter: the strongly connected parts of the graph. For each call inside such a part the plugin asks z3 how each argument relates to each parameter of the caller at its entry: strictly smaller, smaller or equal, or neither. The same is asked for strictly larger. That gives one small graph for each call.

The size-change principle then decides: put the graphs of calls that can follow each other together until nothing new appears. **When every graph from a function to itself that is equal to its composition with itself has an arc from a parameter to the same parameter that is strict, every endless run would contain an endless strict chain.** There is none, because a Float64 has finitely many values and a length is never below 0. So no run is endless.

```mermaid
flowchart TD
  A["The strongly connected parts of the call graph"] --> B["For each call in a part: which argument is smaller or larger than which parameter, asked of z3"]
  B --> C["Compose the graphs of calls that follow each other until nothing new appears"]
  C --> D{"Has every graph that repeats itself a strict arc from a parameter to itself?"}
  D -->|yes| E(["Every run of the part ends"])
  D -->|no| F{"Does a function call itself with the same arguments, and can nothing else change?"}
  F -->|"yes, on a path that is reached"| G(["CP100 with the arguments"])
  F -->|no| H(["CP200"])
```

- **Rising and falling belong into one graph.** A rising value is the falling value `-value`, so the plugin treats each number as two parameters. An arc never leads from one kind to the other.
- **It is not enough that each call lowers something.** In `swing(left, right)` one call lowers `left` and raises `right`, the other does the opposite. The composition of both has no strict arc, so it is not proven, and it never ends.
- **`count - 1` is not smaller for every number:** `2 ** 54 - 1 === 2 ** 54`. A counter needs an integer type of the library, or a test of its size.
- **The rule about lengths holds here too.** `grow(values, index + 1)` behind `index < values.length` with a `push` before the call is not proven.
- **The same arguments are no proof that a recursion is endless.** `drain(values)` after `values.pop()` passes the same list and ends. So `CP100` needs that the function reads nothing that can change between the two calls.

## A walk along the parts of a value

`countNodes(child)` for each `child` of `tree.children` ends when the tree has no cycle. The type cannot say this: `{ readonly children: readonly Tree[] }` allows a tree that is its own child, and `readonly` only stops a write through this one name. So the freedom from cycles is an obligation of the parameter, as a condition of its type is one: every caller in the program proves it at build time, and the emitted code checks it for every caller outside of the program. No annotation asks for it and none can switch it off.

```mermaid
flowchart TD
  A["A recursion, or a loop with a stack or along a field, that no number and no length proves to end"] --> B{"Does every step go to a part of the value, over fields that a type declares?"}
  B -->|no| Z(["CP200 at the walk"])
  B -->|yes| C{"Can any place of the program write one of these fields, or change a list in them, after the object was made?"}
  C -->|yes| Y(["CP200 at the walk, with this place"])
  C -->|no| S{"Can a recursion put an object into a list that another program can give as such a list too?"}
  S -->|yes| Y
  S -->|"no, or it is a loop"| D["The walk ends for every value without a cycle: each caller has to prove that it gives one"]
  D --> E{"Is the argument made of literals, of finished parts, of JSON.parse(text) or of a parameter?"}
  E -->|"a parameter"| D
  E -->|no| X(["CP200 at the argument, with the place that can close a cycle"])
  E -->|yes| F["The function ends for every caller in the program"]
  F --> G{"Can code outside of the program call the function?"}
  G -->|yes| H(["The emitted code looks for a cycle before the first statement, and throws a ContractViolation"])
  G -->|no| I(["No check is written"])
```

### Why it is right

1. **A value without a cycle has a height,** the length of the longest way down along the fields that the walk reads. A field that is read by its name leads to a lower value, and an element of a list to one that is not higher than the list. No height is below zero, so the height is a size as a length is, and the size-change principle above decides the recursion.
2. **Nothing changes the height during the walk or before it.** The rule asks for the fields by their name, in the whole program and not for one variable, so another name for the same object hides nothing. One write of the field `next` of a finished object anywhere in the program ends the proof for every walk along a field `next`. A list in such a field is followed through every variable, parameter, result and field that can hold it, and the first place that does more than read it ends the proof too. Code that can write any field ends it for every walk of the program: `Object.assign` into an object that was there before, `Object.defineProperty`, `Object.setPrototypeOf`, `Reflect.set`, `Proxy`, `eval`, a write under a name that only the run knows, `__proto__`, and one of these under another name.

   One case shows no name: `walk(tree, found)` with `found.push(tree)`, where another program gives `tree.children` as `found`. The push closes a cycle after the check at the entry has run. A loop counts its rounds and stops. A recursion has no count, so it is `CP200` when an object goes into such a list while the walk runs or between the check and the walk. [The ways of the values](#which-objects-two-expressions-can-stand-for) say which lists come from outside. An older list of the program counts too, because another program can have got it. A list that the same call has made does not, as in `const found: Tree[] = []; walk(tree, found);`, and a number or a text in a list closes no cycle.

3. **So an object points only to objects that were there before it,** and a cycle can only come from an object that is known before it is finished. The search follows the value back to the places where it was made. It accepts a literal whose parts have no cycle, a list that gets its elements before anything else holds it, `JSON.parse` with a text alone, what a function of the program gives back, and an object of a class without a base, a decorator and an accessor, whose constructor keeps `this` out of the fields of the walk. Everything else is `CP200`. A variable or a function that the search meets again needs no second proof: the value that it had before was older.
4. **A loop with a list** takes an element in front of every other step and puts only parts of this element back. The heights of the elements in the list then fall in [the order of finite multisets](https://en.wikipedia.org/wiki/Dershowitz%E2%80%93Manna_ordering), which has no endless way down: one element is replaced by any finite number of lower ones.

An object under several parents is no cycle. It is walked once for each way that leads to it.

### What the emitted check does

The check runs before every other check of the function. It goes down with a list of its own and not with calls, so a deep value does not fill the stack, and it visits each object once, however many others hold it. It reads the [descriptor](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Object/getOwnPropertyDescriptor) of a field and never calls a getter: an accessor is a violation, because it can give a new object at every read. A cycle gives `contract value without a cycle violated at countNodes parameter tree.children[0]`, with the way to it.

- **Once for each call from outside.** The calls that the function makes to itself, and those of the other functions of the same module that belong to the walk, do not check again: otherwise a list of n objects would cost n squared.
- **Code outside of the program can still change the value during a walk,** and so can a loop of the program that adds to a list which another program gave twice. A recursion that outside code changes ends when the stack is full. A loop has no stack, so the emitted code counts its rounds, against the number of the ways that it found in front of the loop, and throws a `ContractViolation` when there are more. A walk with an `await` or a `yield` between its steps has neither, so it stays `CP200`.
- **A `Proxy` cannot be recognised** at run time ([#33](https://github.com/EggProject/easter-proven-ts/issues/33)). One that gives a new object at every read is stopped after 16,777,215 objects, which is also the limit for a real value: a `Map` of V8 has not more places.

### What stays `CP200`

- a step that wraps the part, such as `{ node, depth }` in the stack, or a new object for the next call,
- a list whose elements are lists, `this` as the value that a method walks, a destructured parameter, and fields with `#`,
- a value of a class with a base class whose fields belong to the walk, of `Object.freeze`, of `structuredClone`, of a `Map` or a `Set`,
- a recursion that needs a number and a part together to end,
- a recursion that puts an object into a list of a caller, into a list in an object of a caller or into an exported one, such as `found.push(tree)`: the call can make its own list and give it back instead,
- a program that uses `Proxy`, `eval` or one of the other functions of the second point anywhere, also for objects that no walk ever sees.

Two functions that call each other from two files check the value at every step, because each file sees the other as a caller from outside.

## A traversal

`for...of`, a spread, `Array.from`, a pattern with a rest element, `yield*`, `new Set(values)`, `Promise.all(values)` and the methods of an iterator read values until the source says that it is done. They end when the source ends and nothing adds values on the way.

- **A list and a text** end when nothing can make them longer during the traversal: the iterator of an array reads the length again in each step. `forEach`, `map` and `filter` of an array read it once, at the start.
- **A `Set` and a `Map`** count what is added, not their size. An element that is deleted and added again is visited again, so `all.delete(item); all.add(item);` never ends although the size stays 1.
- **Unknown code counts as an addition.** A call of a function that a parameter, a field or a variable holds, a call on an object from outside, and a function of the library that runs code of the project can each add an element. While such code runs in the traversal, the traversal is `CP200`, unless a single variable of the function holds the list or the loop reads a copy that it makes itself, such as `[...values]`.
- **A generator** may be endless. Then two things are proven: each step ends (no endless path between two `yield`s, and none in a `finally`, which runs when the reader leaves), and the reader leaves. A reader that leaves on every path needs only the first. A reader that goes to the end needs a generator that ends.
- **A generator that starts itself again**, `function* from(start: number) { yield start; yield* from(start + 1); }`, is no endless recursion, because the next call runs only when the reader wants another element. It is endless like a loop with a `yield`, so the same two questions are asked. The first is answered when every call that leads back to the generator is a `yield*` of a generator of the project, with a statement in front of it, in a block around it, that cannot go on without a `yield`. Proof assistants accept a stream by the same rule, the guarded call. `if (go) { yield 1; } yield* from(1);` gives nothing on one path, so it is `CP200`, and so is a call that is no `yield*`, such as `[...from(1)]` inside of `from`: it would read a whole generator in one step.
- `filter` of an endless generator does not keep the first of the two: one step can search for ever.
- An iterator that is written by hand is code like any other: its `next` and `return` are proven to end. That it says at some time that it is done is proven only by the run that the next section describes. The run follows an iterator in an object literal; one that an object of a class gives, with a `next` of its own, is `CP200`.

### Code that the program does not show

`counter.count = value` can run a setter, `item.price` a getter, and a text or a number whose type is not true (`loud as unknown as string`) a `toString` or a `valueOf`. When the program has no such code, another program can still pass an object with it, and this code can add to the list that the loop reads. No check at the entry of the function helps: an accessor can come later, and a `Proxy` can answer each question as it likes.

So the plugin divides the work. **What the code of the program can do is proven. What only other code can do is counted while the loop runs.** The emitted code stops the loop with a `ContractViolation`:

```mermaid
flowchart TD
  A["A loop or a traversal reads a list, a Set or a Map"] --> B{"Can code that the program shows add to it?"}
  B -->|"yes, or it is not known"| C(["CP200"])
  B -->|no| D{"Is the value a list, a Set or a Map that the program made itself and that no other code can reach?"}
  D -->|yes| E(["Proven, without a check"])
  D -->|no| F{"Is there a place for a check?"}
  F -->|no| C
  F -->|yes| G(["Proven, and the emitted code counts"])
```

**An assertion, `any` or a field can hide such code inside the program too.** In `const name = loud as unknown as string`, nothing in `${name}${value}` shows the `toString` that adds to the list. There is no message, and the emitted code stops the loop: the check of the type does it where `name` goes through a parameter, and the count of the rounds does it everywhere else. [These programs](../tests/fixtures/termination-outside-code/src/hidden-conversions.ts) run in the tests.

**The steps themselves are code of the other program.** A list is read through the function that its `Symbol.iterator` gives, so even `for (const value of values) { last = value; }`, whose round runs nothing, reads for ever when an object behind `value as readonly number[]` never says that it is done. A `Proxy` around an array passes `Array.isArray` and every check at the entry. So the content of the round decides nothing: a value whose maker is not visible is always counted.

| Form                                                                                                                                                                                                               | What the emitted code checks                                                                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| `for...of`                                                                                                                                                                                                         | there are at most as many rounds as the value had elements at the start                        |
| a spread, a pattern with a rest element, `Array.from`, `new Set`, `new Map` and the other constructors, `Promise.all`, `Object.fromEntries` and every other function of the library that reads an iterable at once | the values are copied into a new array first, with the same limit, and the form reads the copy |
| `yield*`, `Iterator.from`, the methods of an iterator, and a function of the library that runs a callback between two steps                                                                                        | the same limit for the steps of the iterator, which are still taken one by one                 |
| `forEach` of a `Set` and a `Map`                                                                                                                                                                                   | the same for the calls of the callback                                                         |
| the result that the callback of `flatMap` of an iterator gives                                                                                                                                                     | the same for the steps of each result                                                          |
| a `Set` that another `Set` reads, as in `mine.union(other)`                                                                                                                                                        | the same for the steps of its `keys()`                                                         |
| a length in the condition of a loop, such as `index < from.length`                                                                                                                                                 | it is never larger than at the read before                                                     |
| a number in a field in such a condition, such as `index < limits.maximum`                                                                                                                                          | it does not move away from the value that it is compared with                                  |
| a length that the round reads elsewhere                                                                                                                                                                            | it stays the same                                                                              |
| a text that is read, also in a [search](#a-search-that-goes-through-a-text)                                                                                                                                        | `typeof value === "string"`                                                                    |

An array whose iterator is the one of the library is copied by its index, which is faster than its iterator and reads the same elements. The limit is the largest length of an array, 2^32 - 1, when an object claims a larger size: the loop then ends, but late. The size of a typed array is limited by its buffer.

A list that the function makes itself and gives to nobody, a rest parameter and a literal need no check. In a pattern the value is named and copied before the pattern reads it. A pattern in the parameters, `([first, ...others]: readonly number[])`, is moved into a last parameter that no call can give, or to the start of the body, so that `length` of the function stays the same.

**Why this is enough.** The rounds are a number that falls by one and that no other code can reach, so the loop ends whatever this code does. That also covers an element that is deleted and added again, which the size of a `Set` does not show. A limit that may only move towards the index leaves the proof about the index as it is. The idea is the one of [termination as a contract](https://arxiv.org/abs/1808.02101), where a program checks while it runs that something falls; [ArrayList of Java](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/util/ArrayList.html) and [the enumerators of .NET](https://learn.microsoft.com/en-us/dotnet/api/system.collections.ienumerator.movenext) stop a loop over a changed list too. The checks of the types at the entry count in the same way, because they read fields as well.

**A text needs one question only.** No code can change a text, and [`typeof` gives `"string"` for nothing else](https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-typeof-operator-runtime-semantics-evaluation), also not for a `Proxy`. A typed array never gets longer than its buffer may get. An object behind one of these types has methods of its own, about which the proof knows nothing, so the loop stops with this error. A missing text, as in `text ?? ""`, is no error, and where the type also allows a list, the rounds are counted as for every list:

```text
[easter-proven-ts] the loop that reads text (src/untrue-texts.ts:9) was stopped: the value is not what its type says, so the loop may never end
```

**One value that is read twice is two answers.** An accessor or a `Proxy` can say `true` in the condition of a loop and `false` behind it. So a condition about a field, an element or a length that a round reads at two places counts for nothing in the proof of the end, unless both reads have the same text and share one check. That an element is there does not follow from the index and the length either, because other code can take it away. A limit without a check, such as `index < size(from)` or `index < limits[0]`, has no largest value for this proof.

**What stays `CP200`:** an iterator that is made before the loop when a round can run other code, `for await`, a pattern with a rest element behind which other code of the same declaration runs, such as `[first, ...others]` in front of a parameter with the default `Math.random()`, or whose own defaults contain an `await`, a `forEach` whose arguments contain an `await` or a `yield`, and a generator with a reader that the plugin cannot follow. A reader that stops and goes on later may add elements in between, and a check would stop a correct program.

**What is not covered:** other code that does not end by itself, and other code that replaces a function of the library.

- **A function of another program that does not return.** A `next`, a getter or a `forEach` with a loop without an end of its own never gives the control back, so no check of ours runs again. The same holds for a method that is called on such an object once, such as `values.concat(more)`.
- **An accessor of another program that calls the function again.** `visit(depth - 1, box)` ends, and a getter of `box` can call `visit(3, box)`. This is decided below: the endless work is that of the other program.
- **Another program that replaced a function of the library before our module was loaded.** This is decided below too. Where the program itself does it, also through `globalThis[name]`, the write is `CP200`.

#### Whose work is endless

The question for each case is whether a run that our program starts can be endless. The proof is one about our code under every behaviour of the callbacks that do return, as in [termination modulo callbacks](https://infoscience.epfl.ch/record/229918?ln=en) and [modular termination with callbacks](https://core.ac.uk/download/62920099.pdf).

**The accessor.** Trial in Node.js 26.15.1 with the emitted code of the function below, and with a getter that starts `visitLater(3, another)` at its second read, the one in the body:

```ts
export async function visitLater(depth: PositiveOrZeroInteger, box: Box): Promise<number> {
  if (depth === 0) {
    return 0;
  }
  await null;
  const count = box.count;
  return count + (await visitLater(depth - 1, box));
}
```

| Program                                                                           | Result                                                                                                                                                                                       |
| --------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `visit` without `await`, the getter calls it again                                | `RangeError: Maximum call stack size exceeded` after about 1,300 calls                                                                                                                       |
| `visitLater`, the getter starts one new run for each run                          | the run that our program started ended with 3 after 15 further runs; the chain went on until the trial stopped it at 2,000,000 runs, of which 1,999,985 had ended; a timer of 0 ms never ran |
| the other program alone: `const again = () => { Promise.resolve().then(again); }` | the same: 2,000,000 rounds, and the timer never ran                                                                                                                                          |

Every run of our function ends, also the first one, and its caller gets the result. What has no end is the row of new runs, and the getter starts each of them. The last row shows that this program needs nothing of ours for it: it can keep every timer waiting with one line. A check would have to stop a run because many others ran before it, and a server that calls the same function for each request looks the same. The issue asks that an endless loop and an endless recursion **of the checked program** do not compile, and here the recursion closes only through code that is not in it. When this code is in the program, the getter is an edge of the call graph and the recursion is `CP200`. So there is no check, and no message.

**The replaced library.** Trial with a replacement that is made before our module is loaded:

| Replaced                                           | `for...of` | `[...values]` | `values.forEach` | `Math.floor` in a loop |
| -------------------------------------------------- | ---------- | ------------- | ---------------- | ---------------------- |
| `Array.prototype[Symbol.iterator]`, without an end | stopped    | endless       | ends             | ends                   |
| `next` of the iterator of an array, without an end | stopped    | endless       | ends             | ends                   |
| `Math.floor` with an endless loop                  | ends       | ends          | ends             | endless                |
| `Array.prototype.forEach` with an endless loop     | ends       | ends          | endless          | ends                   |

`for...of` is stopped because its count uses only operators of the language. For the others there is no sound check: a program cannot tell a replaced function from the real one, because every function that it could ask, also `Function.prototype.toString`, can be replaced as well. [Hardened JavaScript](https://github.com/endojs/endo/blob/HEAD/packages/ses/README.md) therefore freezes the library before any other code runs, which only the one who starts the program can do ([the proposal](https://github.com/tc39/proposal-ses)). So this stays an assumption of the proof: **the library is the real one when our module is loaded.**

`for...in` over an object that gets fields while it is read ended in every run in Node.js, also when a setter added a field in each round: [ECMAScript](https://tc39.es/ecma262/multipage/ecmascript-language-statements-and-declarations.html#sec-enumerate-object-properties) does not guarantee that a new field is visited, and forbids to visit one name twice. It does not forbid an engine to visit every new one, so nothing proves this end for every engine.

### A run of the code itself

A generator and the code that reads it often depend on nothing from outside. Then the plugin runs both step by step, as JavaScript does, for at most 100,000 steps:

```mermaid
flowchart TD
  A["Run the function from its start, with every value that is known"] --> B{"Does a branch or a call need a value that is not known?"}
  B -->|yes| C["Stop: the other rules decide"]
  B -->|no| D{"What does the run show?"}
  D -->|"the reader leaves, or the source ends"| E(["Proven"])
  D -->|"a state that it had before comes back"| F(["CP100 with the values of the state"])
  D -->|"neither within the limit of steps"| C
```

**Why a state that comes back is a proof.** The state has everything that decides the next step: the variables of every open scope with the objects behind them, and how far each traversal is. The same state leads to the same steps, and so to the same state again. The run began at the start of the function and used no unknown value, so every call of the function gets there. Without this second half it is no proof, and the answer stays `CP200`.

So `for (const value of digits()) { if (value === 3) { break; } }` is proven, where `digits` counts from 0 to 9 and begins again, and with `value === 11` it is `CP100`. A generator without an end whose reader leaves by a counter of its own beside a condition from outside is `CP200` today, `numbers().take(1000)` in its place is proven.

## Repetition in asynchronous code

Code that starts itself again without a loop does not fill the stack, and each call ends. What decides is whether anything else gets its turn, and whether a `Promise` waits for its own successor.

| Form                                                                           | Result                                     | Why                                                                                                                                                                         |
| ------------------------------------------------------------------------------ | ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a timer whose callback starts the timer again                                  | proven                                     | each call ends, and other work runs in between                                                                                                                              |
| `queueMicrotask`, `process.nextTick` or `then` that starts itself              | needs a value that falls, like a recursion | the queue is emptied before anything else runs, and it never gets empty. In a trial of 200 ms it ran 1,598,553 rounds, and a timer of 10 ms did not run once                |
| an async function that waits for its own next call (`return f()`, `await f()`) | needs a value that falls                   | its `Promise` never settles                                                                                                                                                 |
| an async function that starts itself and does not wait (`void f()`)            | decided by what stands before the call     | without an `await` it is a recursion; behind one that waits only for microtasks it is the second row; behind a timer that this call made it is the first; otherwise `CP200` |

A `Promise` that was stored before may be settled already, and an `await` of a settled `Promise` waits only for microtasks. So only a timer that is made in the same round counts as one.

## Endless on purpose

The main loop of a server has no end, and no proof can give it one. It is written with `runForever` of `@easter-proven-ts/types`, which calls its callback, waits for it and does this again. The plugin does not prove that `runForever` ends. It proves the rest: every round ends, and every round lets other work run, because an `await` stands on every path that ends the round normally.

`runForever` is known by the digest of the library and not by its name, so a function of a project with the same name gets no exception. The round has to be written into the call. A wait counts as none only when it is proven to end with the microtasks: `await undefined`, `await Promise.resolve()`, a function whose own waits are of this kind. A `Promise` that was made in front of the rounds can be settled already, and nothing shows it; for it there is only the warning at the `await`.

An `await` is a border of the proof. Whether the `Promise` behind it settles is not proven yet, so each `await` gets the warning `CP201`, and the build does not fail for it.

## A loop that waits for something from outside

`while (!(await isReady())) {}`, reading until `done` and `for await` over a source from outside have no end that can be proven, because the input can be endless. No tool proves it. They are `CP200`, and the message shows the form that can be proven: a counter with a limit, and an `Error` behind it. `for await` over a generator of the project is judged like its `for...of`: the generator has to end.

## Code that the plugin does not read

A function of ECMAScript or of the platform ends when its specification says so, and the plugin has a list of them, each with its clause. The list also says whether the function runs code of the project: `sort` runs its comparator, `JSON.stringify` runs `toJSON`, `Promise.resolve` runs `then`, `setTimeout` runs its callback later. `JSON.stringify` and `structuredClone` read a whole tree, so what a `toJSON`, a replacer or a getter returns is read again; code that returns a new object of the same kind each time is an endless recursion inside of the library. `flat` needs a number for its depth when the type allows a list that holds itself. `dispatchEvent`, `abort`, `click` and `emit` are left out on purpose, because they run every listener before they return.

A function that is not in the list, and every function of a package that the project does not `exclude`, is `CP200`: its code can run for ever, and no declaration says it. Reading the JavaScript of packages is [#47](https://github.com/EggProject/easter-proven-ts/issues/47).

## What the proof does not cover

- **The depth of the stack.** A recursion that ends can still be too deep. The limit depends on the engine: the same recursion reached 12,524 levels, 6,328 with `--stack-size=500` and 25,528 with `--stack-size=2000`. ECMAScript states no limit.
- **The time.** `for (let index = 0; index < 9007199254740991; index++) {}` ends. With a thousand million rounds in a second that takes 104 days.
- **A regular expression that needs exponential time.** `/^(a+)+$/` on 28 letters `a` and a `!` took 2.4 seconds, and each further letter doubles the time.
- **A value that contains itself, where no walk proves anything about it.** The emitted check of a type follows the same fields as the type. For a value with a circle, in a function that does not walk it, and for a value that is deeper than the stack, this check ends with `RangeError: Maximum call stack size exceeded` and not with a `ContractViolation` ([#33](https://github.com/EggProject/easter-proven-ts/issues/33)). A function that walks the value gets [the check for a cycle](#what-the-emitted-check-does) in front of it.
- **The memory and the limits of an engine.** A `Set` in V8 throws an error after 16,777,216 elements, a text when it gets longer than about 2^29 letters. A loop that would end only by such an error counts as endless.

## Where it is in the code

| Part              | Code                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | Programs                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| loops             | [termination.go](../packages/plugin/go/analyze/termination.go), [terminationmeasures.go](../packages/plugin/go/analyze/terminationmeasures.go), [terminationlists.go](../packages/plugin/go/analyze/terminationlists.go), [terminationpositions.go](../packages/plugin/go/analyze/terminationpositions.go), [terminationexpressions.go](../packages/plugin/go/analyze/terminationexpressions.go), [terminationgrowth.go](../packages/plugin/go/analyze/terminationgrowth.go), [sharedvalues.go](../packages/plugin/go/analyze/sharedvalues.go), [collectionresults.go](../packages/plugin/go/analyze/collectionresults.go), [terminationholders.go](../packages/plugin/go/analyze/terminationholders.go), [terminationparameters.go](../packages/plugin/go/analyze/terminationparameters.go), [terminationclasses.go](../packages/plugin/go/analyze/terminationclasses.go), [terminationmade.go](../packages/plugin/go/analyze/terminationmade.go), [terminationinstances.go](../packages/plugin/go/analyze/terminationinstances.go), [terminationendless.go](../packages/plugin/go/analyze/terminationendless.go), [codewithoutcall.go](../packages/plugin/go/analyze/codewithoutcall.go) | [correct](../tests/fixtures/termination-loops-correct/src/main.ts), [wrong](../tests/fixtures/termination-loops-wrong/src/main.ts), [fields that run code](../tests/fixtures/termination-members-wrong/src/reads-and-writes.ts), [grouping](../tests/fixtures/termination-own-lists-correct/src/grouping-with-an-empty-list.ts), [a list of the module](../tests/fixtures/termination-own-lists-correct/src/a-list-of-the-module.ts), [lists in fields and records](../tests/fixtures/termination-shared-lists-correct/src/fields-of-elements.ts), [which are one list](../tests/fixtures/termination-shared-lists-wrong/src/one-list-in-a-field.ts), [a getter for another object](../tests/fixtures/termination-shared-lists-elsewhere/src/settings.ts), [fields of a class](../tests/fixtures/termination-own-fields-wrong/src/another-program-can-replace-a-private-method.ts), [searches](../tests/fixtures/termination-positions-correct/src/exec-in-a-for-loop.ts) |
| recursion         | [callgraph.go](../packages/plugin/go/analyze/callgraph.go), [recursion.go](../packages/plugin/go/analyze/recursion.go), [recursionmeasures.go](../packages/plugin/go/analyze/recursionmeasures.go), [recursionreports.go](../packages/plugin/go/analyze/recursionreports.go), [endingfunctions.go](../packages/plugin/go/analyze/endingfunctions.go), [callgraphtrees.go](../packages/plugin/go/analyze/callgraphtrees.go)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | [correct](../tests/fixtures/termination-recursion-correct/src/mutual-falling.ts), [wrong](../tests/fixtures/termination-recursion-wrong/src/swing.ts), [hidden calls](../tests/fixtures/termination-recursion-hidden/src/getter-recursion.ts), [undecided](../tests/fixtures/termination-recursion-undecided/src/cyclic-tree.ts)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| walks along parts | [structures.go](../packages/plugin/go/analyze/structures.go), [structuresteps.go](../packages/plugin/go/analyze/structuresteps.go), [structurewrites.go](../packages/plugin/go/analyze/structurewrites.go), [structurelists.go](../packages/plugin/go/analyze/structurelists.go), [structurevalues.go](../packages/plugin/go/analyze/structurevalues.go), [structurenames.go](../packages/plugin/go/analyze/structurenames.go), [structureobligations.go](../packages/plugin/go/analyze/structureobligations.go), [structurerecursion.go](../packages/plugin/go/analyze/structurerecursion.go), [structurecallers.go](../packages/plugin/go/analyze/structurecallers.go), [structureloops.go](../packages/plugin/go/analyze/structureloops.go), [structurechecks.go](../packages/plugin/go/analyze/structurechecks.go)                                                                                                                                                                                                                                                                                                                                                                     | [correct](../tests/fixtures/termination-cycles-correct/src/recursion.ts), [loops](../tests/fixtures/termination-cycles-correct/src/loops.ts), [wrong callers](../tests/fixtures/termination-cycles-wrong/src/callers.ts), [wrong walks](../tests/fixtures/termination-cycles-wrong/src/walks.ts), [programs that close a cycle](../packages/plugin/go/analyze/testdata/walks-that-may-not-end.txt)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| traversal         | [traversal.go](../packages/plugin/go/analyze/traversal.go), [traversalgrowth.go](../packages/plugin/go/analyze/traversalgrowth.go), [traversalmentions.go](../packages/plugin/go/analyze/traversalmentions.go), [generators.go](../packages/plugin/go/analyze/generators.go), [traversalruns.go](../packages/plugin/go/analyze/traversalruns.go)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | [correct](../tests/fixtures/termination-generators-proven/src/readers.ts), [wrong](../tests/fixtures/termination-generators-wrong/src/readers.ts), [collections that grow](../tests/fixtures/termination-traversal-wrong/src/growing-collections.ts)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| asynchronous code | [callgraphturns.go](../packages/plugin/go/analyze/callgraphturns.go), [settling.go](../packages/plugin/go/analyze/settling.go)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | [correct](../tests/fixtures/termination-recursion-async-correct/src/timer-self.ts), [wrong](../tests/fixtures/termination-recursion-async-wrong/src/microtask-self.ts), [the warnings](../tests/fixtures/termination-await-warnings/src/main.ts)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `runForever`      | [foreverrules.go](../packages/plugin/go/analyze/foreverrules.go), [the library](../packages/types/index.mjs)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | [rounds](../tests/fixtures/termination-run-forever-rules/src/silent-rounds.ts), [a run](../tests/fixtures/termination-run-forever-runtime/expect.json)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |

## What was tried and does not work

| Idea                                                                           | Why it is wrong                                                                     |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------- |
| The bound of a length as a hypothesis, or a rising index alone                 | every loop that fills the list it reads would be proven                             |
| A measure of its own for each call or for each path                            | `swing` would be proven                                                             |
| The size of a `Set` as the limit of its traversal                              | delete and add again keeps the size                                                 |
| Reading the call graph from the types                                          | `any`, a cast and a stored closure hide a call                                      |
| `readonly` in the type as a proof that a value has no cycle                    | the object has another name that may write, and a list is put into it later         |
| The same arguments as a proof that a recursion is endless                      | `drain` ends                                                                        |
| `===` for a round that changes nothing                                         | `0` and `-0` are equal and lead to different paths                                  |
| A `CP100` as soon as the entry of a loop is satisfiable                        | the result of a call is known only by its type, so the path may never run           |
| Two lists whose types share no value are two lists                             | an empty `never[]` is a value of both types, a narrowing and `any` hide the rest    |
| Every value that other code has handed out as itself in the points-to analysis | 166 small files of attacks needed more than 12 GB; one value stands for all of them |

## Sources

Each claim about something outside this repository rests on the first source and is confirmed by the others.

| Claim                                                                                                                                                            | Sources                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Float64 has 18,437,736,874,454,810,627 different values as a JavaScript number, and a `bigint` can be of any size                                                | [ECMA-262, the Number type and the BigInt type](https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-ecmascript-language-types-number-type), [MDN on the largest safe integer](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Number/MAX_SAFE_INTEGER), [MDN on BigInt](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/BigInt)     |
| The end of a floating-point loop is decided with its rounding: `* 0.1` ends, `* 0.9` does not, `- 1` does not for a large number                                 | [Chen and others, 2018](https://ora.ox.ac.uk/objects/uuid:cd7de2f3-92df-43b3-af8b-7fad50688894/files/mfd7f1c435bbfe9b1f102c57dee3bd1e9), [David, Kroening, Lewis, 2015](https://arxiv.org/pdf/1410.5089), [Maurica, Mesnard, Payet, slides of 2018](https://raim2018.sciencesconf.org/data/pages/raim_maurica.pdf)                                                                                                            |
| The size-change principle                                                                                                                                        | [Lee, Jones, Ben-Amram, 2001](https://khoury.northeastern.edu/~pete/courses/Formal-methods/2008-Fall/readings/lee01sizechange.pdf), [Nguyễn and others, 2019](https://arxiv.org/pdf/1808.02101), [Jones, Bohr, 2008](https://ar5iv.labs.arxiv.org/html/0801.0882)                                                                                                                                                             |
| A loop never ends exactly when a set of states exists that is reached and never left                                                                             | [Nimkar, 2015](https://discovery.ucl.ac.uk/id/eprint/1469424/1/thesis.pdf), [Fuhs, 2014](https://cs.utexas.edu/~hunt/FMCAD/FMCAD14/slides/fuhs-fmcad2014.pdf), [David, Kroening, Lewis, 2015](https://arxiv.org/pdf/1410.5089)                                                                                                                                                                                                |
| Call graphs of JavaScript that follow fields by name are incomplete                                                                                              | [Antal and others, 2024](https://arxiv.org/html/2405.07206v1), [Laursen, Xu, Møller, 2024](https://www.cs.au.dk/~amoeller/papers/approx/paper.pdf), [the text of js-callgraph](https://raw.githubusercontent.com/Persper/js-callgraph/master/README.md)                                                                                                                                                                       |
| The iterator of an array reads the length in each step; an element of a `Set` that is added again is visited again                                               | [ECMA-262, array iterators](https://tc39.es/ecma262/multipage/indexed-collections.html#sec-%25arrayiteratorprototype%25.next), [ECMA-262, Set.prototype.forEach](https://tc39.es/ecma262/multipage/keyed-collections.html#sec-set.prototype.foreach), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Set/forEach)                                                                     |
| An endless generator is right when each of its steps ends, and `filter` does not keep that                                                                       | [Rocq](https://rocq-prover.org/refman/language/core/coinductive.html), [Agda](https://agda.readthedocs.io/en/stable/language/coinduction.html), [Dafny, iterators](https://dafny.org/dafny/DafnyRef/DafnyRef)                                                                                                                                                                                                                 |
| Microtasks run before anything else, so one that starts itself stops all other work                                                                              | [HTML standard](https://html.spec.whatwg.org/multipage/webappapis.html#perform-a-microtask-checkpoint), [MDN](https://developer.mozilla.org/en-US/docs/Web/API/HTML_DOM_API/Microtask_guide), [Node.js](https://nodejs.org/api/process.html#processnexttickcallback-args)                                                                                                                                                     |
| The listeners of an event run inside the call that raises it                                                                                                     | [MDN](https://developer.mozilla.org/en-US/docs/Web/API/EventTarget/dispatchEvent), [Node.js](https://nodejs.org/api/events.html), [DOM standard](https://dom.spec.whatwg.org/)                                                                                                                                                                                                                                                |
| Work that reads from outside cannot be proven to end                                                                                                             | [Lean](https://lean-lang.org/functional_programming_in_lean/Hello___-World___/Worked-Example___--cat/), [Dafny](https://dafny.org/dafny/OnlineTutorial/Termination), [F*](https://fstar-lang.org/tutorial/book/part4/part4_div.html)                                                                                                                                                                                          |
| A function that throws has ended                                                                                                                                 | [JML](https://www.cs.ucf.edu/~leavens/JML/jmlrefman/jmlrefman_9.html), [KeY](https://formal.kastel.kit.edu/biblio/projects/key/chapter8.pdf), [Koka](https://koka-lang.github.io/koka/doc/book.html)                                                                                                                                                                                                                          |
| A read of a field runs its getter only, a plain write its setter only, and `+=`, `??=` and `++` run both                                                         | [ECMA-262, OrdinaryGet](https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinaryget), [ECMA-262, assignment operators](https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-assignment-operators-runtime-semantics-evaluation), [javascript.info](https://javascript.info/property-accessors), [V8 on logical assignment](https://v8.dev/features/logical-assignment) |
| A copy of an object, `{ ...box }`, runs the getters that the object itself has                                                                                   | [ECMA-262, CopyDataProperties](https://tc39.es/ecma262/multipage/abstract-operations.html#sec-copydataproperties), [MDN on spread syntax](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Operators/Spread_syntax), a run of ours                                                                                                                                                                           |
| The fields of the base class get their values first, then its constructor runs, then the fields and the constructor of the class                                 | [ECMA-262, InitializeInstanceElements](https://tc39.es/ecma262/multipage/abstract-operations.html#sec-initializeinstanceelements), [TypeScript handbook](https://www.typescriptlang.org/docs/handbook/2/classes.html#initialization-order), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Classes/Public_class_fields)                                                                              |
| `new Set(values)` calls the method `add` of the new object for each element, also one of a class that extends `Set`                                              | [ECMA-262, Set](https://tc39.es/ecma262/multipage/keyed-collections.html#sec-set-iterable), [Test262](https://github.com/tc39/test262/blob/main/test/built-ins/Set/set-iterable-calls-add.js), a run of ours                                                                                                                                                                                                                  |
| An async function runs in its call until its first `await`                                                                                                       | [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Statements/async_function), [V8](https://v8.dev/blog/fast-async), a run of ours                                                                                                                                                                                                                                                                       |
| The end of an async function and an `await` read `then` of a value at once, before other code runs                                                               | [ECMA-262, promise resolve functions](https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-resolve-functions), [Promises/A+](https://promisesaplus.com/), [a test of Firefox](https://searchfox.org/firefox-main/source/js/src/jit-test/tests/promise/safe-resolve-parameter-pref-off.js)                                                                                                           |
| Only the class can reach a member with `#`; `private` is a rule of the type checker, and `object["name"]` goes around it                                         | [TypeScript 3.8](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-3-8.html#ecmascript-private-fields), [an issue of TypeScript](https://github.com/microsoft/TypeScript/issues/37206), [Sonar](https://community.sonarsource.com/t/private-keyword-vs-in-typescript/136514)                                                                                                                              |
| `exec` with the flag `g` or `y` begins at `lastIndex`, and a match of the empty text does not move it                                                            | [ECMA-262, RegExpBuiltinExec](https://tc39.es/ecma262/multipage/text-processing.html#sec-regexpbuiltinexec), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/RegExp/exec), [Mozilla, bug 225094](https://bugzilla.mozilla.org/show_bug.cgi?id=225094), a run of ours with 217,782 random expressions                                                                                   |
| `indexOf` finds the empty text at every start, and another text only from the start on                                                                           | [ECMA-262, String.prototype.indexOf](https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.indexof), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/String/indexOf), [es-abstract](https://chromium.googlesource.com/devtools/devtools-frontend/+/HEAD/node_modules/es-abstract/2022/StringIndexOf.js)                                                          |
| `typeof` gives `"string"` for a text only, not for an object and not for a `Proxy`                                                                               | [ECMA-262, typeof](https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-typeof-operator-runtime-semantics-evaluation), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Operators/typeof), [javascript.info, a Proxy is an object](https://javascript.info/proxy)                                                                                                                |
| `Math` and every other function and object of the global object can be replaced                                                                                  | [ECMA-262, standard built-in objects](https://tc39.es/ecma262/multipage/ecmascript-standard-built-in-objects.html#sec-ecmascript-standard-built-in-objects), [test262](https://github.com/tc39/test262/blob/main/test/built-ins/Math/prop-desc.js), [Node.js](https://github.com/nodejs/node/blob/main/doc/contributing/primordials.md)                                                                                       |
| `for...in` visits a name at most once, and an engine need not visit a new field; V8 collects the names first                                                     | [ECMA-262, EnumerateObjectProperties](https://tc39.es/ecma262/multipage/ecmascript-language-statements-and-declarations.html#sec-enumerate-object-properties), [V8](https://v8.dev/blog/fast-for-in), [MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Statements/for...in)                                                                                                                            |
| A generator may start itself again behind an element: each step gives one before the next call                                                                   | [Rocq, guarded calls](https://rocq-prover.org/refman/language/core/coinductive.html), [Danielsson, Beating the Productivity Checker](https://arxiv.org/pdf/1012.4898), [MDN, yield*](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Operators/yield*); that the rule for streams holds for the generators of JavaScript is our own argument                                                                |
| Whether a value has a cycle is found by a reachability analysis of the whole program, and a walk over a value without one ends by the length of its longest path | [Genaim, Zanardini, 2012](https://arxiv.org/abs/1206.2188), and over single fields [2013](https://arxiv.org/abs/1306.6526), [Spoto, Mesnard, Payet, 2010](https://iris.univr.it/bitstream/11562/332031/1/toplas2010.pdf), [Brockschmidt and others, 2012](https://verify.rwth-aachen.de/otto/papers/JBC-Cyclic_report.pdf)                                                                                                    |
| The order of finite multisets over an order without an endless way down has none either                                                                          | [Dershowitz, Manna, 1979](https://link.springer.com/chapter/10.1007/3-540-09510-1_15), [Paulson, 2022](https://lawrencecpaulson.github.io/2022/10/26/Multiset-Ordering.html), [Wikipedia](https://en.wikipedia.org/wiki/Dershowitz%E2%80%93Manna_ordering)                                                                                                                                                                    |
| The depth of the stack is no part of the language                                                                                                                | [Node.js, January 2026](https://nodejs.org/en/blog/vulnerability/january-2026-dos-mitigation-async-hooks), [Stainless](https://epfl-lara.github.io/stainless/limitations.html), a run of ours with three sizes of the stack                                                                                                                                                                                                   |
| A regular expression can need exponential time                                                                                                                   | [OWASP](https://community.owasp.org/attacks/Regular_expression_Denial_of_Service_-_ReDoS), a run of ours with 20, 24 and 28 letters                                                                                                                                                                                                                                                                                           |
| Types prove that two references differ only in a language whose types cannot lie, and code that is not seen has to be added                                      | [Diwan, McKinley, Moss, Type-Based Alias Analysis](https://people.cs.umass.edu/~moss/papers/pldi-1998-tbaa.pdf), [Cornell, CS 6120](https://www.cs.cornell.edu/courses/cs6120/2019fa/blog/tbaa), [Averroes, a stand-in for the library](https://plg.uwaterloo.ca/~olhotak/pubs/ecoop13.pdf)                                                                                                                                   |
| A points-to analysis of a part of a program gives what comes from outside an object of its own, and marks what is handed out                                     | [PIP, an analysis of incomplete programs](https://haavakro.folk.ntnu.no/pip2026/Krogstie-PIP-CGO2026-preprint.pdf), [Averroes](https://plg.uwaterloo.ca/~olhotak/pubs/ecoop13.pdf), [checks at run time where code is missing](https://arxiv.org/abs/1711.03436); one object for each way, and the count in the loop for the rest, are our own                                                                                |
