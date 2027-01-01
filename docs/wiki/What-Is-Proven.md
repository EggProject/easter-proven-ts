What a green build shows, what it does not show, and where the known defects are listed.

## A green build

For every function, callback, field initializer and the top level of every module, no input of the declared types makes one of these values break its condition: a returned value, an argument, a value stored in a variable, a field or an element whose type has a condition.

Every value that is thrown is an `Error` or an object of a class that extends it, see [Throw only an Error](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#throw-only-an-error). A function with a type predicate, `value is PositiveNumber` or `asserts value is PositiveNumber`, returns only when its body has proven what it promises.

A function that is given to another function type keeps the conditions of that type: it returns what the type promises and asks for no more than the type passes. This holds for a method that overrides or implements another one too, see [A function does not fit its type](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#a-function-does-not-fit-its-type).

An element such as `<Price amount={1} />` is a call of `Price`: its attributes and its children fulfil the types of the properties, for a function, a class and a component that comes as a value, see [Use it in your project](https://github.com/EggProject/easter-proven-ts/wiki/Use-It-in-Your-Project#code-that-the-frameworks-ask-for).

It does not show:

- that the condition is the one you need. A function that returns `0` for every input is a proven `PositiveOrZeroNumber`. Tests stay necessary.
- that a function ends. The condition of a value after an endless loop counts as proven.
- which `Error` is thrown, and by which call. A path that throws only ends.
- a change of an object by code the plugin does not see: a package, plain JavaScript that kept a reference, or a variable of the module that holds the same object. The next check at run time finds a broken value.
- the attributes of an element with the name of a tag, such as `<input value={...} />` ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)).
- that a declaration file of an installed package is right. The plugin compares only [a number, a text or a boolean that a function gives](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#the-javascript-of-a-package) with the JavaScript, and refuses the ones that it cannot decide. It believes the rest, such as an object that a function gives, also for a folder that somebody wrote into `node_modules`.
- that a value in a declaration file for another kind of file, such as `styles.d.css.ts`, has the declared type ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). Nothing compares the two, and a guard such as `value >= 0` also accepts the text `"5"`, see [A declaration file of the project](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-declaration-file-of-the-project).
- that the module which runs is the one TypeScript reads, with which the plugin proves. A setting such as `paths` can make another one run, see [Another module runs](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#another-module-runs).
- anything about [the wrong programs that pass](#wrong-programs-that-pass) and [the ones that only the emitted check stops](#found-only-at-run-time).

## Wrong programs that pass

In some forms the build passes and no runtime check stops a wrong value. The known forms that a probe shows are rows with the status SILENT in the lists that [docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to, with the program that shows each and the issue that repairs it. Not every known form has a row, so look for the construct in these lists and in [the open issues](https://github.com/EggProject/easter-proven-ts/issues) before you rely on the plugin.

A related form, such as another method or another place for the same expression, can behave in the same way. Two things hold in a form you are not sure about:

- State the condition as the type of a named parameter or as the return type of a function. There the emitted check [stops a wrong number or string at run time](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/plain-calls.ts), also when the plugin missed it at build time. This holds for a condition type itself, for an object type of the project and for arrays of them, not for the types that these rows name.
- Put the value into a `const`, [test it and `throw`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/plain-calls.ts) before you use it. The test runs in JavaScript, whatever the plugin knows.

## Correct programs that fail

`CP100` normally means wrong code. In some forms the code is correct and the plugin is wrong: it reports `CP100` or `CP403`, or stops with a Go `panic`. The known forms that a probe shows are rows with the status BUG in the lists that [docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to, with the program that shows each and the issue that repairs it. Not every known form has a row, so look in [the open issues](https://github.com/EggProject/easter-proven-ts/issues) too.

For a `CP100` on correct code, try a `const` that holds the value and is tested right before the `return`, then [a `for` loop in place of the callback](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/guarded-forms.ts). If neither passes, leave the build red and report the code, the message and what you tried; [Contributing](https://github.com/EggProject/easter-proven-ts/wiki/Contributing) has the steps.

## Found only at run time

The build passes, and the emitted check stops the wrong value where it is returned or passed as a declared type. The same wrong value that reaches no such place, for example one stored in a field, passes at run time too. These forms have the status RUNTIME-ONLY in the lists that [docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to. Where the plugin can learn to find the error in the build, the row names the issue. For three kinds of code only a check at run time is possible, because the build does not see the code or the caller:

- [A declared function](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-calls/src/ambient-result.ts), whose result can be of another type than declared.
- Code built with [`new Function`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-calls-from-text/src/function-constructor.ts).
- A caller in plain JavaScript that gives a wrong value: [constructor arguments](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-classes-and-async/src/constructor-entry.ts), [the arguments of an overload](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-calls/src/overload-entry.ts), [`Map` entries](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-objects/src/map-entry.ts), [tuples](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-types/src/tuple-entry.ts), and parameters of the types [`bigint`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-types/src/bigint-parameter.ts), [`{}`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-types/src/empty-object-type.ts), [`object`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-types/src/object-keyword.ts) and [`symbol`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-runtime-only-types/src/symbol-type.ts).

## Every construct

[docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to the lists, one per topic, of the constructs with their status, their probe and, for a known defect, its issue. A test compares each row with the result of its probe. [The elements of the language](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage-elements.md) names the probe of every kind of syntax the TypeScript parser knows and of every object and method that ECMAScript builds in, as the installed Node.js has them, or the reason why it has none; [a test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/elements.test.mjs) fails when one is missing. Two constructs together can behave otherwise than each of them alone.

A construct with the status `CP200` is no risk for the program, because the build fails. [Reading an error](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp200) has the forms that pass.
