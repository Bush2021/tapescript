<p align="center">
  <img src="resources/icon.png" width="80" alt="Tapescript">
</p>

<h1 align="center">Tapescript</h1>

<p align="center">
  Turn recordings and videos into subtitles on your own computer, and talk instead of typing in any app.
</p>

<p align="center">
  <a href="https://github.com/Bush2021/tapescript/releases/latest">Download</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

Tapescript recognizes speech with a model downloaded to your computer, so your recordings and text are never uploaded. It runs on Windows and macOS, is free and open source, and needs no account.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/transcribe-en-dark.png">
  <img src="assets/screenshots/transcribe-en-light.png" alt="The Transcribe page: one file done, one being transcribed and one waiting">
</picture>

## Features

### Transcribe files

- Drop audio, video or whole folders on the window. Files are transcribed one after another, and the results are saved beside them.
- Save as SRT, VTT, TXT, DOCX, HTML, JSON and CSV, several at once if you like.
- Choose standard or short subtitles. Short ones suit vertical videos.
- Drop an SRT or VTT file to convert it into the other formats.
- Quit whenever you need to. Unfinished files start over the next time you open Tapescript.

MP4, M4A, M4V, MOV, AAC, MP3, WAV, FLAC and OGG files work.

### Dictate

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/dictate-en-dark.png">
  <img src="assets/screenshots/dictate-en-light.png" alt="The Dictate page: the start button above a history you can search">
</picture>

- Press <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>Space</kbd> (<kbd>Option</kbd>+<kbd>Space</kbd> on macOS) in any app and talk. Press it again, and the text is typed at the cursor. You can change the shortcut, or hold it while you talk.
- Leave out filler words such as "um" and "uh", correct names that are often misheard, and write Chinese in simplified or traditional characters.
- Find everything you dictated in the history. Recordings are kept for 14 days to play, save or transcribe again.

## Download and use

1. Download Tapescript from [Releases](https://github.com/Bush2021/tapescript/releases/latest):
   - Windows 10 or later (x64): the `.exe` installer, or the `.zip`, which needs no installation.
   - macOS 13 or later (Apple silicon): the `.dmg`.
2. Your system may block the first launch, because Tapescript has no paid code-signing certificate:
   - Windows: click **More info**, then **Run anyway**.
   - macOS: open **System Settings › Privacy & Security** and click **Open Anyway**.
3. Download a model when Tapescript offers it, then drop a file or start dictating. To dictate on macOS, allow Tapescript to use the microphone and Accessibility, which lets it type into other apps.

## Choose a model

Keep the default, Nano, if you aren't sure, or choose Qwen3-ASR if you mostly speak Chinese. You can download and delete models in **Settings** at any time.

| Model | Size | Good to know |
| --- | --- | --- |
| Cohere Transcribe 2 Nano | 503 MB | The default. Fast, accurate in English, and knows 14 languages, including Chinese, Japanese and Korean. |
| Cohere Transcribe 2 | 2.19 GB | More accurate than Nano, but slower. |
| Qwen3-ASR 0.6B | 811 MB | Accurate in Chinese. Subtitle times are less exact than Cohere's. |
| Qwen3-ASR 1.7B | 2.03 GB | More accurate than 0.6B, but slower. Subtitle times are also less exact than Cohere's. |

## Notes

- Tapescript connects to Hugging Face only to download models, and to GitHub only to check for updates and download them.
- Closing the window leaves Tapescript in the tray or menu bar, where the dictation shortcut still works.
- The `.zip` version keeps its settings, models and history in the `data` folder beside the program, so you can move the whole folder.
- When you uninstall on Windows, you can choose to remove the models, settings, dictation history and recordings too.

## Acknowledgements

Tapescript's interface is built with [MyGo](https://github.com/egoist/mygo). [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp) runs the models, and dictionaries from [OpenCC](https://github.com/BYVoid/OpenCC) convert between simplified and traditional Chinese.

## License

[GPL-3.0-or-later](LICENSE)
