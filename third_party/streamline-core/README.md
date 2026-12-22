# Streamline Core Solid icons

The console's icons are from Core Solid, by Streamline. **Most of that set is paid for.** The console uses only icons from the 1,000 that Streamline publishes free, under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The licence allows commercial use, and asks for this credit and a note of what changed. Keep both, and the credit at the top of the paths file.

| Field | Value |
|---|---|
| Set | <https://www.streamlinehq.com/icons/core-solid> |
| Free icons | <https://github.com/webalys-hq/streamline-vectors> |
| Copied from | `@iconify-json/streamline` `1.2.5`, on npm |
| Paths | `console/src/shared/components/ui/core-paths.ts` |

**Changed:** nothing you can see. Circles are written as paths, so every icon is a list of paths.

To add an icon, copy its `-solid` paths from that package into the paths file, and name it in `Icon.tsx`. If the package doesn't have it, it isn't free: don't copy or redraw it from Streamline's website without a paid licence.
