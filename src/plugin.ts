import { homedir } from 'node:os'
import { join } from 'node:path'
import { z } from 'zod'
import { start, type Options } from './instance.js'

const platform = z.enum([
  'netease',
  'qq',
  'kugou',
  'kuwo',
  'migu',
  'soda',
  'apple',
  'spotify',
  'qianqian',
  'joox',
  'bilibili',
  'fivesing',
  'jamendo',
])
const item = { source: platform, id: z.string().trim().min(1).max(512) }
const limit = z.number().int().min(1).max(50).optional()
const page = {
  limit,
  offset: z.number().int().min(0).max(100000).optional().describe('跳过前 N 条，默认 0'),
}
const track = { ...item, name: z.string().max(256).optional(), artist: z.string().max(256).optional() }
const audio = {
  ...track,
  quality: z.string().max(40).optional().describe('音质由平台决定，可先查询 qualities'),
}
const platforms = z.array(platform).min(1).max(13).optional()
const feature = z.enum([
  'search',
  'download',
  'lyrics',
  'song_link',
  'playlist_search',
  'recommend',
  'playlist',
  'playlist_link',
  'album_search',
  'album',
  'album_link',
  'user_playlists',
  'playlist_categories',
  'qr_login',
])
const categoryPlatform = z.enum([
  'netease',
  'qq',
  'kugou',
  'kuwo',
  'migu',
  'qianqian',
  'joox',
  'soda',
  'apple',
  'spotify',
])
const playlistPage = { page: z.number().int().min(1).max(1000).optional(), limit }

type Input = { directory?: string; worktree?: string }
type Context = { abort?: AbortSignal }

function music(input: Input, options: Options = {}) {
  const server = start(
    input.directory || input.worktree || join(homedir(), '.config', 'magpie'),
    options,
  )
  function tool(description: string, shape: z.ZodRawShape, route: string) {
    const args = z.strictObject(shape)
    return {
      description,
      args,
      async execute(raw: unknown, ctx: Context = {}) {
        const values = args.parse(raw)
        if (route === 'login') {
          const method = String(values.method)
          return JSON.stringify({
            method,
            url: server.origin + '/#login/' + method,
            hint: '请用户在本机打开此链接扫码，登录和个人歌单授权均在 Music 网页中完成。',
          })
        }
        const paged = route === 'playlist/category' || route === 'playlist/user'
        const url = new URL('/api/v1/' + route, server.origin)
        for (const [key, value] of Object.entries(values)) {
          if (
            value === undefined ||
            key === 'offset' ||
            key === 'filter' ||
            (key === 'limit' && route !== 'ranking/hot' && !paged)
          )
            continue
          for (const v of Array.isArray(value) ? value : [value])
            url.searchParams.append(key, String(v))
        }
        const download = route === 'music/download'
        if ((download || route === 'music/url') && !values.quality)
          url.searchParams.set('quality', server.quality)
        const timeout = AbortSignal.timeout(download ? 245000 : 45000)
        const signal = ctx.abort ? AbortSignal.any([ctx.abort, timeout]) : timeout
        await server.ready(signal)
        const response = await fetch(url, {
          signal,
          redirect: 'error',
          method: download ? 'POST' : 'GET',
          headers: {
            'X-Music-Client': 'local',
            ...(route === 'playlist/user' || route === 'playlist/detail'
              ? { 'X-Music-Plugin': server.mcpKey }
              : {}),
          },
        })
        const body = await response.json()
        if (!response.ok || body.code !== 200) throw Error(body.msg || '音乐平台请求失败')
        const data = body.data
        const cap = Number(values.limit || (paged ? 20 : 10))
        const offset = Number(values.offset || 0)
        if (route === 'downloads') {
          const term = String(values.filter || '')
            .trim()
            .toLowerCase()
          const matches = data.files.filter((file: { name: string }) =>
            file.name.toLowerCase().includes(term),
          )
          return JSON.stringify({ total: matches.length, items: matches.slice(offset, offset + cap) })
        }
        const rows = Array.isArray(data)
          ? data
          : (data?.songs ?? data?.albums ?? data?.playlists ?? data?.categories ?? data?.toplists)
        if (
          Array.isArray(rows) ||
          route === 'music/search' ||
          route === 'playlist/recommend' ||
          route.endsWith('/detail')
        ) {
          const results = rows || []
          const fields = [
            'source',
            'id',
            'name',
            'artist',
            'album',
            'duration',
            'creator',
            'track_count',
            'is_vip',
            'link',
            'group',
            'hot',
            'count',
          ]
          const items = results
            .slice(offset, offset + cap)
            .map((row: Record<string, unknown>) =>
              Object.fromEntries(
                fields.filter((k) => row[k] !== undefined && row[k] !== '').map((k) => [k, row[k]]),
              ),
            )
          return JSON.stringify({
            type: data?.type,
            resolved_type: data?.resolved_type,
            source: data?.source,
            collection: data?.collection && {
              id: data.collection.id,
              name: data.collection.name,
              source: data.collection.source,
              track_count: data.collection.track_count,
              creator: data.collection.creator,
            },
            ...(paged
              ? { page: data.page, limit: data.limit, has_more: data.has_more }
              : { total: results.length }),
            items,
            failed_sources:
              data?.failed_sources || response.headers.get('X-Music-Failed-Sources')?.split(','),
            ...(!results.length ? { hint: '平台未返回结果，可更换来源重试' } : {}),
          })
        }
        if (route === 'music/lyric' && !data?.lyric) return '暂未获取到歌词'
        return JSON.stringify(data)
      },
    }
  }
  return {
    tool: {
      platforms: tool(
        '按平台或功能筛选能力表。enabled_sources 为网页已启用音源。supported 已接入，preview 仅试听，unstable 不稳定，unsupported 不支持。',
        { source: platform.optional(), feature: feature.optional() },
        'platforms',
      ),
      resolve: tool(
        '解析公开歌曲、歌单或专辑分享链接，返回识别类型、集合资料和曲目。',
        {
          q: z.string().trim().min(1).max(1024),
          type: z.enum(['auto', 'song', 'playlist', 'album']).optional(),
          ...page,
        },
        'music/resolve',
      ),
      recommend: tool(
        '推荐歌单，默认使用已启用且支持推荐的音源。可选 netease、qq、kugou、kuwo、spotify。返回的 ID 可用于 playlist。',
        { sources: platforms, ...page },
        'playlist/recommend',
      ),
      playlist_categories: tool(
        '列出平台歌单分类与 ID，可使用 offset 翻页。',
        { source: categoryPlatform, ...page },
        'playlist/categories',
      ),
      category_playlists: tool(
        '使用 playlist_categories 返回的分类 ID 查歌单。page 从 1 开始，默认每页 20 条。',
        { source: categoryPlatform, category: z.string().trim().min(1).max(512), ...playlistPage },
        'playlist/category',
      ),
      user_playlists: tool(
        '读取当前账号的个人歌单。默认关闭，必须由用户在网页账号管理中为该平台授权。page 从 1 开始。',
        { source: z.enum(['netease', 'qq', 'kugou', 'soda', 'spotify']), ...playlistPage },
        'playlist/user',
      ),
      qr_login: tool(
        '返回本机 Music 的扫码登录入口。请用户本人打开并确认。QQ 音乐可选 qq 或 qq_wx。',
        { method: z.enum(['netease', 'qq', 'qq_wx', 'kugou', 'bilibili']) },
        'login',
      ),
      downloads: tool(
        '查看本机 Music 下载目录最近的 100 个音频文件，可按文件名筛选。仅返回文件名、字节数和修改时间。',
        { filter: z.string().max(256).optional(), ...page },
        'downloads',
      ),
      search: tool(
        '用关键词搜索歌曲、专辑、歌单或解析音乐分享链接。未指定 sources 时搜索网页已启用音源。返回的平台与 ID 可用于后续工具。',
        {
          q: z.string().trim().min(1).max(1024),
          sources: platforms,
          type: z.enum(['song', 'album', 'playlist']).optional(),
          ...page,
        },
        'music/search',
      ),
      lyrics: tool('按歌曲 ID 获取 LRC 歌词', track, 'music/lyric'),
      qualities: tool(
        '查询平台音质档位。probe 可检测本机账号实际可用档位。',
        { source: platform, probe: z.boolean().optional() },
        'music/qualities',
      ),
      url: tool('获取平台可提供的临时播放地址和实际音质，可能只提供试听', audio, 'music/url'),
      download: tool(
        '仅在用户明确要求保存时调用。把有权下载的音频保存到本机配置的目录，返回文件路径。',
        audio,
        'music/download',
      ),
      playlist: tool('获取歌单中的歌曲', { ...item, ...page }, 'playlist/detail'),
      album: tool('获取专辑中的歌曲', { ...item, ...page }, 'album/detail'),
      charts: tool(
        '列出音乐排行榜及其 ID，默认使用已启用且支持榜单的音源',
        { sources: platforms, ...page },
        'ranking/toplists',
      ),
      chart: tool('按平台和榜单 ID 读取排名歌曲', { ...item, ...page }, 'ranking/toplist'),
      hot: tool('读取平台热门歌曲', { source: platform, limit }, 'ranking/hot'),
    },
  }
}
export default { id: 'music', server: music }
