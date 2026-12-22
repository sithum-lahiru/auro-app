# Solar icons

The console's icons are from Solar's Bold Duotone set, by 480 Design, under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The licence allows commercial use, and asks for this credit and a note of what changed. Keep both, and the credit at the top of the paths file.

| Field | Value |
|---|---|
| Set | <https://www.streamlinehq.com/icons/solar-bold-duotone> |
| Author's file | <https://www.figma.com/community/file/1166831539721848736> |
| Copied from | `@iconify-json/solar` `1.2.18`, on npm |
| Paths | `console/src/shared/components/ui/solar-paths.ts` |

**Changed:** the colours, and nothing you can see in the shapes. Solar draws its second tone at half strength; the console draws it in `--color-duotone`, a greyish purple. Circles are written as paths, so every icon is a list of paths.

To add an icon, copy its `-bold-duotone` paths from that package into the paths file, and name it in `Icon.tsx`.
