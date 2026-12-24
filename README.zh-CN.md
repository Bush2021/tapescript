<p align="center">
  <img src="resources/icon.png" width="80" alt="Tapescript">
</p>

<h1 align="center">Tapescript</h1>

<p align="center">
  在自己的电脑上把录音和视频转成字幕，也能在任何程序里用说话代替打字。
</p>

<p align="center">
  <a href="https://github.com/Bush2021/tapescript/releases/latest">下载</a> ·
  <a href="README.md">English</a>
</p>

Tapescript 用下载到本机的模型识别语音，录音和文字都不会上传。支持 Windows 和 macOS，免费开源，不用注册账户。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/transcribe-zh-CN-dark.png">
  <img src="assets/screenshots/transcribe-zh-CN-light.png" alt="转写页：一个文件已完成，一个正在转写，一个在排队">
</picture>

## 功能

### 转写文件

- 把音频、视频或整个文件夹拖进窗口，文件会依次转写，结果保存在原文件旁边。
- 可以保存为 SRT、VTT、TXT、DOCX、HTML、JSON 和 CSV，能同时选几种。
- 字幕有标准和短两种长度，短字幕适合竖屏视频。
- 拖入 SRT 或 VTT 字幕，可以直接转换成其他格式。
- 中途退出也没关系，没转完的文件下次打开时会重新开始。

支持 MP4、M4A、M4V、MOV、AAC、MP3、WAV、FLAC 和 OGG。

### 听写

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/dictate-zh-CN-dark.png">
  <img src="assets/screenshots/dictate-zh-CN-light.png" alt="听写页：开始按钮，下面是可以搜索的历史记录">
</picture>

- 在任何程序里按 <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>Space</kbd>（macOS 上是 <kbd>Option</kbd>+<kbd>Space</kbd>）开始说话，再按一次，文字就会输入到光标处。快捷键可以更改，也可以设成按住说话。
- 可以去除“嗯”“呃”这类语气词，把常听错的名字自动换成正确的写法，中文可选简体或繁体。
- 听写过的内容都在历史记录里，可以搜索。录音保留 14 天，期间可以播放、另存或重新转写。

## 下载与使用

1. 在 [Releases](https://github.com/Bush2021/tapescript/releases/latest) 下载：
   - Windows 10 或更新版本（x64）：安装程序 `.exe`，或免安装的 `.zip`。
   - macOS 13 或更新版本（Apple 芯片）：`.dmg`。
2. 第一次打开时，系统可能会拦下 Tapescript，因为它没有购买代码签名证书：
   - Windows：点击 **更多信息**，再点击 **仍要运行**。
   - macOS：打开 **系统设置 › 隐私与安全性**，点击 **仍要打开**。
3. 按提示下载模型，然后拖入文件，或者开始听写。在 macOS 上听写时，请允许 Tapescript 使用麦克风和辅助功能，后者用来把文字输入到其他程序。

## 选择模型

不确定时用默认的 Nano，主要说中文就选 Qwen3-ASR。模型可以随时在 **设置** 里下载和删除。

| 模型 | 大小 | 特点 |
| --- | --- | --- |
| Cohere Transcribe 2 Nano | 503 MB | 默认模型。速度快，英文准确率高，支持中、英、日、韩等 14 种语言。 |
| Cohere Transcribe 2 | 2.19 GB | 比 Nano 更准确，速度较慢。 |
| Qwen3-ASR 0.6B | 811 MB | 中文准确率高，字幕时间不如 Cohere 精确。 |
| Qwen3-ASR 1.7B | 2.03 GB | 比 0.6B 更准确，速度较慢，字幕时间同样不如 Cohere 精确。 |

## 说明

- Tapescript 只在下载模型时连接 Hugging Face，在检查和下载更新时连接 GitHub。
- 关闭窗口后，Tapescript 仍在系统托盘或菜单栏中运行，听写快捷键依然可用。
- `.zip` 版的设置、模型和历史记录都在程序旁的 `data` 文件夹里，可以整个文件夹一起移动。
- 在 Windows 上卸载时，可以选择是否同时删除模型、设置、听写历史和录音。

## 致谢

Tapescript 用 [MyGo](https://github.com/egoist/mygo) 编写界面，用 [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp) 运行模型，用 [OpenCC](https://github.com/BYVoid/OpenCC) 的词典转换简体和繁体。

## 许可证

[GPL-3.0-or-later](LICENSE)
