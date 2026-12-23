# Changelog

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
