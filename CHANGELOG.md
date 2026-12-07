# 更新日志

## v0.26.41.1（2026-12-07）

- **新增 NPC 本地后端映射**（`69bf3ab`）。在 `npc.conf` 中使用 `tcp_override` 或 `udp_override` 配置规则。NPC 按协议用 `match_addr` 精确匹配 NPS 下发的原始地址，并连接本地规则指定的 `target_addr`。地址支持 IPv4、域名、带方括号的 IPv6 和纯端口。无效或重复规则会在联网前报错。
- **强制校验 NPC 后端地址**（`e3d1a99`）。NPC 只接受命中本地规则的 TCP 和 UDP 转发流，规则缺失或未命中时关闭当前转发流。NPC 也会拒绝 `http`、SOCKS5 UDP（`udp5`）和服务端主动发起的 P2P 握手。升级前，请为要保留的后端补齐 `npc.conf` 规则，并以配置文件模式启动 NPC。
- **精简 GitHub Release 构建**（`cc1e1cf`、`5c413b2`）。GitHub Actions 仅发布 NPC 命令行客户端，覆盖 Windows、macOS 和 Linux 的 `amd64` 与 `arm64`，共六个构建。Windows 新增 ARM64 构建并采用 ZIP，macOS 和 Linux 使用 `tar.gz`。Windows 自更新优先选择对应架构的 ZIP，兼容旧版 `tar.gz`。旧版 Windows NPC 首次升级到仅提供 ZIP 的版本时，需手动替换 `npc.exe`。发布流程使用 GitHub Actions 内置令牌。
- **统一版本号并修复更新判断**（`aa4986b`）。发布版本为 `0.26.41.1`，握手核心版本为 `0.26.0`。命令行、Web 和桌面 GUI 共用逐段数字比较逻辑，修复 GUI 漏报 `0.26.42` 等后续版本的问题。
