<div align="center">
  <img src="resources/icon.png" width="88" alt="Tapescript">
  <h1>Tapescript</h1>
  <p>Turns recordings, videos and what you say into transcripts, entirely on your own computer. For Windows and macOS.</p>
  <p>
    <a href="https://github.com/Bush2021/tapescript/releases/latest"><strong>Download</strong></a> ·
    <a href="README.zh-CN.md">简体中文</a>
  </p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/library-en-dark.png">
  <img src="assets/screenshots/library-en-light.png" alt="Tapescript's list of transcripts, with files, recordings and dictations together">
</picture>

## Highlights

- **Text as you speak.** Stop a 99-second recording, and the full text is there about a second later. That's on a 4-core CPU with no graphics card.
- **Dictation anywhere.** Hold <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>Space</kbd> (<kbd>Option</kbd>+<kbd>Space</kbd> on macOS) in any app and talk. Let go, and the text is at your cursor. What you had on the clipboard is still there.
- **The right window.** Switch away while you talk, and nothing is typed into the wrong place. The text waits in your transcripts.
- **No lost recordings.** Sound goes to disk as it is recorded. If the app crashes, it picks the recording up at the next start.
- **No waiting in line.** Dictate while a two-hour video is still being transcribed.
- **Native.** No bundled browser, and a 12 MB installer. A model that sits idle for 10 minutes leaves memory.

## Features

- Click a line to play from there, double-click to correct it
- Export to SRT, VTT, TXT, Word, HTML, JSON and CSV, with short subtitles for vertical video
- Drop filler words, fix names that are often misheard, and keep Chinese in simplified or traditional characters
- Drop in a whole folder, or convert SRT and VTT files you already have

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/document-en-dark.png">
        <img src="assets/screenshots/document-en-light.png" alt="A transcript under its player, with a time beside each line" width="100%">
      </picture>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/recording-en-dark.png">
        <img src="assets/screenshots/recording-en-light.png" alt="A recording under way, its text already showing" width="100%">
      </picture>
    </td>
  </tr>
</table>

## Install

Download it from [GitHub Releases](https://github.com/Bush2021/tapescript/releases/latest). Later versions install from inside the app.

| System | File | First launch |
| --- | --- | --- |
| Windows 10 or later, x64 | Setup `.exe`, portable `.zip` | If SmartScreen warns, choose **More info**, then **Run anyway** |
| macOS 13 or later, Apple silicon | `.dmg` | In **System Settings › Privacy & Security**, choose **Open Anyway** |

The warnings appear because the builds have no paid code-signing certificate. To dictate on macOS, also allow the microphone and Accessibility.

## Models

Tapescript suggests one for the languages you speak when you first open it. You can switch in Settings.

| Model | Languages | Download |
| --- | --- | --- |
| Cohere Transcribe 2, better at English | 14 | Nano 503 MB, faster; full 2.19 GB, more accurate |
| Qwen3-ASR, better at Chinese, with rougher subtitle times | 29 | 0.6B 811 MB, faster; 1.7B 2.03 GB, more accurate |

## Privacy

Your sound and text are never uploaded. No account, no tracking. Tapescript connects to Hugging Face to download models and to GitHub for updates, and to nothing else. Dictation recordings are deleted after 14 days.

## License

[GPL-3.0-or-later](LICENSE). The interface is built on [MyGo](https://github.com/egoist/mygo), speech recognition on [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp), and Chinese conversion on [OpenCC](https://github.com/BYVoid/OpenCC)'s dictionaries.
