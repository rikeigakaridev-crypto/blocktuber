# BlockTuber

English | [日本語](README.md)

**BlockTuber turns a single Minecraft skin image into a full-body character that moves like a VTuber on your stream.**
You add it to your stream with an OBS "Browser" source. For Windows 10 / 11.

<p align="center"><img src="docs/images/demo.webp" alt="The character on the left side of the game screen turns its face to follow the mouse" width="800"></p>

**[⬇ Download (latest)](../../releases/latest)**

> NOT AN OFFICIAL MINECRAFT PRODUCT. NOT APPROVED BY OR ASSOCIATED WITH MOJANG OR MICROSOFT.

## Features

- **Follow mouse**: the character turns its face in the direction you move the mouse and looks forward again when the mouse stops. When the cursor is visible (for example in menus), it looks toward the cursor.
- **Auto**: moves without the mouse, looking around now and then. In Follow mouse mode, it switches to auto motion after the mouse stays still for 3 seconds, and goes back to following as soon as you move the mouse.
- **Blinking**: in the "Blinking" section of the settings screen, paint the eyebrow and eye cells on the enlarged face, and the character blinks automatically. You can choose the interval and the closing style (eyebrows come down over the eyes / closing from top and bottom).
- **Idle sway**: the arms sway gently. You can change the strength or turn it off.
- **Swing an arm on click**: when you click the mouse, the character swings an arm (left click: big swing, right click: small swing). You can choose the right or left arm. It keeps swinging while you hold the button. Off by default; turn it on in the settings.
- **Sleep mode**: in Follow mouse mode, if you don't move the mouse for a while (60 seconds by default), the character nods off. "Zzz" appears above its head, and its eyes close if blinking is set up. Move the mouse to wake it up.
- Appearance: position, size, facing and angle, arm width (Classic / Slim), showing the second layer (hat / jacket) and making it 3D, shading, and more. Settings are saved automatically.
- **Move with the keyboard** (keyboard version `blocktuber-keyboard.exe` only): walk with W / A / S / D (holding A or D turns the character slightly), jump with Space, crouch (Shift by default; you can change it to any key or a mouse side button). Walking while crouching is slow. Each can be turned on or off separately, and all are off by default.
- The background is transparent, so you can place the character directly over your game screen.
- **Language**: switch the screen between Japanese and English (🌐 at the top right of the settings screen). You can add other languages with a language file (see [Adding a language](#adding-a-language)).

There is no mouth movement.

| On stream | Settings screen |
| --- | --- |
| <img src="docs/images/stream.jpg" alt="A stream screen with the character over the left side of the game" width="420"> | <img src="docs/images/settings.png" alt="The settings screen with a preview and setting items" width="420"> |

The settings screen in the image is in Japanese. Choose English with 🌐 at the top right.

## Privacy and safety

- The standard version (`blocktuber.exe`) reads **only the mouse movement, the cursor position while the cursor is visible, and how many times a mouse button was pressed and whether it is held down (only while "Swing an arm on click" is on)**. **It never reads the keyboard.**
- The keyboard version (`blocktuber-keyboard.exe`) additionally reads **only whether the kinds of keys you turned on in the settings are pressed** (W / A / S / D, Space, and one crouch key you chose; if you chose a mouse side button, that button). All other keys are discarded right away, and nothing is recorded, saved, or sent. If all keyboard options are off, it does not read the keyboard at all.
- Communication happens **only inside your PC** (`127.0.0.1`). It does not connect to the internet, and it does not accept connections from other websites.
- **It has been tested only with Minecraft: Java Edition.** It may work with other games, but the behavior may differ.

### Before using the keyboard version

The keyboard version (`blocktuber-keyboard.exe`) **reads key presses while you are using other apps**. It only reads whether certain keys are pressed, but technically this works the same way as malware that steals what you type (keyloggers). Because of this:

- **Antivirus software may flag it as suspicious**, especially since it is an unsigned app made by an individual. The source code is public in this repository, so you can check what it does.
- **Some games' anti-cheat systems may suspect cheating.** BlockTuber does not send input to games or read game data, but some anti-cheat systems dislike apps that read key presses. Do not use it in online games with strong anti-cheat.
- **If you submit speedrun records, using an app that reads key presses may cause your submission to be rejected.** Check the rules of where you submit.

If you are worried or unsure, use the **standard version (`blocktuber.exe`)**, which never reads the keyboard.

## Download and start

1. From the [releases page](../../releases/latest), download **one** of the following and put it in any folder (no installation needed).
   - **blocktuber.exe**: the standard version. It never reads the keyboard. **If unsure, choose this one.**
   - **blocktuber-keyboard.exe**: the version you can move with the keyboard (walk, jump, crouch). Read "[Before using the keyboard version](#before-using-the-keyboard-version)" first.
2. Double-click the exe to start it.
   - If you see "**Windows protected your PC**", click "**More info**" → "**Run anyway**". This appears because the app is made by an individual and has no code signature (publisher certificate).
3. A window opens with the settings screen. Load your skin image (64×64 PNG; the old 64×32 format and high-resolution 128×128 also work) with "Choose a PNG file", then adjust the appearance and position.
4. **Closing this window quits BlockTuber.** Keep it open while streaming (minimizing is fine).

## Setting up OBS

1. **Start BlockTuber before OBS.**
2. In OBS, click "+" under "Sources" → "**Browser**", give it a name, and click "OK".
3. Set the following and click "OK".
   - URL: `http://127.0.0.1:39391/view` (you can copy it with "Copy OBS URL" at the top right of the settings screen)
   - Width: `1920`, Height: `1080` (match your stream resolution)
4. When "● Connected to OBS" appears at the top of the settings screen, you're done. Changes in the settings screen are applied to OBS right away.

## Troubleshooting

| Problem | What to try |
| --- | --- |
| The character doesn't appear in OBS | After starting BlockTuber, right-click the OBS browser source → "**Refresh**" (this happens if OBS was started first). Also check that the URL is `http://127.0.0.1:39391/view`. |
| "Could not open the communication port" appears | Check in Task Manager that BlockTuber isn't already running. Another app may also be using the same port (39391). |
| "BlockTuber is already running" appears | Only one BlockTuber can run at a time. Use the window in the taskbar. |
| The window is blank / nothing is shown | Create a shortcut, open "Properties" → "Target", add a space and `--browser` at the end, and start it from the shortcut. It then uses a small window plus your usual browser for the settings screen. |
| The character doesn't move when I move the mouse | Check that "Mode" in the settings screen is "Follow mouse". |
| "Smart App Control blocked an app that may be unsafe" appears and there is no "Run" option | Windows 11 "Smart App Control" is on. BlockTuber currently has no code signature, so it cannot start on a PC with this feature on. Turning Smart App Control off lets it start, but we don't recommend it: it weakens your PC's protection, and on some Windows versions it cannot be turned back on later. You can check the status in "Windows Security" → "App & browser control" → "Smart App Control settings". |
| Antivirus software stops it | Because it is an unsigned app made by an individual, it may be detected by mistake. If you are worried, please don't use it. |

On a PC without WebView2 (a display component included with Windows), BlockTuber automatically uses "a small window plus your usual browser".

## Adding a language

Use 🌐 at the top right of the settings screen to switch the screen language (日本語 / English). "Auto" follows the Windows language (English if that language is not available).
You can add other languages by placing a language file (JSON).

1. Download [helper/lang/en.json](helper/lang/en.json) (English) and save it with a language code as the file name (for example `fr.json` for French, `pt-BR.json` for Brazilian Portuguese).
2. Translate the text.
   - `"_name"` is the name shown in the 🌐 list (for example `"Français"`).
   - Keep the parts in `{ }`, such as `{n}` and `{url}`, as they are. Numbers and other values go there.
   - `\n` is a line break.
3. Put the file in the `%AppData%\BlockTuber\lang` folder (create it if it doesn't exist) and restart BlockTuber. The language appears in the 🌐 list.

- Text you haven't translated is shown in English.
- A file with the same name as `ja.json` or `en.json` overrides only the text you write in it.
- The content of a language file is only shown as text; it never runs as a program.
- If you'd like your translation included in BlockTuber, send it via GitHub Issues or email.

## Uninstall

Nothing is installed, so deleting these two removes it completely.

1. `blocktuber.exe` (or `blocktuber-keyboard.exe`)
2. The settings folder `%AppData%\BlockTuber` (type `%AppData%` in the File Explorer address bar, open it, and delete the `BlockTuber` folder inside)

## Author / contact

- Author: shin_rikeigakari
- Contact: rikeigakari.shigoto@gmail.com

Please send bug reports and requests by email or GitHub Issues. Replies may be in Japanese.

## License

[MIT License](LICENSE).
The licenses of the external libraries included in the exe (go-webview2, go-winloader, Microsoft WebView2 SDK, Go) are in [helper/licenses.txt](helper/licenses.txt). You can also see them from "License" at the bottom of the settings screen.

Minecraft is a trademark of Mojang Synergies AB.

## Code signing policy

The exe currently has no code signature (publisher certificate).
How the exe is built, who is responsible, and the privacy policy are in [Code signing policy](docs/CODE_SIGNING_POLICY.md).

## For developers

See [docs/DEVELOP.md](docs/DEVELOP.md) for how to build.
