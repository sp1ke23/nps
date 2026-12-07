## 直接运行

直接双击 `npc`/`npc.exe`，无任何参数，按提示输入即可：

| 菜单项 | 输入内容 |
| --- | --- |
| 注册系统服务 | 【快捷启动命令】或【TLS 快捷启动命令】|
| 卸载系统服务 |  隧道密钥 `vkey` |
| 启动 |  隧道密钥 `vkey` |
| 停止 |  隧道密钥 `vkey` |
| 查看系统服务 | —（列出已注册的 `vkey` 及运行状态） |
| 更新客户端 | — |

【快捷启动命令】在 web 后台 → 客户端列表 → 客户端前的小图标里复制，本质是 `服务端地址 + vkey` 的 base64 编码。TLS 模式有独立的【TLS 快捷启动命令】。

服务以 `nps-client-<vkey>` 命名注册，可在同一台机器并存多个客户端实例。

选择「查看系统服务」可列出本机已注册服务的 `vkey` 及运行状态，便于后续启动、停止或卸载。

![image](/image/new/cmd.png)

## 直接命令行

```shell
./npc -server=ip:port -vkey=web界面中显示的密钥         # 标准
./npc -server=ip:8025 -vkey=xxx -tls_enable=true       # TLS 桥接
./npc -server=ip:8024 -vkey=ytkpyr0er676m0r7,iwnbjfbvygvzyzzt  # 同时拉起多个隧道 ID（逗号拼接）
```

只用命令行参数、快捷启动命令或环境变量仍可连接 NPS。要转发由 NPS 发起的 TCP 或 UDP 连接，须使用配置文件模式加载本地地址规则。


## 配置文件模式

以 `./npc -config=/path/to/npc.conf` 启动。使用服务端创建的客户端专用 `vkey` 时，需在服务端为该客户端开启「允许客户端通过配置文件连接」。

### 覆盖 TCP 和 UDP 后端地址

先在 NPS 服务端创建普通 TCP 和 UDP 隧道，再把以下配置块加入 `npc.conf`。升级 NPC 前，为每个需要转发的后端地址填写规则。覆盖规则只在 NPC 上生效，隧道的监听端口和服务端目标地址仍在 NPS 上配置。

```ini
[test_tcp_service]
mode=tcp_override
match_addr=127.0.0.1:18080
target_addr=127.0.0.1:8080

[test_udp_service]
mode=udp_override
match_addr=127.0.0.1:18081
target_addr=127.0.0.1:8081
```

NPC 按 `Link.ConnType` 和服务端下发的原始 `Link.Host` 精确匹配。服务端若下发 `18080`，应填写 `match_addr=18080`。每个地址可填写 IPv4、域名或带方括号的 IPv6 加端口，也可只填端口。端口范围为 `1–65535`，`target_addr` 只填端口时拨号到 `127.0.0.1`。

命中时 NPC 只尝试 `target_addr`。未命中时，NPC 记录警告并关闭当前转发流，从而避免解析或拨号到服务端下发的地址。未加载规则时，所有 TCP 和 UDP 转发流都会被拒绝。同一协议和 `match_addr` 只能定义一条规则。配置无效时 NPC 会在启动时报告对应配置块，规则修改后重启生效。

NPC 只接受 `Link.ConnType` 为 `tcp` 或 `udp` 的转发流。`http`、SOCKS5 UDP 的 `udp5` 和其他类型，以及服务端主动发起的 P2P 握手，都将被拒绝。本地显式配置的 P2P 访问端仍可尝试连接启用了 P2P 提供端的对端。

健康检查仍使用 `health_check_target`。如果 TCP 健康检查持续探测不可用的原地址，NPS 可能在发送 `Link` 之前将该地址摘除。


## GUI 客户端

> 基于 Wails 开发的桌面 GUI，体积只有 5M，免安装，解压即用。

支持两种添加客户端方式：

1. 粘贴 web 后台的【快捷启动命令】
2. 手动填写 `-server`、`-vkey` 等参数

这两种方式可连接 NPS。需要加载 TCP 或 UDP 后端规则时，请使用 NPC CLI 的配置文件模式。

详细说明请参考 [GUI 客户端 README](https://github.com/yisier/nps/blob/master/cmd/npc/npc-gui/README.md)。

![img](/image/new/gui.png)


## 注册到系统服务
> 实现开机启动、守护进程

```shell
./npc          # linux/darwin（需 sudo）
npc.exe        # windows（管理员 cmd）
```

按菜单选「注册系统服务」并粘贴【快捷启动命令】或【TLS 快捷启动命令】即可，服务名为 `nps-client-<vkey>`。

> Windows 如果需要当客户端退出时自动重启客户端，请按照如图所示配置

![img](/image/windows_client_service_configuration.png)


## 系统服务日志
注册系统服务后日志按 **每个 vkey 一个文件** 保存，命名为 `npc-<vkey>.log`：

- windows：与 `npc.exe` 同级目录
- linux / darwin：`/var/log/`


## 客户端更新
> 运行客户端，会显示当前客户端版本号。
```shell
./npc          # 选择菜单 [6] 更新客户端
```

自动下载并替换 `npc` 二进制，下载过程中会显示进度。更新完成后会自动重启当前正在运行的客户端系统服务，使其使用新版本；已停止的服务保持停止状态。

如果无法成功更新，可以直接下载 releases 压缩包覆盖原有的 `npc` 二进制。
