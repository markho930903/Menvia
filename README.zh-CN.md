# Menvia · 一隅

[English](README.md) | [简体中文](README.zh-CN.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/markho930903/Menvia/actions/workflows/ci.yml/badge.svg)](https://github.com/markho930903/Menvia/actions/workflows/ci.yml)
[![Platform: macOS 27](https://img.shields.io/badge/macOS-27%20%7C%20Apple%20Silicon-black.svg)](#环境要求与兼容性)
[![Go: 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8.svg)](https://go.dev/)
[![Local-First](https://img.shields.io/badge/隐私-100%25%20本机运行-success.svg)](#隐私与本机运行)

**只占一隅，一眼有数。** 收起不常看的菜单栏图标，需要时按分组找回。Menvia 把菜单栏收纳、自动化场景、系统状态、存储分析、深度清理和常用工具放在同一入口，所有配置与数据留在本机。

> 当前版本：**0.1.3**（构建号 6）· 基于 Go、Objective-C/purego、MyGo 与 React + TypeScript 构建。

---

## 核心功能

| 模块 | 说明 |
| --- | --- |
| **菜单栏收纳** | 按应用分组折叠、拖动排序与跨组移动、行内重命名分组、定时自动收起或保持展开、展开并打开原菜单、可选全局折叠快捷键（`⌘⌥M`）、启动时按组收起。 |
| **原生快捷面板** | 基于 MyGo UI 的原生 `NSPopover` 弹窗（无需创建 WebView）。左键单击托盘图标打开/收起面板，右键单击（或 Control+单击）切换收纳开关。 |
| **系统概览与资源** | 实时展示 CPU、内存、GPU、温度与启动磁盘容量（内存中最多保留 300 个采样点）。支持按 CPU 或常驻内存排序与搜索进程，并在二次确认后温和结束当前用户进程（`SIGTERM`）。 |
| **存储空间分析** | 只读分析本地目录占用、大文件、缓存与流式 SHA-256 重复文件；支持勾选并经确认分批安全移至系统废纸篓（每批最多 100 项）。 |
| **8 模块深度清理** | 覆盖系统与用户垃圾、已卸载应用残留、LaunchAgents/Daemons 治理、开发者缓存、浏览器与邮件缓存、本地 Time Machine 快照、废纸篓与杂项及系统维护。默认仅勾选低风险可移入废纸篓项，锁定运行中应用缓存；系统级操作仅在确认时按需提权（`--privileged-clean`），无常驻 root 进程。 |
| **网络与电源** | 监控活动物理接口实时速率与本次累计流量，支持按需测试 IPv4 默认网关延迟；查看电量、循环次数、估算健康度与电池充放电功率。 |
| **应用管理** | 带图标查看已安装应用、固定最多 6 个常用入口、按需管理常规登录项、查看应用关联文件及大小并安全卸载（保护系统应用与运行中应用）。 |
| **自动化与场景** | 支持手动场景（可在快捷面板置顶 1 个，也支持不保存规则的「仅运行一次」）以及专注模式、电源、低电量、CPU 阈值和内存压力触发规则，默认开启「结束时恢复原状态」。 |
| **实用工具** | 定时防休眠与屏幕取色器（均可在原生快捷面板一键触发），以及手动剪贴板收藏（默认退出后清空，自动跳过常见保密与临时标记）。 |
| **外观与多语言** | 支持液态玻璃、清透玻璃与纯色模式，0–100% 背景透明度调节，跟随系统深浅色与「降低透明度」。内置 8 种语言（简体中文、繁體中文、English、日本語、한국어、Français、Deutsch、Español）。 |

---

## 隐私与本机运行

- **零账号、零遥测**：不提供云同步、远程分析或在线激活，日常运行不发起外部网络请求。
- **按需本地网关测速**：仅在用户主动点击延迟测试时，向本机 IPv4 默认网关发送一次 ICMP 请求。
- **严格 WebView CSP**：主窗口页面以 `default-src 'none'` 运行，所有资源、图标与译文均内嵌在应用包内。
- **路径摘要存储**：`clean.json` 中的路径类忽略项仅保存 SHA-256 摘要，而非明文路径。
- **零常驻提权进程**：系统级清理、本地快照与维护任务仅在确认执行时发起一次管理员授权（`--privileged-clean`）。
- **本机数据位置**：配置与记录存放在 `~/Library/Application Support/Menvia/`（`preferences.json`、`layout.json`、`rules.json`、`clean.json`、`restore.json`、`welcome.json` 及可选的 `clips.json`）。

---

## 环境要求与兼容性

- **运行环境**：Apple Silicon（`arm64`）、macOS 27+。已在 macOS 27.2.1 上构建与验证。
- **源码构建依赖**：macOS 27 SDK、Xcode 命令行工具、Go **1.27.3+**、Node.js 与 npm。
- **可选（运行 `make uitest`）**：Google Chrome（可通过 `MENVIA_CHROME` 指定路径）。

### 权限与系统接口说明

- **控制中心菜单栏列表**：管理图标可见性需要读写 `~/Library/Group Containers/group.com.apple.controlcenter/Library/Preferences/group.com.apple.controlcenter.plist`（可在「菜单栏」引导授权、授予「完全磁盘访问权限」或选择该文件保存安全作用域书签）。
- **辅助功能权限**：用于在折叠后校验图标是否实际隐藏，以及「展开并打开原菜单」。不需要录屏权限。
- **自动化（系统事件）**：仅在你主动查看或修改其他应用的常规登录项时按需请求。
- **非公开 macOS 接口**：菜单栏同步与部分温度数据使用运行时探测的非公开 macOS 接口，系统升级可能影响行为。
- **崩溃自愈恢复**：修改可见性或图标位置前会先写入 `restore.json`，并由独立恢复助手通过管道监听主进程；若异常退出遗留 `restore.json`，下次启动将优先恢复并跳过自动收纳。

---

## 从源码构建

```sh
git clone https://github.com/markho930903/Menvia.git
cd Menvia
make app
open build/Products.noindex/Menvia.app
```

默认构建输出至 `build/Products.noindex/`，避免 Spotlight 索引到与「应用程序」重复的副本。

### 常用开发命令

| 命令 | 用途 |
| --- | --- |
| `make app` | 构建前端、编译 `Menvia`、打包资源、本地签名并严格校验 |
| `make package` | 构建并校验 `build/Products.noindex/Menvia-<version>.zip` |
| `make run` | 构建并启动 `build/Development.noindex/Menvia.app`，直接打开主窗口 |
| `make test` | 执行前端类型检查与打包、`go test -race ./...` 和 `go vet ./...` |
| `make smoke` | 隐藏主窗口与原生面板，验证 11 个页面、IPC、语言切换与面板无网页 |
| `make uitest` | 使用 Chrome 与模拟数据验证多语言布局与核心流程 |
| `make verify` | 依次执行 `test`、`smoke`、`uitest` 及构建/签名校验 |
| `make check-tray` | 可选前台实测（需已安装并运行 Menvia，且终端具有辅助功能权限） |
| `MENVIA_TEST_PROBE=yes make live` | 可选实机测试，使用临时菜单栏测试应用验证折叠与恢复助手 |

默认开源构建（`make app`）**完全解锁全部功能**，不包含任何许可限制或界面入口。

---

## 项目结构

```text
.
├── .github/                  # Issue / PR 模板与 CI 工作流
├── brand/                    # 应用图标与托盘双态模板 SVG
├── cmd/menvia-license/       # 可选的离线 Ed25519 许可工具
├── docs/                     # 架构说明与验证记录
├── frontend/                 # React 19 + TypeScript + esbuild 主窗口前端
│   └── src/                  # 页面、组件、样式与内嵌静态资源
├── internal/
│   ├── licensecode/          # 离线许可编码/解码
│   └── mac/                  # Objective-C/cgo 与 purego 系统桥接
├── licenses/                 # 内置第三方开源许可文本
├── locales/                  # 8 种语言词库与 InfoPlist.strings
├── tests/native/             # 临时菜单栏测试探针与脚本
├── *.go                      # Go 核心模块（入口、菜单栏、面板、清理、存储、场景等）
├── Info.plist                # macOS 应用包配置
└── Makefile                  # 构建、测试、打包与验证入口
```

---

## 相关文档

- [架构说明](docs/ARCHITECTURE.md)
- [验证记录与基准测试](docs/VALIDATION.md)
- [更新日志](CHANGELOG.md)
- [贡献指南](CONTRIBUTING.md)
- [安全策略](SECURITY.md)
- [行为准则](CODE_OF_CONDUCT.md)

## 第三方致谢

Menvia 基于 [MyGo](https://github.com/egoist/mygo)、[PureGo](https://github.com/ebitengine/purego)、[React](https://react.dev/)、[Lucide](https://lucide.dev/) 以及 Go 标准库与扩展库构建。完整第三方许可文本见 [`licenses/`](licenses/)。

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
