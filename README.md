# Music for Magpie

在 [Magpie](https://usemagpie.ai/) 里搜索、播放和保存音乐，也可以让智能体通过 MCP 查歌、读歌单、查歌词。插件自带本地服务，随 Magpie 启动和退出，无需另开终端或运行 Docker。

**[下载 macOS Apple Silicon 安装包](https://github.com/Timor88/magpie-plugin-music/releases/download/v0.3.0/magpie-plugin-music-0.3.0-darwin-arm64.zip)** · [下载洛雪音源 JS](https://github.com/Timor88/magpie-plugin-music/releases/download/v0.3.0/magpie-music.js) · [所有版本](https://github.com/Timor88/magpie-plugin-music/releases)

[安装](#安装) · [平台能力](#平台能力) · [洛雪音乐助手](#洛雪音乐助手) · [扫码登录](#扫码登录) · [Spotify 浏览器登录](#spotify-浏览器登录) · [手动登录](#手动登录) · [MCP 工具](#mcp-工具) · [源码构建](#源码构建)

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

- 默认启用**网易云音乐、酷我音乐、咪咕音乐**。三家都可以免登录搜索、播放部分曲目。音质和可播放时长取决于曲目、地区及授权。
- 搜索框下方的液态玻璃菜单只显示已启用的音源。打开页面时默认选中第一家。点平台名或用左右方向键切换，音源较多时可横向滑动。
- 点菜单旁的「＋」或「音乐设置 → 管理音源」，勾选平台后点「保存音源」。至少保留一个，可用「恢复默认」重新选中默认三家。配置保存在插件数据目录的 `music/sources.json`，立即生效并在重启后保留。账号、个人歌单授权和洛雪音源开关各自独立。
- 网页搜索、热门歌曲、排行榜和推荐歌单使用当前音源。移除当前音源会自动选中剩余的第一家。MCP 未指定音源时仍聚合已启用的平台。
- 通过「热门歌曲」和「排行榜」发现音乐。歌曲右侧依次是详情、歌词、保存和播放按钮。点击歌名也可以播放或暂停。
- 导航、搜索栏、操作按钮和悬浮播放器采用液态玻璃效果，跟随系统切换深浅色。拖动底部滑杆或聚焦后按方向键调整播放进度。宽屏可调音量，窄屏保留静音键。
- 「下载记录」显示当前下载目录中最近修改的 100 个音频文件，可以按文件名筛选、刷新列表或进入设置更改目录。返回「发现」会重新加载之前的搜索或榜单。
- 插件能列出 13 个来源。各平台支持的搜索类型、音质、试听和保存能力不同，实际结果取决于账号、地区与平台授权。请仅保存有权下载的内容。

## 平台能力

网页点「平台能力」可按名称、平台 ID 和功能筛选。表头保持横排，横向滚动时左侧平台列固定。点击平台名可检测音质。未启用的平台点「添加音源」并保存后，就能在该平台搜索或按 ID 打开歌单与专辑。歌曲行的调节按钮可查询音质和临时播放地址。临时地址可能包含授权信息，请勿公开分享。

![平台能力筛选与对照表](docs/images/platforms.png)

下表按功能分组，避免在手机上挤成十几列。「全部」表示该组功能均已接入，— 表示不支持。能否获取完整音频、歌词或曲目取决于平台、账号和地区。千千音乐和 Jamendo 的歌单搜索有时返回空结果，可改用 ID 或公开链接。

| 平台 | 单曲 | 歌单 | 专辑 |
| --- | --- | --- | --- |
| 网易云音乐 `netease` | 全部 | 全部 | 全部 |
| QQ 音乐 `qq` | 全部 | 全部 | 全部 |
| 酷狗音乐 `kugou` | 全部 | 全部 | 全部 |
| 酷我音乐 `kuwo` | 全部 | 全部 | 全部 |
| 咪咕音乐 `migu` | 全部 | 无推荐 | 全部 |
| 汽水音乐 `soda` | 全部 | 无推荐 | 全部 |
| Apple Music `apple` | 仅试听下载 | 无推荐 | 全部 |
| Spotify `spotify` | 仅试听下载 | 全部 | 全部 |
| 千千音乐 `qianqian` | 全部 | 无推荐，搜索不稳定 | 全部 |
| JOOX `joox` | 全部 | 无推荐 | 全部 |
| 哔哩哔哩 `bilibili` | 全部 | 无推荐 | — |
| 5sing `fivesing` | 全部 | 无推荐 | — |
| Jamendo `jamendo` | 全部 | 无推荐，搜索不稳定 | 全部 |

### 个人歌单、扫码登录和歌单分类

| 平台 | 个人歌单 | 扫码登录 | 歌单分类 |
| --- | --- | --- | --- |
| 网易云音乐 | ✓ | ✓ | ✓ |
| QQ 音乐 | ✓ | QQ / 微信 | ✓ |
| 酷狗音乐 | ✓ | ✓ | ✓ |
| 酷我音乐 | — | — | ✓ |
| 咪咕音乐 | — | — | ✓ |
| 千千音乐 | — | — | ✓ |
| 汽水音乐 | Cookie 登录 | 暂不可用 | ✓ |
| Apple Music | — | — | ✓ |
| Spotify | 内嵌网页或官方 OAuth | — | ✓ |
| JOOX | — | — | ✓ |
| 哔哩哔哩 | — | ✓ | — |
| 5sing、Jamendo | — | — | — |

- 在「发现 → 歌单分类」选择平台，可按分类名称或分组筛选。点击标签浏览歌单，打开歌单可播放歌曲。部分平台的分类列表会随地区、登录状态或网络变化。网易云公开分类歌单会按分类、页码和每页条数在内存中复用一分钟。个人歌单不缓存。
- 在「账号管理」登录后，点击账号旁的「我的歌单」。也可以先选平台，再点发现页的「我的歌单」。QQ 音乐返回的 `profile:favorites` 和 `profile:dir:…` 可直接用于读取歌单。
- Spotify 推荐使用[浏览器登录](#spotify-浏览器登录)。汽水音乐和 Spotify 也可以[手动登录](#手动登录)。保存后重启可继续使用，凭据过期时可更新。汽水音乐暂不支持扫码。
- **MCP 默认无法读取个人歌单。** 如需分享，点击特定账号的「授权 MCP → 允许读取」。所有可使用该插件的智能体都能读取该平台的歌单名称、ID 和曲目，可点「撤销 MCP」关闭。更新凭据、切换账号、退出或重启插件后需重新授权。公开歌单仍可匿名读取。
- MCP 的 `qr_login` 提供本机扫码入口，由用户在本机浏览器打开并确认。二维码、登录会话和凭据均不会返回给智能体。请勿把 Cookie、令牌或二维码发到聊天中。

![网页歌单分类筛选](docs/images/categories.png)

### Web 和 MCP 对照

| 功能 | 网页入口 | MCP 调用 | 筛选值 |
| --- | --- | --- | --- |
| 单曲搜索 | 搜索框选单曲 | `search(type=song)` | `search` |
| 下载 | 歌曲行的保存按钮 | `download` | `download` |
| 歌词 | 歌曲行的歌词按钮 | `lyrics` | `lyrics` |
| 歌曲解析 | 粘贴歌曲链接 | `resolve(type=song)` | `song_link` |
| 歌单搜索 | 搜索框选歌单 | `search(type=playlist)` | `playlist_search` |
| 歌单推荐 | 发现 → 推荐歌单 | `recommend` | `recommend` |
| 歌单歌曲 | 点歌单或输入 ID | `playlist` | `playlist` |
| 歌单链接解析 | 粘贴歌单链接 | `resolve(type=playlist)` | `playlist_link` |
| 专辑搜索 | 搜索框选专辑 | `search(type=album)` | `album_search` |
| 专辑歌曲 | 点专辑或输入 ID | `album` | `album` |
| 专辑链接解析 | 粘贴专辑链接 | `resolve(type=album)` | `album_link` |
| 个人歌单 | 我的歌单 | `user_playlists` | `user_playlists` |
| 扫码登录 | 账号管理 | `qr_login` | `qr_login` |
| 歌单分类 | 歌单分类 → 选择标签 | `playlist_categories`、`category_playlists` | `playlist_categories` |

粘贴公开分享链接后点击「解析」，默认自动识别类型。也可在类型菜单中指定单曲、歌单或专辑。MCP 的 `resolve` 使用参数 `q` 接收链接，返回 `resolved_type`、曲目列表和可用的歌单或专辑资料。旧版 `search` 仍可解析链接。

网页和 MCP 共用 `platforms` 的能力数据。传入 `feature` 可筛选上表中的某项功能，传入 `source` 可限定平台。返回的 `capabilities` 使用 `supported`（已接入）、`unsupported`（不支持）、`preview`（仅试听）、`unstable`（不稳定）。筛选会保留仅试听和不稳定的平台。

## Spotify 浏览器登录

### 内嵌登录（免填 Client ID）

在 macOS 14 或更高版本打开 **Music → 账号管理 → Spotify → 内嵌登录**。在 Music 自带的 WebKit 窗口核对 Spotify 域名，在官网完成登录。验证成功后窗口会打开 Spotify 网页歌单。关闭窗口后，可从「网页歌单」再次打开。没有 API 授权时，已启用 Spotify 音源的「我的歌单」也会打开网页入口。

- 参考 [Spotube 社区插件](https://github.com/ShubhamTaple/SpotifyMetadataProviderForSpotube/blob/560faa0bc62de43de129d95da50d2e7b7e1501c4/src/services/auth.ht#L187-L226) 的内嵌窗口交互。会话由独立的 [WebKit 网站数据区](https://developer.apple.com/documentation/webkit/wkwebsitedatastore) 管理。插件数据目录中的 `spotify-web.id` 是随机的本机数据区标识。Music 服务仅接收状态，不读取密码、Cookie 或网页令牌。
- 重启恢复时检查会话，登录后每 30 分钟访问官网状态页，自动接受网站下发的会话更新。可在关闭窗口后点「检测网页」。网络异常时保持待确认并重试。Spotify 要求重新验证时，需要再次登录。网页续期由网站决定，无法保证一直有效。
- 「退出网页」清除该独立窗口的所有网站数据，包括在该窗口内使用的第三方登录。系统浏览器和 OAuth 授权不受影响。若登录提供商限制内嵌登录，可使用邮箱或切换至官方 OAuth。
- 网页登录只在 Spotify 官网内生效。要在 Music 列表或通过 MCP 读取私人歌单，请使用下方 API 授权。两种登录可以使用不同账号。MCP 无权操作网页窗口，访问 API 账号的歌单需另行授权。

### 官方 OAuth（备选）

Client ID 是 Spotify 分给应用的公开编号。官方登录使用个人应用的 [OAuth 授权码与 PKCE](https://developer.spotify.com/documentation/web-api/tutorials/code-pkce-flow)，不读取浏览器 Cookie。按 [Spotify 的应用说明](https://developer.spotify.com/documentation/web-api/concepts/apps)，使用 Web API 需要 Premium。

1. 在 **Music → 账号管理 → Spotify → 官方 OAuth** 中复制回调地址。默认是 `http://127.0.0.1:1201/oauth/spotify/callback`，插件端口变化时请以页面显示为准。
2. 点击「打开 Spotify 开发者后台」，在 [Dashboard](https://developer.spotify.com/dashboard) 点击 **Create app** 或选择已有应用。选择 Web API，将地址加入 **Redirect URIs** 并保存。[回调规则](https://developer.spotify.com/documentation/web-api/concepts/redirect_uri)要求使用明确的回环 IP，不能改成 localhost。
3. 复制应用概览页的 **Client ID** 到 Music。无需 Client Secret。点「登录 Spotify」，在系统浏览器核对账号和权限，允许读取私人歌单。保持 Music 的授权窗口打开，五分钟内完成。
4. 成功后会尝试切回 Magpie。点击「检测」验证权限，再进入「我的歌单」。令牌保存在本机钥匙串，检测或读取歌单时按需刷新。授权过期或被撤销时点「重新授权」。

只有公开的 Client ID 会另外记在插件数据目录的 `spotify-client.json`，退出账号后可复用。取消、超时、重复回调或保存失败不会替换已有账号。授权成功会撤销之前的 MCP 个人歌单授权。登录只用于读取歌单和检测账号，不能解锁整曲下载。

## 手动登录

进入 **Music → 账号管理**，点击汽水音乐或 Spotify 旁的「手动登录」。输入凭据后点「保存凭据」，再点「检测」验证登录。显示「已保存 · 待验证」表示已写入钥匙串，平台尚未确认凭据有效。

| 平台和方式 | 需要填写 | 续期方式 |
| --- | --- | --- |
| 汽水音乐 | 本人账号的会话 Cookie，保留 `sessionid`、`sessionid_ss`、`sid_tt`、`sid_guard` 中有效的字段 | 过期后点「更新凭据」 |
| Spotify · 访问令牌 | 已获歌单读取授权的 Access Token | 过期后手动更新，或改用自动刷新 |
| Spotify · 自动刷新 | Refresh Token 和签发它的应用 Client ID。PKCE 模式下留空 Client Secret，机密客户端需提供对应密钥 | 检测或读取歌单时按需刷新，平台返回新刷新令牌时同步更新钥匙串 |

Spotify 私人歌单需要 `playlist-read-private` 权限。申请令牌和刷新规则见 [Spotify 授权说明](https://developer.spotify.com/documentation/web-api/concepts/authorization) 和 [刷新令牌文档](https://developer.spotify.com/documentation/web-api/tutorials/refreshing-tokens)。请只使用自己有权使用的账号和应用，不要填写账号密码，也不要把凭据发送到聊天中。

- 手动登录只用于登录检测和个人歌单相关操作。插件按 Magpie 配置目录将凭据放入本机 macOS 钥匙串，重启后自动恢复。原值不在页面回显，MCP 也无法读取。钥匙串不可用时不会写入明文文件。
- 「更新凭据」会替换之前的登录信息并关闭该平台的 MCP 个人歌单授权。更换账号后请先检测再重新授权。「退出」会移除本机保存的凭据。
- 网络故障时会保留原有凭据。自动刷新提示未能保存时，请解锁钥匙串并在重启前再次检测。如果刷新令牌本身已过期或被撤销，需要重新授权并更新凭据。

## 扫码登录

打开 **Music → 账号管理**，选择平台，使用对应手机 App 扫码并核对授权信息。二维码过期后可以刷新，返回账号列表会取消本次登录。

| 平台 | 扫码方式 |
| --- | --- |
| 网易云音乐 | 网易云音乐 App |
| QQ 音乐 | 手机 QQ 或微信，两种方式共用一个账号位 |
| 酷狗音乐 | 酷狗音乐 App |
| 哔哩哔哩 | 哔哩哔哩 App |

![账号管理页，展示四个扫码登录平台和两个手动登录平台](docs/images/accounts.png)

- **检测**会查询登录状态和会员权益。重新启动后显示「已保存 · 待验证」时可以手动检测。QQ 音乐和酷狗音乐的结果仅供参考，网络异常时会保留登录凭据。
- **退出**会移除本机保存的该平台凭据。每个平台只保留一个账号，切换前请先退出。手机端登录和下载文件不受影响。
- **扫码登录凭据**按 Magpie 配置目录分别保存在 macOS 钥匙串中。钥匙串不可用时不会回退到明文存储。其他系统暂不支持保存登录。
- **从 0.1.x 升级**后请重新扫码。插件不再读写 `music/cookies.json`，不会自动迁移或删除旧文件。若曾手动配置，请妥善处理原文件。

> 请勿分享二维码、Cookie 或带鉴权参数的播放链接。账号管理请求需要本地页面令牌，MCP 只能提供扫码页面入口，无法代替用户确认登录、退出或读取 Cookie。网易云旧版播放地址接口强制走 HTTPS，媒体请求和跨平台请求会剥离网易云登录 Cookie。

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
| `platforms` | 列出来源及能力 | `source?`、`feature?` | `platforms` |
| `resolve` | 解析分享链接并列出歌曲 | `q`、`type?` | `music/resolve` |
| `recommend` | 推荐歌单 | `sources?` | `playlist/recommend` |
| `playlist_categories` | 列出分类 ID、名称和分组 | `source`、`offset?`、`limit?` | `playlist/categories` |
| `category_playlists` | 按分类 ID 获取歌单 | `source`、`category`、`page?`、`limit?` | `playlist/category` |
| `user_playlists` | 读取已授权的个人歌单 | `source`、`page?`、`limit?` | `playlist/user`（需授权） |
| `qr_login` | 获取本机扫码页面链接 | `method` 可选 `netease`、`qq`、`qq_wx`、`kugou`、`bilibili` | 本机页面 `/#login/方式` |
| `downloads` | 筛选近期音频文件 | `filter?`、`limit?` | `downloads` |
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

`?` 表示可选参数。搜索类型可填 `song`、`album` 或 `playlist`。MCP 的 `sources` 接受字符串数组，分类歌单和个人歌单使用 `page`（1–1000），每页默认 20 条，最多 50 条。返回满页时 `has_more` 表示可尝试下一页，最后一页可能为空。其他列表工具的 `limit` 默认 10，最多 50。除热门歌曲和按页查询的歌单外，可用 `offset` 跳过已读条目，例如 `limit=10, offset=10` 获取第 11 至 20 条。下载记录在客户端筛选，包含本机下载目录中的文件名、大小和修改时间，配置 MCP 时请确认智能体可读取这些信息。后续调用请配对使用同一条结果的 `source` 和字符串 `id`。

`platforms` 返回完整能力表、当前启用列表 `enabled_sources` 和默认列表 `default_sources`。省略 `sources` 的 `search`、`recommend` 和 `charts` 使用网页保存的音源配置。明确指定平台或解析分享链接时仍可访问对应平台。音源偏好仅能在本机网页中修改。

例如，先调用 `platforms` 查询支持推荐的平台，再调用 `recommend` 并使用结果中的平台和 ID 读取歌单。

```json
{"name":"platforms","arguments":{"feature":"recommend"}}
```

```json
{"name":"recommend","arguments":{"sources":["netease"],"limit":5}}
```

音乐查询、解析和保存操作在两端共用本机服务。账号登录与退出、洛雪脚本配置和插件设置保留在本机页面，MCP 无法读取 Cookie 或修改这些设置。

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

需要 Go 1.25.1 或以上、Node.js 22、npm 和 tar。macOS 构建还需安装 Xcode 命令行工具以支持 CGO 和 Swift，并生成窗口程序 `SpotifyWeb`。

```sh
git clone https://github.com/Timor88/magpie-plugin-music.git
cd magpie-plugin-music
npm ci
npm test
npm run release
```

`npm run build` 会先将 `ui/` 中的 React 控件、Tailwind 样式和内联样式哈希打包到 `web/glass.*`，再将网页嵌入 Go 程序。首次构建和修改控件后请运行完整构建，避免缺少网页资源。运行时无需连接前端 CDN。

在 Magpie 中添加生成的 `release/music` 目录。构建脚本只生成当前系统和架构的程序。请在独立的源码目录里构建，避免覆盖正在运行的插件。

| 验证命令 | 覆盖范围 |
| --- | --- |
| `npm test` | TypeScript 检查、构建、Go 和 Node.js 测试 |
| `node tests/spotify-web.mjs` | 在 macOS 14 以上用隔离的 WebKit 窗口和本机模拟站点验证定时续期、重启、过期与清除 |
| `npm run test:host` | 使用本机 Magpie 缓存中的 Bun 和宿主，测试工具发现、参数和进程退出 |
| `npm run test:page` | 使用 Chrome 联网测试嵌入页面、搜索、试听、账号面板和下载列表 |
| `MUSIC_TEST_KEYCHAIN=1 go test -count=1 -run '^TestSpotifyBrowserKeychain$'` | 在隔离配置用真实 Chrome 和 macOS 钥匙串测试登录、刷新、取消和凭据恢复，Spotify 授权和令牌端点使用模拟响应 |
| `npm run test:persistence` | 在独立临时目录使用 Chrome 和 macOS 钥匙串，验证手动登录保存、更新、重启恢复、MCP 授权重置和退出清理 |
| `npm run test:accounts` | 使用 Chrome 联网测试五种二维码的显示、等待与取消，无需扫码 |
| `MUSIC_TEST_KEYCHAIN=1 go test -count=1 -run TestKeychainRoundtrip` | 在 macOS 钥匙串中读写并删除独立的临时测试条目 |

## 致谢与许可

音乐接口基于 [go-music-api](https://github.com/guohuiyuan/go-music-api) 和 [music-lib](https://github.com/guohuiyuan/music-lib)。插件启动方式参考了 [RSSHub 的 Magpie 集成](https://github.com/DIYgod/RSSHub/tree/master/lib/magpie)。这是一个独立项目，与各音乐平台无隶属关系。

本项目采用 [AGPL-3.0-only](LICENSE)。依赖及第三方许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
