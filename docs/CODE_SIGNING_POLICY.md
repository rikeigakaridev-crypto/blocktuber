# Code signing policy

BlockTuber's Windows executables (`blocktuber.exe` and `blocktuber-keyboard.exe`) are planned to be signed with free code signing for open source projects.

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)

> Status: the application to SignPath Foundation is in progress. Releases published before approval are **not signed**. Signed releases will be noted on the release page.

## Team roles

This project is maintained by a single person.

- Committers and reviewers: [rikeigakaridev-crypto](https://github.com/rikeigakaridev-crypto) (shin_rikeigakari)
- Approvers: [rikeigakaridev-crypto](https://github.com/rikeigakaridev-crypto) (shin_rikeigakari)

Changes proposed by anyone else (for example, pull requests) are reviewed by the maintainer before they are merged. Every release is approved manually before it is signed.

## How the binaries are built

All executables are built from the source code in this repository by GitHub Actions ([.github/workflows/build.yml](../.github/workflows/build.yml)) when a version tag is pushed. No binary is built or uploaded by hand.

## Privacy policy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

BlockTuber communicates only inside the user's PC (`127.0.0.1`), between the helper app and the OBS browser source / settings page. It does not connect to the internet.

- `blocktuber.exe` reads mouse movement, the cursor position while the cursor is visible, and mouse button presses (only while "swing the arm on click" is enabled). It does not read the keyboard at all.
- `blocktuber-keyboard.exe` additionally reads whether the keys the user enabled in the settings (W/A/S/D, Space, and one crouch key: Shift or Ctrl) are pressed. All other keys are discarded immediately. Nothing is recorded, stored, or sent outside the PC. If all keyboard options are off, it does not read the keyboard at all.

Settings are saved only on the user's PC (`%AppData%\BlockTuber`).

## Uninstallation

BlockTuber is not installed. Delete the executable and the folder `%AppData%\BlockTuber` to remove it completely (see the README).
