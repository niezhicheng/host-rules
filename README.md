# 主机规则管理

按阿里云安全组的模型集中管理 Linux 和 Windows 主机的网络访问控制。规则保存后立即生效，控制面通过 gRPC 双向流推送给 Agent，Agent 上报心跳、应用结果和连接记录。浏览器使用 Gin 管理 API。Windows PowerShell 安装命令通过 HTTPS 下载 Agent，安装后的业务通信都走同一条 gRPC 流。

源码同时发布在 [GitHub](https://github.com/niezhicheng/host-rules) 和 [Gitee](https://gitee.com/pveui/host-rules)。Linux 控制面发布包在两个站点的 Releases 中，包含管理页面和 Linux amd64、Linux arm64、Windows amd64 的 Agent。

## 一键安装

在一台可以访问发布页的 Linux 主机上用 root 执行。脚本会识别 amd64 或 arm64，安装控制面、生成 HTTPS 证书、创建管理员密码，并注册 systemd 服务。默认监听 `18880`。

GitHub：

```bash
curl -fsSL https://raw.githubusercontent.com/niezhicheng/host-rules/main/scripts/install.sh | bash
```

Gitee：

```bash
curl -fsSL https://gitee.com/pveui/host-rules/raw/main/scripts/install.sh | bash
```

如果已经下载并解开了发布包，在解开后的目录里执行：

```bash
sudo bash scripts/install.sh
```

安装结束会打印控制台地址和管理员密码。密码同时写在 `/etc/host-rules/control.env`。浏览器打开 `https://主机地址:18880`，账号为 `admin`。这是安装时生成的内部证书，首次访问需要接受证书提示，或信任 `/etc/host-rules/tls/ca.crt`。

再次运行安装脚本会升级程序，并保留数据库、证书和管理员密码。只移除程序、保留数据：

```bash
sudo bash scripts/install.sh uninstall
```

连同数据库和证书一起删除：

```bash
sudo HOSTRULE_PURGE=1 bash scripts/install.sh uninstall
```

控制面起来以后，在「主机列表」添加主机。Linux 主机由控制面通过 SSH 安装 Agent；Windows 主机复制页面上的 PowerShell 命令安装。Agent 不需要单独的一键脚本。

可选环境变量：

| 变量 | 作用 |
| --- | --- |
| `HOSTRULE_HOST` | 写入证书并打印在控制台地址中的主机名或 IP。默认取访问外网时使用的本机地址 |
| `HOSTRULE_PORT` | 监听端口，默认 `18880` |
| `HOSTRULE_VERSION` | 要下载的发布版本，默认 `v0.1.0` |
| `HOSTRULE_DOWNLOAD_URL` | 直接指定发布包地址 |
| `HOSTRULE_PACKAGE` | 使用本地的发布包文件 |

## 手机控制端

`mobile/` 是 Flutter 手机端，用来连接已经安装好的控制面。登录页填写控制面地址、账号和密码。一键安装生成的是内部证书，登录时保持「信任该控制面的证书」。登录后可以查看主机、安全组、连接记录、网络拓扑和安全审计，并添加或修改规则。规则保存后立即生效。

```bash
cd mobile
flutter pub get
flutter run
```

## 界面

下面截图来自测试环境中的控制台。

网络拓扑按连接记录展示受管主机和通信对端。

![网络拓扑](docs/images/topology.png)

主机列表显示在线状态、连接采集和安全审计。

![主机列表](docs/images/hosts.png)

项目组只用于筛选和展示。未指定项目组的主机显示在默认分组。

![项目组](docs/images/groups.png)

安全组维护入方向、出方向规则和关联主机。默认安全组放行 SSH、远程桌面和 Ping。

![安全组](docs/images/security-groups.png)

![默认安全组规则](docs/images/security-group-detail.png)

主机详情可以配置这台主机自己的入方向和出方向规则。主机规则先于安全组规则匹配。

![主机详情](docs/images/host-detail.png)

Linux 主机可以按主机开启抗攻击防护，限制 SYN、UDP、ICMP 和端口扫描。

![抗攻击防护](docs/images/protection.png)

安全审计读取主机上的 auditd 事件，并按登录认证、凭据、网络、加密等类型分类。

![安全审计](docs/images/audit.png)

连接记录列出最近上报的已建立 TCP 连接。

![连接记录](docs/images/flows.png)

系统设置可以在 SQLite、MySQL 和 PostgreSQL 之间切换数据库。

![系统设置](docs/images/settings.png)


| 目录 | 职责 |
| --- | --- |
| `server/` | Gin + GORM 控制面，目录结构与 [Gin-Vue-Admin](https://www.gin-vue-admin.com/guide/server/) 一致 |
| `pkg/` | 控制面与 Agent 共用的策略结构（`pkg/hostrule`）和 gRPC 协议（`pkg/agentstream`） |
| `agent/` | Go Agent，接收安全组策略，Linux 另提供 XDP 抗攻击和连接记录采集 |
| `web/` | Art Design Pro 管理后台，提供网络拓扑、主机列表和主机详情 |

`server/` 的分层：

| 目录 | 内容 |
| --- | --- |
| `config/`、`config.yaml` | 配置结构体和示例配置，由 `core/viper.go` 读取 |
| `core/` | viper 配置、zap 日志、HTTP 与 gRPC 共用端口的服务启动 |
| `global/` | `GVA_DB`、`GVA_CONFIG`、`GVA_LOG` 和公共模型 `GVA_MODEL`（`ID`、`CreatedAt`、`UpdatedAt`、软删除） |
| `initialize/` | GORM 连接、建表与旧数据迁移、路由注册 |
| `model/` | GORM 模型；`model/*/request` 为入参结构体，`model/*/response` 为出参结构体，`model/common` 为统一响应和分页 |
| `api/v1/` | Gin 处理函数，只做参数绑定和响应 |
| `service/` | 业务逻辑和数据库读写 |
| `router/` | 按模块注册路由 |
| `middleware/` | 管理员会话、Agent 令牌校验和请求体大小限制 |
| `transport/` | Agent gRPC 双向流 |

## 管理后台

控制面只提供集中管理模式，Agent 通过 HTTPS gRPC 接入。所有配置都保存在控制面的数据库中，Agent 不在磁盘上保存策略，每次连接都从控制面获取最新快照并只保存在内存里。一个数据库只对应一个控制面进程。

- 「网络拓扑」按项目组和主机查看实际连接方向、受管主机、内网和外部对端，图根据近期上报的连接记录生成。
- 「系统设置」查看当前数据库，并可在 SQLite、MySQL、PostgreSQL 之间切换。切换前可测试连接；切换时把当前数据复制到目标库，然后重启控制面。目标库已有数据时，确认切换会用当前数据覆盖。数据库选择保存在 SQLite 目录下的 `database.yaml`，重启后继续生效。
- 「项目组」「主机列表」管理分组、注册主机和安装 Agent。
- 「安全组」创建安全组，在详情页的「入方向」「出方向」「关联主机」标签页配置规则和成员。
- 在主机列表点击主机进入「主机详情」，查看心跳，并在「入方向」「出方向」「抗攻击防护」「连接记录」标签页管理这台主机。入方向和出方向页内可配置该方向的主机规则；点击「应用」后在弹窗中引用安全组，安全组规则在安全组详情页维护。

## 安全组

安全组是有状态的虚拟防火墙，语义与阿里云安全组一致：

- 入方向默认拒绝，出方向默认允许。已建立连接的回包自动放行，不需要为响应单独加规则。
- 每条规则包含授权策略（允许或拒绝）、优先级（1 到 100，1 最先匹配）、协议（全部、TCP、UDP、ICMP）、端口范围（TCP/UDP 填 `22` 或 `8000/9000`）、授权对象（IPv4 或 IPv6 网段，`0.0.0.0/0` 和 `::/0` 表示全部）和描述。
- 规则按优先级依次匹配，同优先级时拒绝优先，命中第一条即停止。都不匹配时按方向的默认策略处理。
- 一台主机最多引用 5 个安全组。每个安全组最多 200 条规则。
- 每台主机还可以在详情页的「入方向」「出方向」中配置只对自己生效的主机规则，最多 200 条，字段与安全组规则相同。主机规则整体先于安全组规则匹配（内部同样按优先级、拒绝优先排序），适合在统一规则之外为单台主机放行或封禁。
- 主机规则与所引用安全组的规则合并后，每个方向最多 256 条。
- 主机既没有主机规则也没有引用安全组时，Agent 不过滤流量；有任一规则来源时开始过滤。

控制面会自动创建「默认安全组」，放行 TCP 22、TCP 3389 和 ICMP，来源为全部 IPv4 和 IPv6 地址。新注册的主机不会自动引用任何安全组，可以先自由配置主机规则，再按需引用默认安全组或其他安全组统一应用规则。默认安全组可以修改规则，但不能删除。

规则、成员变更后策略版本加一并立即推送给相关主机。主机详情的入方向、出方向页通过「应用」弹窗引用安全组，具体规则到对应安全组详情查看；入方向没有放行 SSH（Linux）或远程桌面（Windows）时会给出提示。

规则保存后立即下发并由 Agent 直接应用。

- **Linux**：Agent 在每块物理网卡挂载 TC eBPF 程序（clsact，入方向和出方向各一个），按合并后的规则过滤，并用连接跟踪表放行已建立连接的回包。Agent 启动前已建立的 TCP 连接继续保持。ICMP 差错报文、IPv6 邻居发现和非首个分片始终放行。规则更新时原子切换，不会出现半新半旧的状态。需要 root，以及支持 BTF 和 LRU map 的内核：5.10+ 或带回移补丁的 RHEL/CentOS 8（4.18.0-305 已验证）。Agent 退出，或主机既没有主机规则也退出全部安全组时卸载程序。
- **防失联回滚**：每次应用新规则后，Agent 每 5 秒尝试新建一条到控制面的连接。60 秒内一直失败时恢复到上一个已确认的版本（没有则停止过滤）。该版本不再重试，修改规则后会下发新版本。已建立的到控制面的连接不受新规则影响，回滚期间主机保持在线。
- **Windows**：执行端（WFP）尚未实现，Agent 收到规则后无法在本机执行。

## 本地运行

需要 Go 1.26+、Node.js 22 和 pnpm 11。以下命令从项目根目录运行。

启动控制面。下面用 Bash/Zsh 生成管理员密码，数据库默认保存在 `server/data/hostrules.db`。

```bash
export HOSTRULE_ADMIN_PASSWORD="$(openssl rand -hex 24)"
printf '管理员密码：%s\n' "$HOSTRULE_ADMIN_PASSWORD"
(cd server && go run .)
```

在另一个终端启动管理页面。

```bash
cd web
HUSKY=0 pnpm install --frozen-lockfile
pnpm exec vite
```

打开 [本地控制台](http://127.0.0.1:3006)，账号为 `admin`，密码为上一步生成的 `HOSTRULE_ADMIN_PASSWORD`。要体验同步，先在「主机列表 → 添加主机」选择 Windows 注册 `lab-01`（不需要真的在 Windows 上运行），再用本机回环地址启动 Agent。macOS 不能执行过滤，需要加 `-mode preview`。

```bash
go run ./agent/cmd/host-agent -server http://127.0.0.1:8080 -id lab-01 -mode preview
```

可以在「安全组」新建一个安全组并添加规则，例如入方向允许 TCP `443`，再让 `lab-01` 引用该安全组，或在主机详情的「入方向」「出方向」里直接给这台主机加主机规则。保存后立即下发并应用。

## 跨主机运行

启用 HTTPS 后，控制面用 `agent.identity-ca` 和 `agent.identity-key` 为每台主机签发客户端证书。Agent 通过 gRPC 连接时出示该证书，控制面据此确认主机身份。页面与 gRPC 仍共用同一端口；浏览器不携带客户端证书，只有 Agent 连接需要证书。管理会话有效期为 12 小时，服务重启后重新登录。心跳保存在内存中，服务重启后由 Agent 重新上报。

控制面按 `-c` 参数、`HOSTRULE_CONFIG` 环境变量、当前目录 `config.yaml` 的顺序查找配置文件，文件不存在时使用默认值。所有配置项都可以用环境变量覆盖：前缀 `HOSTRULE_`，层级和连字符换成下划线。密码等敏感项建议只用环境变量设置。完整配置项见 [server/config.yaml](server/config.yaml)。

| 配置项 | 环境变量 | 默认值或用途 |
| --- | --- | --- |
| `system.addr` | `HOSTRULE_SYSTEM_ADDR` | `127.0.0.1:8080` |
| `system.db-type` | `HOSTRULE_SYSTEM_DB_TYPE` | `sqlite`（默认）、`mysql` 或 `pgsql`，连接参数分别在 `sqlite`、`mysql`、`pgsql` 段配置 |
| `sqlite.path` / `sqlite.db-name` | `HOSTRULE_SQLITE_PATH` / `HOSTRULE_SQLITE_DB_NAME` | 数据库文件为 `data/hostrules.db` |
| `admin.password` | `HOSTRULE_ADMIN_PASSWORD` | 必填，24 到 512 字节 |
| `system.web-dir` | `HOSTRULE_SYSTEM_WEB_DIR` | 可选。设为 `web/dist` 后由 Gin 同源提供前端 |
| `system.tls-cert` / `system.tls-key` | `HOSTRULE_SYSTEM_TLS_CERT` / `HOSTRULE_SYSTEM_TLS_KEY` | 可选。为 Gin 提供 HTTPS 证书和私钥，也可以由反向代理终止 TLS |
| `agent.bin-dir` | `HOSTRULE_AGENT_BIN_DIR` | `bin`，存放各平台 Agent |
| `agent.ca` | `HOSTRULE_AGENT_CA` | 可选。私有 CA 证书路径，安装 Agent 时一并下发 |
| `agent.identity-ca` / `agent.identity-key` | `HOSTRULE_AGENT_IDENTITY_CA` / `HOSTRULE_AGENT_IDENTITY_KEY` | 启用 HTTPS 时必填。用于签发和校验 Agent 客户端证书 |
| `zap.level` / `zap.format` | `HOSTRULE_ZAP_LEVEL` / `HOSTRULE_ZAP_FORMAT` | `info` / `console`（或 `json`），日志写到标准输出 |

### 从旧版升级

旧版数据库（存在 `hr_meta` 表）在首次启动时自动迁移到新表结构：项目组、安全组和规则保留原 ID，主机改为数字 ID 并保留 Agent ID，安全组成员、抗攻击配置、SSH 主机密钥和策略版本号一并保留。启用主机证书后，已部署的 Agent 需要重新安装以领取证书。迁移在一个事务中完成，SQLite 和 PostgreSQL 上失败时数据库保持原样（MySQL 的建表语句会隐式提交，不能回滚）。升级前请先备份数据库。旧版的 `HOSTRULE_LISTEN`、`HOSTRULE_DATA_FILE`、`HOSTRULE_WEB_DIR`、`HOSTRULE_TLS_CERT`/`HOSTRULE_TLS_KEY` 和 `HOSTRULE_AGENT_TOKENS` 不再读取，请按上表改用新变量名。

远端 Agent 使用可验证的 HTTPS 地址，gRPC 与页面共用同一端口。使用反向代理时，保留 `/api` 路径，并将 gRPC 方法 `/hostrules.control.v1.Control/Connect` 以 HTTP/2 gRPC 转发到控制面。

### 构建 Agent

```bash
mkdir -p bin
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/host-agent-linux-amd64 ./agent/cmd/host-agent
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o bin/host-agent-windows-amd64.exe ./agent/cmd/host-agent
```

远程运行时，Agent 需要控制面签发的主机证书和私钥，例如 `./host-agent-linux-amd64 -server https://policy.example.com -id linux-lab -cert-file agent.crt -key-file agent.key`。本机回环 HTTP 调试只需 `-id`。Agent 默认直接应用规则。

## 构建与 API

```bash
go test ./...
mkdir -p bin
go build -o bin/host-rule-server ./server
(cd web && pnpm run build)
HOSTRULE_SYSTEM_WEB_DIR=web/dist ./bin/host-rule-server
```

API 遵循 Gin-Vue-Admin 的约定：HTTP 状态码固定为 200（未登录为 401），响应体为 `{"code": 0, "data": …, "msg": "…"}`，`code` 为 0 表示成功、7 表示失败，失败原因在 `msg`。列表接口接受 `page`、`pageSize`（最大 2048）、`keyword`，返回 `{list, total, page, pageSize}`。按 ID 查询用 `?ID=`，删除和修改在请求体中带 `ID`。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/api/base/login` | 获取管理员会话令牌，`{username, password}` |
| GET | `/api/user/getUserInfo` | 当前管理员信息 |
| POST | `/api/user/logout` | 注销会话 |
| POST / PUT / DELETE | `/api/projectGroup/createProjectGroup`、`updateProjectGroup`、`deleteProjectGroup` | 项目组增删改 |
| GET | `/api/projectGroup/findProjectGroup?ID=`、`getProjectGroupList` | 项目组查询 |
| POST | `/api/host/registerHost` | 注册主机 `{agentId, projectGroupId, platform}` |
| POST | `/api/host/issueHostIdentity` | 为 Windows 主机签发客户端证书，私钥只返回一次 |
| PUT | `/api/host/moveHost` | 调整项目组 `{ID, projectGroupId}` |
| PUT | `/api/host/setHostSecurityGroups` | 设置主机加入的安全组 `{ID, securityGroupIds}`，立即下发 |
| POST | `/api/host/installLinux` | 通过 SSH 安装 Linux Agent |
| GET | `/api/host/findHost?ID=`、`getHostList` | 主机及心跳，列表可按 `projectGroupId`、`securityGroupId` 筛选 |
| POST / PUT / DELETE | `/api/securityGroup/createSecurityGroup`、`updateSecurityGroup`、`deleteSecurityGroup` | 安全组增删改，删除前须移出关联主机 |
| GET | `/api/securityGroup/findSecurityGroup?ID=`、`getSecurityGroupList` | 安全组及其规则数、关联主机数 |
| POST / PUT / DELETE | `/api/securityRule/createSecurityRule`、`updateSecurityRule`、`deleteSecurityRule` | 规则增删改，立即下发 |
| GET | `/api/securityRule/getSecurityRuleList?securityGroupId=` | 按匹配顺序查询安全组规则 |
| POST / PUT / DELETE | `/api/hostRule/createHostRule`、`updateHostRule`、`deleteHostRule` | 主机规则增删改，带 `hostId`，立即下发 |
| GET | `/api/hostRule/findHostRule?ID=`、`getHostRuleList?hostId=` | 主机规则查询 |
| GET | `/api/securityRule/getEffectiveRules?hostId=` | 主机合并后生效的规则，`source` 为 `host` 或 `securityGroup` |
| GET / PUT | `/api/protection/findProtection?hostId=`、`saveProtection` | 主机抗攻击配置，保存后立即下发 |
| GET | `/api/flow/getFlowList` | 连接记录，支持按游标等待更新 |
| GET | `/api/flow/getTopology` | 网络拓扑 |
| GET | `/api/system/getDatabase` | 当前数据库设置 |
| POST | `/api/system/testDatabase` | 测试目标数据库连接 |
| POST | `/api/system/switchDatabase` | 复制当前数据并切换数据库，随后重启控制面 |
| gRPC | `/hostrules.control.v1.Control/Connect` | 双向传送策略、心跳、应用结果和连接记录 |

管理请求使用 `Authorization: Bearer <管理员会话令牌>`。远程 Agent 的 gRPC 连接使用主机客户端证书确认身份。接口说明以 swagger 注释形式写在 `server/api/v1` 的处理函数上。

前端基于 [Art Design Pro](https://github.com/Daymychen/art-design-pro)，原始许可保留在 [web/LICENSE](web/LICENSE)。路由与分层参考 [Gin-Vue-Admin](https://www.gin-vue-admin.com/guide/server/)。安全组语义参考 [阿里云安全组规则](https://help.aliyun.com/zh/ecs/user-guide/overview-44)。

## 项目组与 Agent 安装

在「项目组」创建分组，在「主机列表」注册主机或调整分组。未指定项目组的主机属于「默认分组」，它不能重命名或删除。项目组只用于筛选和展示，访问控制由主机规则和安全组决定。

项目交付目录附有前端构建和 Linux amd64、Linux arm64、Windows amd64 Agent。在已经设置管理员密码和 HTTPS 的环境中，可以从项目根目录运行 `HOSTRULE_SYSTEM_WEB_DIR=web/dist go run ./server`，直接用 Gin 提供控制台。服务端默认从 `bin/` 读取，也可用 `HOSTRULE_AGENT_BIN_DIR` 指定绝对路径。更新 Agent 源码后，可在控制面机器的项目根目录重新构建。

```bash
mkdir -p bin
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/host-agent-linux-amd64 ./agent/cmd/host-agent
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/host-agent-linux-arm64 ./agent/cmd/host-agent
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o bin/host-agent-windows-amd64.exe ./agent/cmd/host-agent
```

在「主机列表 → 添加主机」选择系统和项目组。Linux 使用当前控制台的 HTTPS 地址，目标主机须能访问并验证该地址。新注册的主机不加入任何安全组、不过滤流量，配置规则后开始过滤。Linux 默认使用 cgroup v2 根路径采集连接记录，Windows 安装命令需要管理员权限。

- **Linux**：输入 SSH 地址、端口、账号和密码。控制面自动记录首次连接的 SSH 主机密钥，后续同地址同端口的密钥发生变化时，安装会在发送密码前中止。安装需要 root 或无交互 sudo 权限。
- **Windows x64**：复制生成的命令到目标机 PowerShell。命令写入该主机的客户端证书和私钥，再用证书从控制面下载 Agent 并在当前窗口启动。需要管理员权限。

Linux 安装时由控制面签发主机证书并写入目标机，私钥不经过浏览器。重新安装会换发新证书，旧证书立即失效。SSH 密码只用于当次连接。安装结果表示 Linux systemd 服务已启动，主机连接状态可在列表中查看。

## gRPC 双向流与连接记录

- Agent 建立长连接后立即收到当前策略。主机规则、安全组规则、主机所关联安全组或抗攻击配置变更时，控制面沿现有连接推送快照。Agent 在同一条流上回报观察和应用版本。断线时 Agent 重试，重连会收到最新快照。
- Linux 使用 cgroup eBPF 捕获 IPv4 和 IPv6 **已建立的 TCP 连接**。未指定 `-cgroup` 时，Agent 自动查找或挂载 cgroup v2。连接采集与规则是否开始过滤无关。需要内核支持 cgroup v2、sockops BPF 和 ring buffer。不支持时页面显示「不支持」。安全组执行不依赖 cgroup，cgroup v1 主机也可以使用强制执行模式，只是不采集连接记录。
- Linux Agent 检测本机 auditd，并上报当前加载的审计开关、失败模式、缓冲区、审计规则和最近的审计事件。未找到 auditd 时，主机列表、主机详情和网络拓扑显示「请安装auditd」。已安装但未运行时显示「未启动」。没有自定义规则时，登录、认证等系统审计事件仍会记录，并显示在主机详情的「安全审计」页。事件按登录认证、凭据、账号管理、访问控制、系统调用、网络、加密、服务、审计服务、异常、完整性和其他分类，可按分类查看。控制面内存保留最近 4,096 条审计事件，重启后由 Agent 重新上报最近记录。连接采集不依赖 auditd。
- Windows 读取本机 WFP 安全审计事件 5156 和 5157，区分入站、出站、操作结果和应用。采集进程需要读取 Security 日志的权限。在已获准开启审计的 Windows 测试机上，可以用管理员 PowerShell 设置该子类别。
  
  ```powershell
  auditpol.exe /set '/subcategory:{0CCE9226-69AE-11D9-BED3-505054503030}' /success:enable /failure:enable
  ```

- 「连接记录」页面可按项目组、主机和方向筛选，主机详情页只显示该主机的记录。控制面内存保留最近 8,192 条记录，重启后重新积累。记录仅含连接元数据。Agent 使用有界队列，超过容量时会丢弃事件并显示计数。
- 通过私有 CA 部署时，手动启动 Agent 可传 `-ca-file /path/to/ca.crt`。控制面设置 `HOSTRULE_AGENT_CA=/path/to/ca.crt` 可在 Linux SSH 安装包和 Windows 安装命令中带入该公开证书。Windows 私有 CA 安装命令使用系统的 `curl.exe` 进行校验和下载。

## 抗攻击（Linux XDP）

抗攻击用于缓解 SYN/UDP/ICMP 洪水和端口扫描，与访问控制无关：访问控制使用主机规则和安全组，抗攻击在网卡驱动层先于访问控制限速。在 Linux 主机详情页的「抗攻击防护」按主机配置，修改后自动保存并立即下发，启用时需二次确认。旧版的全局或项目组配置升级时复制到所覆盖的每台主机。Agent 需要受管 cgroup v2 和显式配置的入站网卡，例如 `-cgroup /sys/fs/cgroup/lab -xdp-iface eth0`。通过 SSH 安装时按系统默认路由识别 XDP 网卡。XDP 使用网卡的 generic 模式在 L3 协议处理前判定，ARM64 和 AMD64 构建均可使用。内核需支持 XDP BPF link 与 BPF 原子操作。建议以 root 在专用测试网卡上验证后再启用。

- SYN、UDP 和 ICMP Echo 分别支持每来源地址与每网卡每秒限额。TCP 总 SYN 限额控制新建连接的入站速率，可缓解连接耗尽压力。
- 扫描限制统计每个来源在一秒内访问的不同 TCP 目标地址和端口。已建立 TCP 的普通 ACK 继续通过。ICMPv6 邻居发现和 ICMP 报错流量继续通过。
- 页面显示各原因的丢弃计数。默认关闭。填 0 可关闭该攻击类别的相应限额；停止 Agent 或禁用防护会释放 XDP 链接。长期持有已建立连接消耗应用资源的情况需要在服务端另行处理。

XDP 对常规 IPv4/IPv6 以太网流量生效。它在主机网卡处理入站包，无法收回包到达网卡前已占用的上游带宽。
