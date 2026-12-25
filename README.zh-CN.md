<div align="center">
  <img src="resources/icon.png" width="88" alt="Tapescript">
  <h1>Tapescript</h1>
  <p>把录音、视频和说出的话变成文稿，全程在自己的电脑上完成。支持 Windows 和 macOS。</p>
  <p>
    <a href="https://github.com/Bush2021/tapescript/releases/latest"><strong>下载</strong></a> ·
    <a href="README.md">English</a>
  </p>
</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/library-zh-dark.png">
  <img src="assets/screenshots/library-zh-light.png" alt="Tapescript 的文稿列表，文件、录音和听写排在一起">
</picture>

## 亮点

- **边说边出字**：99 秒的录音，停下后约 1 秒就有全文。测试用的是 4 核 CPU，没有显卡。
- **随处听写**：在任何程序里按住 <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>Space</kbd>（macOS 是 <kbd>Option</kbd>+<kbd>Space</kbd>）说话，松开后文字出现在光标处。剪贴板里原来的内容还在。
- **认得窗口**：说到一半切走了，文字不会打进别的窗口，而是留在文稿里。
- **不丢录音**：声音边录边写进硬盘。程序中途崩溃，下次打开会接着转写。
- **不用排队**：正在转写两小时的视频，也能随时插进来听写。
- **原生界面**：没有内置浏览器，安装包约 12 MB。模型闲置 10 分钟就释放内存。

## 功能

- 点一句就从那里播放，双击就能修改
- 导出 SRT、VTT、TXT、Word、HTML、JSON 和 CSV，竖屏视频可用短字幕
- 去除“嗯”“呃”，替换常听错的名字，中文统一成简体或繁体
- 拖入整个文件夹批量转写，也可直接转换 SRT 和 VTT 字幕

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/document-zh-dark.png">
        <img src="assets/screenshots/document-zh-light.png" alt="一份文稿，上方是播放条，每句前面有时间" width="100%">
      </picture>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/recording-zh-dark.png">
        <img src="assets/screenshots/recording-zh-light.png" alt="正在录音，文字同时出现" width="100%">
      </picture>
    </td>
  </tr>
</table>

## 安装

从 [GitHub Releases](https://github.com/Bush2021/tapescript/releases/latest) 下载，之后可在应用内更新。

| 系统 | 文件 | 首次打开 |
| --- | --- | --- |
| Windows 10 及以上，x64 | 安装程序 `.exe`，便携版 `.zip` | SmartScreen 提示时点「更多信息」，再点「仍要运行」 |
| macOS 13 及以上，Apple 芯片 | `.dmg` | 在 **系统设置 › 隐私与安全性** 里点「仍要打开」 |

首次打开会被拦下，是因为安装包没有付费的代码签名证书。在 macOS 上听写，还要允许使用麦克风和辅助功能。

## 模型

首次打开时，Tapescript 会按常说的语言推荐一个，之后可在设置里更换。

| 模型 | 语言 | 下载大小 |
| --- | --- | --- |
| Cohere Transcribe 2，英文更准确 | 14 种 | Nano 503 MB，速度快；完整版 2.19 GB，更准确 |
| Qwen3-ASR，中文更准确，字幕时间稍粗 | 29 种 | 0.6B 811 MB，速度快；1.7B 2.03 GB，更准确 |

## 隐私

声音和文字都不会上传，没有账户，也没有统计。只在下载模型时连接 Hugging Face，检查更新时连接 GitHub。听写的录音保留 14 天，之后自动删除。

## 许可证

[GPL-3.0-or-later](LICENSE)。界面基于 [MyGo](https://github.com/egoist/mygo)，语音识别基于 [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp)，简繁转换用的是 [OpenCC](https://github.com/BYVoid/OpenCC) 的词典。
