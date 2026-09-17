# config-editor（配置治理中心）

基于 Web 的配置文件在线编辑器（B/S 架构），用于集中管理服务器上的 YAML / JSON / TOML / INI 等配置文件：在线编辑、语法校验、全文搜索、版本历史、批量替换、审计追踪于一体。单个 Go 二进制交付，无外部依赖。

## 功能特性

### 编辑与校验
- **语法高亮编辑器**（CodeMirror）：多标签页、撤销/重做、JSON 格式化、深浅主题
- **实时语法校验**：YAML / JSON / TOML / INI / .conf / .cfg / .env / .properties，错误行内标红 + 行号定位
- **自动保存草稿**：编辑 30 秒后自动保存服务端草稿，异常关闭后打开文件时提示恢复；正常保存后草稿自动清除（7 天过期）
- **原子写入**：所有落盘走 `rename(2)`，写一半断电不会损坏原文件

### 版本管理
- **历史版本**：每次保存/删除/恢复自动生成快照（每文件保留最近 100 版），支持版本列表、side-by-side 对比、一键恢复
- **Git 自动备份**：若配置根目录是 git 仓库，每次变更自动 commit（best-effort）
- **保存冲突检测**：ETag 乐观锁，他人已修改时拒绝覆盖并提示刷新

### 文件管理
- **文件树**：多根目录、目录筛选、收藏 / 最近访问（服务端按用户同步）
- **新建 / 重命名 / 删除 / 复制 / 上传 / 下载**：单文件下载、目录打包 ZIP、批量上传（含语法校验）
- **全局搜索替换**：字面量 / 正则、大小写开关、文件名 glob 过滤、替换前 diff 预览（dry-run）

### 安全
- 会话认证（HttpOnly Cookie）+ CSRF 保护 + 登录限流（IP 限速 + 账号冻结）
- 密码 bcrypt 哈希存储（`data/users.json`），支持在线修改密码（修改后强制吊销其他会话）
- 路径安全：防目录穿越 / 符号链接逃逸 / 空字节注入
- 组权限：`ad` / `ts` 受限用户只能访问本组目录（roots 配法有讲究，见下方「多根目录与组权限的配法」）
- 操作审计：JSONL 审计日志（管理员可查），按用户/操作/路径过滤

### 运维
- `/healthz` 健康检查、`/version` 版本信息、`/metrics` Prometheus 指标（管理员）
- 会话持久化：服务重启不掉线（`data/sessions.json`）
- 单二进制（go:embed 前端资源）、零 CGO、distroless 容器镜像、systemd 单元文件（含沙箱加固）

## 快速开始

```bash
# 构建
make build

# 本地运行（管理根目录为 ./demo-data，账号 admin/admin123）
mkdir -p demo-data
./config-editor -pass yourpass demo-data=./demo-data

# 或用环境变量
CONFIG_EDITOR_PASS=yourpass CONFIG_EDITOR_ROOT=/etc/myapp ./config-editor
```

访问 `http://127.0.0.1:8080`。

## 配置项

| Flag | 环境变量 | 默认 | 说明 |
|------|---------|------|------|
| `-host` | `CONFIG_EDITOR_HOST` | `127.0.0.1` | 监听地址 |
| `-port` | `CONFIG_EDITOR_PORT` | `8080` | 监听端口 |
| `-user` | `CONFIG_EDITOR_USER` | `admin` | 管理员用户名 |
| `-pass` | `CONFIG_EDITOR_PASS` | `admin123` | 管理员密码（首次启动 seed 为 bcrypt） |
| `-ad_pass` | `CONFIG_EDITOR_AD_PASS` | 空 | `ad` 组用户密码 |
| `-ts_pass` | `CONFIG_EDITOR_TS_PASS` | 空 | `ts` 组用户密码 |
| `-audit` | `CONFIG_EDITOR_AUDIT` | `audit.log` | 审计日志路径，空禁用 |
| `-data-dir` | `CONFIG_EDITOR_DATA_DIR` | `./data` | 用户/会话/偏好持久化目录 |
| `-tls-cert` / `-tls-key` | `CONFIG_EDITOR_TLS_*` | 空 | TLS 证书（成对提供） |
| `-no-git` | `CONFIG_EDITOR_NO_GIT` | `false` | 禁用 git 自动备份 |
| `-max-body` | `CONFIG_EDITOR_MAX_BODY` | `10MB` | 请求体大小上限 |
| 位置参数 / `CONFIG_EDITOR_ROOT` | — | `/opt/config/afx` | 配置根目录，可多个：`label1=/path label2=/path` |

密码修改后存于 `data/users.json`（bcrypt）；忘记密码时删除该文件并重启即可用环境变量密码重新 seed。

### ⚠️ 多根目录与组权限的配法

`ad` / `ts` 组用户的目录树过滤逻辑（`tree.go` 的 `FilterTree`）是：**只显示根节点下与组同名的子目录**。因此 roots 必须配成**一个父级根目录**，其下用组名命名子目录：

```bash
# 正确：单根，第一层子目录名 = 组名
./config-editor gfx=/opt/config/gfx        # 下有 ad/ ts/ 子目录

# 错误：把 ad、ts 各配成独立根 —— ad/ts 用户登录后树为空
./config-editor ad=/opt/config/gfx/ad ts=/opt/config/gfx/ts
```

错误配法下两个根的子目录全是程序名（`ets_msg`、`g-api`…），`FilterTree` 按 `child.Name == group` 匹配不到任何节点，`ad` / `ts` 账号登录后什么都看不到（admin 不受影响）。

> 实例：gfx-prod builder 上线时即踩过此坑（2026-09-15 修正，备份 `/root/config-editor.service.bak-20260915`），修正后逐账号验证：ts 只见 ts 子树、ad 只见 ad 子树、admin 全可见。

## HTTP API 一览

| 方法 | 路径 | 说明 |
|------|------|------|
| GET/POST | `/api/file?path=` | 读取 / 保存文件（POST 支持 If-Match 乐观锁） |
| DELETE | `/api/file?path=` | 删除文件（先存快照） |
| POST | `/api/file/new` `/api/file/rename` `/api/dir/new` `/api/copy` | 新建 / 重命名 / 建目录 / 复制 |
| GET/POST | `/api/search` `/api/replace` | 搜索 / 替换（`?dry_run=1` 预览） |
| GET | `/api/history?path=[&id=]` | 版本列表 / 单版本内容 |
| POST | `/api/history/restore` | 恢复到指定版本 |
| GET | `/api/download?path=` | 下载文件 / 目录 ZIP |
| POST | `/api/upload` | 批量上传（multipart，`path` + `files`） |
| PUT/GET/DELETE | `/api/draft` | 草稿 保存/读取/丢弃 |
| POST | `/api/user/password` | 修改密码（吊销其他会话） |
| GET/PUT | `/api/user/prefs` | 用户偏好（收藏/最近）同步 |
| GET | `/api/tree` `/api/audit` `/healthz` `/version` `/metrics` | 树 / 审计（admin）/ 健康 / 版本 / 指标（admin） |

## 部署

- **Docker**：`make docker`（distroless 镜像，非 root 运行）
- **systemd**：见 `config-editor.service`（低权限用户 + 全套沙箱加固，凭据走 `/etc/config-editor.env`）
- 建议 TLS 由前置 nginx/caddy 终结，服务监听 127.0.0.1

## 开发

```bash
make test        # 单元 + 集成测试
make test-cover  # 覆盖率（-race）
make vet         # go vet
make fuzz        # 路径解析模糊测试
```

技术栈：Go 1.23+（标准库 net/http）、原生 JS + CodeMirror 5（go:embed 内嵌）、bcrypt、yaml.v3、BurntSushi/toml。
