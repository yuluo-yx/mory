<p align="center">
  <img src="internal/app/resources/icon.png" width="96" alt="Mory 图标">
</p>

<h1 align="center">Mory</h1>

<p align="center">macOS 上安静的本地写作空间。</p>

<p align="center"><a href="README.md">English</a></p>

Mory 是一款原生 macOS 写作应用，支持 Markdown、MDX 和飞书/Lark DocxXML 文档。文档库保存在本机，无需账号，也不需要后台服务器。

![Mory 原生界面：任务列表、Go 代码高亮、提示块、表格与文档大纲](resources/screenshots/mory-overview.png)

<details>
<summary>查看 Mory 写作、源码、分屏和阅读模式的切换演示</summary>

![Mory 四种文档模式的原生界面演示](resources/screenshots/mory-modes.gif)

</details>

## 主要功能

- **写作**、**源码**、**分屏**和**阅读**四种模式，通过 **Cmd+/** 循环切换。
- 支持标题、列表、任务、表格、代码、LaTeX、提示块、分栏、图片、附件和文档链接。
- 支持静态 Docusaurus 和 MDX；React 组件与 JavaScript 保留为源码，不会执行。
- 文件夹卡片、文稿预览、嵌套文稿、搜索、收藏、批量操作和可调整宽度的侧栏。
- 封面固定在滚动正文上方，提供离线图库和本地上传。
- 可保存的工具栏显隐、启动恢复和 Markdown／MDX／DocxXML 新建偏好。
- 写作模式可开启首段退格合并到标题、中英文自动空格；支持选中文字搜索网页，并选择浏览器和搜索引擎。
- **yuluo** 主题、自定义 CSS、浅色和深色外观、中英文界面。
- 导入文件或文件夹，导出 Markdown、DocxXML、自包含 HTML 或 PDF。

从 **帮助 → 打开欢迎指南** 查看编辑器介绍，也可阅读[英文指南](internal/app/resources/welcome.md)和[中文指南](internal/app/resources/welcome.zh-CN.md)。编辑器、主题和快捷键均可在 **设置** 中调整。

## 原生画板（开发中版本）

在写作模式通过插入菜单选择「画板」，即可在正文中绘制矩形、椭圆、菱形、线条、连接箭头、自由笔迹、文字和图片。画板支持多选、移动、缩放、旋转、层级调整、复制、撤销重做，以及展开编辑。选中对象后可拖动四角调整大小；线条和箭头可拖动端点与中间节点，拖动线段中点可增加转折点。使用「文字」工具后，在文字旁的原生输入框中输入并应用；从本机导入的图片会先适配可见画布。「橡皮擦」按对象擦除，支持点击或连续拖动，并可撤销。画板菜单提供「重置画布」和「画布背景」；重置保留背景，两项操作均可撤销。

通过插入菜单或 `/` 选择「画板」后，直接打开展开编辑器，顶部居中显示工具栏，画布使用淡色点阵背景。编辑完成的操作会自动保存；「完成」「收起」和「返回文稿」均会保存并返回简洁的正文预览。悬停预览可显示「编辑画板」和右下角的尺寸手柄，拖动手柄可调整正文内画板的宽高；也可双击预览，或聚焦后按 Enter 重新编辑。画板内容及 PNG 预览保存在同一个资源中，复制和导出文稿时一并携带。图片编辑软件若重新编码 PNG，可能移除可编辑场景，因此应保留原始资源。HTML/PDF 展示静态画面。此版本使用 Mory 自有场景格式，不支持直接导入 Excalidraw 文件，也不包含在线协作。画板完全使用 Go 和原生绘制，不创建 WebView。

## 快速开始

根据 Mac 的芯片下载 **Mory 0.0.4**：

| Mac 类型 | 安装包 |
| --- | --- |
| Apple Silicon（M 系列） | [macOS arm64](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/mory-0.0.4-macos-arm64.dmg) |
| Intel（x86_64） | [macOS amd64](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/mory-0.0.4-macos-amd64.dmg) |

[发布说明](https://github.com/yuluo-yx/mory/releases/tag/v0.0.4) · [SHA-256 校验和](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/SHA256SUMS)。打开 DMG，将 Mory 拖入“应用程序”。安装包使用 ad-hoc 签名，尚未经过 Apple 公证；如果 macOS 拦截首次启动，可在 **系统设置 → 隐私与安全性** 中确认“仍要打开”。

打开 Mory 即可创建本地文档库。字体及美术资源声明见 [THIRD_PARTY.md](THIRD_PARTY.md)。

## 文档库与恢复

默认文档库位于 `~/Documents/Mory`。设置 `MORY_LIBRARY` 环境变量可以使用其他目录。

| 路径 | 内容 |
| --- | --- |
| `notes/` | 每篇 Mory 文档的 Markdown 或 DocxXML 文件，内嵌元数据 |
| `assets/` | 本地图片和附件 |
| `history/` | 已保存的文档版本 |
| `recovery/` | 保存失败或中断时保留的可恢复内容 |
| `themes/` | 自定义文档主题和 CSS |
| `plugins/` | 本地 JavaScript 转换插件 |
| `settings.json` | 偏好设置和快捷键 |

导入文稿保留原文件名，新文稿使用标题命名；重名时自动添加序号。侧栏文件夹是逻辑分组，「在访达中打开存储文件夹」会打开共享的 `notes/` 目录。

本地图片和附件复制到 `assets/`，保留原始内容，**每个文件上限为 128 MiB**；远程图片下载上限为 **32 MiB**。Markdown/XML 导出会复制本地资源，HTML/PDF 导出会嵌入本地图片；远程 URL 不会被下载。

Mory 在编辑后自动保存，保存失败时提供恢复功能。**设置 → 编辑器 → 文档历史** 控制历史版本，默认每 5 分钟记录一次，保留 30 天、100 个版本，每篇文稿最多 64 MiB。删除的文件夹和文稿在回收站保留 30 天，外部原文件仍留在磁盘上。

从旧版本升级前，请备份完整文档库。旧版 JSON 记录和 ID 文件名会转换为可读文件名的 Markdown/XML 文件，保留内容和元数据；没有原文件名记录的旧导入文稿使用标题命名。撤销存储迁移时，需要同时恢复旧应用和迁移前的文档库备份。

## 插件

Mory 内置清理空白、阅读统计和插入目录插件。添加本地插件时，将扩展名为 `.js` 的 ES 模块放入文档库的 `plugins/` 目录，然后在 Mory 中选择 **重新加载插件**：

```js
export function transform({ title, markdown }) {
  return {
    markdown: markdown.replace(/TODO:/g, "- [ ]"),
    message: `Updated ${title}`,
  };
}
```

插件接收 `{ title, markdown }`，可以返回 `{ markdown }`、`{ message }` 或两者。插件在隔离的 `moejs` 运行时中执行。每个源文件最大为 1 MiB，每次运行最长 750 ms，内存上限为 32 MiB，并且不能访问文件、网络、环境变量或 Node.js API。

## 从源码构建

Mory 需要 macOS 13 或更高版本。Go 版本固定在 [`mise.toml`](mise.toml)，依赖版本锁定在 [`go.mod`](go.mod) 和 [`go.sum`](go.sum)。安装 `mise` 后执行：

```sh
mise exec -- make test    # Unit and package tests
mise exec -- make check   # Tests, vet, native E2E, and combined coverage
mise exec -- make race    # Race detector
mise exec -- make bench   # Benchmarks
mise exec -- make run     # Development app
mise exec -- make build ARCH=arm64  # Apple Silicon app, DMG, and checksum
mise exec -- make build ARCH=amd64  # Intel app, DMG, and checksum
```

构建产物分别写入 `build/darwin-arm64/` 和 `build/darwin-amd64/`；省略 `ARCH` 时使用当前 Go 架构。向 `main` 推送代码或提交 PR 时，GitHub Actions 会构建和测试 macOS ARM64 版本。发布时，打开 **Actions → macOS → Run workflow**，选择源码分支，并在必填的 `version` 中输入 `1.2.3` 或 `v1.2.3`。工作流会将输入版本写入本次构建的应用配置；若 `v1.2.3` 标签不存在，则在所选提交上创建该标签，随后仅发布 `mory-1.2.3-macos-arm64.dmg` 和 `SHA256SUMS`，并自动生成发布说明。每次发布应使用新的版本号。本地安装包使用 ad-hoc 签名。原生 E2E 测试和真实窗口性能测试需要已登录的 macOS 桌面会话：

```sh
mise exec -- make perf
```

性能测试在临时目录中生成样本，运行结束后清理，并将测量结果以 JSONL 格式输出到标准输出。

`make check` 执行单元测试、静态检查、原生 E2E 和 90% 合并覆盖率检查，测试使用临时文档库。

## 源码结构

- `main.go` 嵌入打包元数据并启动应用。
- `internal/app/` 管理原生窗口、编辑器交互、设置及对应测试；嵌入的图标、翻译和欢迎指南位于 `internal/app/resources/`。
- 其他 `internal/` 包分别负责文档解析、块模型、画板场景、文档库存储、导出、插件和平台集成，不依赖应用包。
- `scripts/` 存放原生 E2E 和性能工具；`resources/` 存放 README 截图及许可证声明。

在仓库根目录执行构建和测试命令。测试与实现放在同一包中，根目录入口继续兼容 `go run .` 和 MyGo 打包工具。

## 许可证

Mory 使用 [MIT License](LICENSE) 发布。依赖和美术资源声明见 [`THIRD_PARTY.md`](THIRD_PARTY.md)，并包含在应用包中。
