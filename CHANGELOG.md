# Changelog

This file ends at 0.2.3. The [releases on GitHub](https://github.com/EggProject/easter-proven-ts/releases) list every version, also those published after it.

## [0.2.3](https://github.com/EggProject/easter-proven-ts/compare/v0.2.2...v0.2.3) (2026-12-24)


### Bug Fixes

* **plugin:** close the inner check before the outer one ([#95](https://github.com/EggProject/easter-proven-ts/issues/95)) ([94fd37f](https://github.com/EggProject/easter-proven-ts/commit/94fd37ffc277c7e0260537905e9941c5f8ca3a2f))

## [0.2.2](https://github.com/EggProject/easter-proven-ts/compare/v0.2.1...v0.2.2) (2026-12-24)


### Bug Fixes

* **smt:** prove and check text as JavaScript reads it ([#70](https://github.com/EggProject/easter-proven-ts/issues/70)) ([b177b0a](https://github.com/EggProject/easter-proven-ts/commit/b177b0a95d61f33818e5ad23f4234a3a45f432ef))

## [0.2.1](https://github.com/EggProject/easter-proven-ts/compare/v0.2.0...v0.2.1) (2026-12-24)


### Bug Fixes

* **plugin:** run no program while no verified z3 exists ([c621f51](https://github.com/EggProject/easter-proven-ts/commit/c621f51fd66320dc8042edc1fbc1110c630a3b07)), refs [#46](https://github.com/EggProject/easter-proven-ts/issues/46)

## [0.2.0](https://github.com/EggProject/easter-proven-ts/compare/v0.1.1...v0.2.0) (2026-12-23)


### ⚠ BREAKING CHANGES

* **types:** the types with an abbreviated or a negated name are gone, without an alias, and a PositiveInteger is at most 9007199254740991.

### Features

* **types:** name eight number types without abbreviation ([#52](https://github.com/EggProject/easter-proven-ts/issues/52)) ([235da55](https://github.com/EggProject/easter-proven-ts/commit/235da55aef7b0b63714c1f8fa615ad3c73c65ee5))

## [0.1.1](https://github.com/EggProject/easter-proven-ts/compare/v0.1.0...v0.1.1) (2026-12-23)


### Bug Fixes

* **plugin:** state Node.js 26.15.1, the version the plugin is tested with, as the lowest one ([ab65591](https://github.com/EggProject/easter-proven-ts/commit/ab65591c5118f6271986ee9eb768ab4909cdf838)), refs [#29](https://github.com/EggProject/easter-proven-ts/issues/29)

## 0.1.0 (2026-12-23)


### Features

* check declared parameter and return types again at run time, in the emitted JavaScript; `docs/coverage.md` lists known gaps ([5fe3d98](https://github.com/EggProject/easter-proven-ts/commit/5fe3d988fc2356a02e665096bf86b9208f93648d))
* follow contracts through objects, classes, arrays, returned promises, loops, `reduce` and sorting; `docs/coverage.md` lists known gaps ([5fe3d98](https://github.com/EggProject/easter-proven-ts/commit/5fe3d988fc2356a02e665096bf86b9208f93648d))
* prove contracts of return values, arguments, variables and fields at build time with z3; a disproof stops the build with a counterexample, and `docs/coverage.md` lists known gaps ([5fe3d98](https://github.com/EggProject/easter-proven-ts/commit/5fe3d988fc2356a02e665096bf86b9208f93648d))
* run z3 5.5.0 from a package for each platform (Linux, macOS, Windows), and only when its SHA-256 is the pinned one ([5fe3d98](https://github.com/EggProject/easter-proven-ts/commit/5fe3d988fc2356a02e665096bf86b9208f93648d))
* track ownership, and stop the build on a use after a move or a second holder of a mutable object; `README.md` lists what is not covered ([5fe3d98](https://github.com/EggProject/easter-proven-ts/commit/5fe3d988fc2356a02e665096bf86b9208f93648d))
