All eight issues are open as #209–#216.
I’ll link them from the repository plan and make the distinction between creating an empty schema and importing a playable world explicit.

    ✓ Documenting migration boundaries and phase dependencies
    ✓ Documented plan and verified eight issues

Documented the Laravel Go integration plan and created all eight GitHub issues, assigned to you and labeled enhancement.

| Batch | Issue                                                                                                | Depends on |
| ----: | ---------------------------------------------------------------------------------------------------- | ---------- |
|     1 | [#209 Move the engine into internal/engine](https://github.com/mdhender/cairnage/issues/209)         | None       |
|     2 | [#210 Extract the shared SQLite schema](https://github.com/mdhender/cairnage/issues/210)             | #209       |
|     3 | [#211 Install Laravel Go](https://github.com/mdhender/cairnage/issues/211)                           | #209       |
|     4 | [#212 Isolate the application database](https://github.com/mdhender/cairnage/issues/212)             | #211       |
|     5 | [#213 Implement independent game migrations](https://github.com/mdhender/cairnage/issues/213)        | #210–212   |
|     6 | [#214 Add game management commands](https://github.com/mdhender/cairnage/issues/214)                 | #213       |
|     7 | [#215 Verify engine integration and game isolation](https://github.com/mdhender/cairnage/issues/215) | #214       |
|     8 | [#216 Adopt existing historical worlds](https://github.com/mdhender/cairnage/issues/216)             | #215       |

Each issue includes its scope, dependencies, and acceptance criteria.
The plan records our decision to keep one independent SQLite database per game, preserve the standalone engine, and maintain separate migration histories.

The issues are live on GitHub.
The documentation is local and uncommitted.
No engine code or databases have changed.
