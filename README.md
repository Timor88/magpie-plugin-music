# Music for Magpie

在 [Magpie](https://usemagpie.ai/) 里搜索、播放和保存音乐，也可以让智能体通过 MCP 查歌、读歌单、查歌词。插件自带本地服务，随 Magpie 启动和退出，无需另开终端或运行 Docker。

**[下载 macOS Apple Silicon 安装包](https://github.com/Timor88/magpie-plugin-music/releases/download/v0.3.0/magpie-plugin-music-0.3.0-darwin-arm64.zip)** · [下载洛雪音源 JS](https://github.com/Timor88/magpie-plugin-music/releases/download/v0.3.0/magpie-music.js) · [所有版本](https://github.com/Timor88/magpie-plugin-music/releases)

[安装](#安装) · [洛雪音乐助手](#洛雪音乐助手) · [扫码登录](#扫码登录) · [MCP 工具](#mcp-工具) · [源码构建](#源码构建)

![Music 发现页，包含搜索、音质选择、热门歌曲、歌词和播放入口](docs/images/discover.png)

## 安装

预编译包适用于配备 Apple 芯片的 Mac。先安装 Magpie，使用预编译包时无需安装 Go、Node.js 或 npm。Intel Mac 和其他平台需要自行构建，暂未验证。

1. 从 [Releases](https://github.com/Timor88/magpie-plugin-music/releases/latest) 下载名称以 `darwin-arm64.zip` 结尾的文件。GitHub 自动生成的 Source code 仅包含源码。
2. 解压后，把 **整个 `music` 文件夹** 移到长期保留的位置，例如 `~/MagpiePlugins/music`。打开后应能直接看到 `package.json`、`bin` 和 `dist`。
3. 打开 Magpie 的「插件」页面，添加这个本地目录并启用 Music。Magpie 会引用原目录，安装后请保留它。
4. 打开侧边栏的 **Music**。看到「服务在线」后，搜索一首歌，点击「播放」。公开搜索无需登录。

如果已放到上面的示例路径，也可以用命令行添加插件。

```sh
/Applications/magpie.app/Contents/MacOS/magpie plugin add "$HOME/MagpiePlugins/music"
```

**升级**时先停用 Music，备份并替换原目录，保持路径一致。重新启用后按 ⌘R 刷新页面。预编译程序使用本地临时签名，未经 Apple 公证。请核对发布页提供的 SHA-256，或从源码构建。

## 搜索和播放

- 「多平台」同时搜索网易云音乐、QQ 音乐和 Apple Music。也可以选择单个平台，查找单曲、专辑、歌单，或粘贴支持的分享链接。
- 通过「热门歌曲」和「排行榜」发现音乐。点击「歌词」查看歌词，点击「保存」将音频写到本机，再到「下载记录」查看。
- 插件能列出 13 个来源。各平台支持的搜索类型、音质、试听和保存能力不同，实际结果取决于账号、地区与平台授权。请仅保存有权下载的内容。

<details>
<summary>查看平台 ID，供 MCP 和 REST 调用</summary>

| 平台 | ID | 平台 | ID |
| --- | --- | --- | --- |
| 网易云音乐 | `netease` | QQ 音乐 | `qq` |
| Apple Music | `apple` | 酷狗音乐 | `kugou` |
| 酷我音乐 | `kuwo` | 咪咕音乐 | `migu` |
| 汽水音乐 | `soda` | Spotify | `spotify` |
| 千千音乐 | `qianqian` | JOOX | `joox` |
| 哔哩哔哩 | `bilibili` | 5sing | `fivesing` |
| Jamendo | `jamendo` | | |

</details>

## 扫码登录

打开 **Music → 账号管理**，选择平台，使用对应手机 App 扫码并核对授权信息。二维码过期后可以刷新，返回账号列表会取消本次登录。

| 平台 | 扫码方式 |
| --- | --- |
| 网易云音乐 | 网易云音乐 App |
| QQ 音乐 | 手机 QQ 或微信，两种方式共用一个账号位 |
| 酷狗音乐 | 酷狗音乐 App |
| 哔哩哔哩 | 哔哩哔哩 App |

![账号管理页，展示四个平台和五种扫码方式](docs/images/accounts.png)

- **检测**会查询登录状态和会员权益。重新启动后显示「已保存 · 待验证」时可以手动检测。QQ 音乐和酷狗音乐的结果仅供参考，网络异常时会保留登录凭据。
- **退出**会移除本机保存的该平台凭据。每个平台只保留一个账号，切换前请先退出。手机端登录和下载文件不受影响。
- **登录凭据**按 Magpie 配置目录分别保存在 macOS 钥匙串中。钥匙串不可用时不会回退到明文存储。其他系统暂不支持保存登录。
- **从 0.1.x 升级**后请重新扫码。插件不再读写 `music/cookies.json`，不会自动迁移或删除旧文件。若曾手动配置，请妥善处理原文件。

> 请勿分享二维码、Cookie 或带鉴权参数的播放链接。账号管理请求需要本地页面令牌，MCP 不提供登录、退出或读取 Cookie 的工具。网易云旧版播放地址接口强制走 HTTPS，媒体请求和跨平台请求会剥离网易云登录 Cookie。

## 洛雪音乐助手

先在同一台电脑安装并启用 Music v0.3.0。使用默认端口 `1201` 和全部五个平台时，可直接下载 [magpie-music.js](https://github.com/Timor88/magpie-plugin-music/releases/download/v0.3.0/magpie-music.js)，在洛雪的「设置 → 自定义源管理 → 本地导入」中选择该文件，再选用 **Magpie Music**。脚本依赖本机插件提供音频。

如需自定义端口或平台，在 Music 网页打开「洛雪音源」，选择网易云、QQ 音乐、酷我、酷狗或咪咕，按需启用音质降级并保存。复制在线导入地址，或点击「下载音源 JS」把脚本保存在本机的 `~/Downloads`。

1. 在洛雪音乐助手桌面版的设置里打开自定义源管理。选择在线导入，粘贴网页显示的地址，默认是 `http://127.0.0.1:1201/lx/music.js`。也可从本地导入刚保存的 JS。
2. 选择 **Magpie Music** 作为音乐来源。在洛雪搜索并播放，下载的音频保存到洛雪自己的下载目录。
3. 在使用期间保持 Magpie 和 Music 运行。更改本地端口或启用的平台后，请重新导入脚本。更改音质降级选项只需重新请求播放地址。切换账号或服务重启后，已有链接可能失效，重新播放即可。

洛雪负责搜索、列表、歌词、播放器和下载。脚本只请求播放地址，使用本机服务中的账号状态，不携带账号 Cookie。服务只接受指定平台和歌曲标识，返回临时的本机音频地址。该地址支持 HEAD 和单段 Range 请求。请勿公开端口或分享播放地址。

支持 128k、320k、flac 和 flac24bit 对应的档位，QQ 音乐最高声明 flac。允许降级时只按同一首歌向下尝试，实际音质和可用性取决于平台及授权。咪咕使用版权 ID 匹配，无法精确匹配时不替换其他版本。此功能限同机使用。

洛雪的「自动换源」独立于插件的音质降级。如果希望保留指定平台或专辑版本，请在洛雪的播放和下载设置中关闭自动换源。下载时若需要指定编码或码率，建议同时关闭插件的音质降级，避免洛雪显示的所选档位与实际文件不一致。

## MCP 工具

在 Magpie 的「资源库 → MCP」中选择 Music 工具，分配给需要的智能体。使用聚合入口时请启用内置 Plugin tools。建议只给受信任的智能体开放可写入本机文件的 `download`。

可以直接对智能体说：

> 在网易云和 QQ 音乐搜索「晴天」，按来源列出前五条，给出歌手、专辑和歌曲 ID。
>
> 查看第二首歌的歌词，再查一下这个平台提供哪些音质。

当本地插件目录名为 `music` 时，默认单插件 MCP 地址为 `http://127.0.0.1:3425/mcp/magpie/tools/music`。如果调整过网关或插件名，以 Magpie 显示的地址为准。单插件入口使用下表中的名称，聚合入口通常带 `music_` 前缀。

| 工具 | 用途 | 主要参数 | REST 路径 |
| --- | --- | --- | --- |
| `platforms` | 列出来源及能力 | 无 | `platforms` |
| `search` | 搜索或解析分享链接 | `q`、`sources?`、`type?` | `music/search` |
| `lyrics` | 获取歌词 | `source`、`id` | `music/lyric` |
| `qualities` | 查询可用音质 | `source`、`probe?` | `music/qualities` |
| `url` | 获取临时播放地址 | `source`、`id`、`quality?` | `music/url` |
| `download` | 保存到本机并返回路径 | `source`、`id`、`quality?`、`name?`、`artist?` | `POST music/download` |
| `playlist` | 读取歌单 | `source`、`id` | `playlist/detail` |
| `album` | 读取专辑 | `source`、`id` | `album/detail` |
| `charts` | 列出排行榜 | `sources?` | `ranking/toplists` |
| `chart` | 读取榜单曲目 | `source`、`id` | `ranking/toplist` |
| `hot` | 获取热门歌曲 | `source` | `ranking/hot` |

`?` 表示可选参数。搜索类型可填 `song`、`album` 或 `playlist`。MCP 的 `sources` 接受字符串数组，列表工具的 `limit` 默认 10，最多 50。后续调用请配对使用同一条结果的 `source` 和字符串 `id`。

## 本地服务与设置

打开 **Music 右上角 → 设置**，可以查看实际下载目录、修改默认音质和本地服务端口。窄屏时点击右上角的调节图标。网页与 MCP 共用这些设置。

1. 填写下载路径，例如 `~/Music/收藏`。保存时会尝试创建目录并检查写入和硬链接支持。原来的文件仍在原目录。
2. 选择默认音质。发现页的音质下拉框仍可临时切换音质。端口通常无需修改，如有冲突请填写 1024 至 65535 之间的空闲端口。
3. 等当前播放和下载完成后点击「保存设置」。Magpie 会重启插件，页面会自动重连。修改端口后，浏览器书签也要更新。点击「恢复默认」只会填入默认值，需要再次保存才会生效。

通过 Magpie 启动的 Music 使用本机 Magpie 命令行工具保存选项。单独启动 Go 服务或无法定位 Magpie 配置时，面板只显示当前值。也可在「插件 → 已安装 → Music → 选项」中修改后重新启用插件。

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `port` | `1201` | 本地页面与 REST 服务端口，独立于 Magpie MCP 网关 |
| `downloadDir` | 留空，使用 `~/Music/Magpie` | 使用支持硬链接的本地目录，接受绝对路径或 `~/` 开头的路径 |
| `quality` | `auto` | 也可选择 `standard`、`high`、`lossless`、`hires`、`preview` |

下载文件遇到同名时自动编号。单个文件上限 256 MiB，「下载记录」显示目录中最近的 100 个音频文件。

服务仅监听 `127.0.0.1`。本机其他程序也能访问页面和 REST 接口，请勿将端口转发到公网。默认页面地址为 `http://127.0.0.1:1201/`。上表 REST 路径相对于 `/api/v1/`，默认使用 GET。

```sh
curl -fsS http://127.0.0.1:1201/healthz

curl -fsSG http://127.0.0.1:1201/api/v1/music/search \
  --data-urlencode 'q=晴天' -d 'sources=netease' -d 'sources=qq'

curl -fsS 'http://127.0.0.1:1201/api/v1/music/qualities?source=qq'
```

REST 还提供 `music/stream`、`music/lyric/file`、`playlist/recommend` 和 `downloads`。下载请求使用 POST、查询参数和请求头 `X-Music-Client: local`。接口不接受任意音频 URL 或自定义 `extra` 对象。

## 常见问题

**为什么网易云搜索结果较少？** 未登录时，上游库会过滤部分不可用曲目。可以扫码登录后重试。多平台搜索会保留成功来源的结果，`failed_sources` 列出失败来源。所有来源请求失败时返回 HTTP 502。

**为什么只能试听？** 平台可能只返回试听片段。可以通过 `qualities` 检查可用音质，登录和切换音质都不会改变平台授予的权限。

**页面提示重新打开或连接失败怎么办？** 先刷新 Music，再检查 `/healthz`。若端口已被占用，请在插件选项中换一个空闲端口，重新启用并刷新。

**为什么升级后需要重新允许访问钥匙串？** 程序更新后 macOS 可能重新请求授权。请先核对程序来源。若钥匙串已锁定，解锁后重启插件。

## 源码构建

TypeScript 入口负责注册工具并启动 Go 子进程。Go 服务内嵌网页，提供 REST 接口并管理登录凭据。Magpie 提供 Bun 运行环境，宿主关闭后 Go 进程随之退出。

需要 Go 1.25.1 或以上、Node.js 22、npm 和 tar。macOS 构建还需安装 Xcode 命令行工具以支持 CGO。

```sh
git clone https://github.com/Timor88/magpie-plugin-music.git
cd magpie-plugin-music
npm ci
npm test
npm run release
```

在 Magpie 中添加生成的 `release/music` 目录。构建脚本只生成当前系统和架构的程序。请在独立的源码目录里构建，避免覆盖正在运行的插件。

| 验证命令 | 覆盖范围 |
| --- | --- |
| `npm test` | TypeScript 检查、构建、Go 和 Node.js 测试 |
| `npm run test:host` | 使用本机 Magpie 缓存中的 Bun 和宿主，测试工具发现、参数和进程退出 |
| `npm run test:page` | 使用 Chrome 联网测试嵌入页面、搜索、试听、账号面板和下载列表 |
| `npm run test:accounts` | 使用 Chrome 联网测试五种二维码的显示、等待与取消，无需扫码 |
| `MUSIC_TEST_KEYCHAIN=1 go test -count=1 -run TestKeychainRoundtrip` | 在 macOS 钥匙串中读写并删除独立的临时测试条目 |

## 致谢与许可

音乐接口基于 [go-music-api](https://github.com/guohuiyuan/go-music-api) 和 [music-lib](https://github.com/guohuiyuan/music-lib)。插件启动方式参考了 [RSSHub 的 Magpie 集成](https://github.com/DIYgod/RSSHub/tree/master/lib/magpie)。这是一个独立项目，与各音乐平台无隶属关系。

本项目采用 [AGPL-3.0-only](LICENSE)。依赖及第三方许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
