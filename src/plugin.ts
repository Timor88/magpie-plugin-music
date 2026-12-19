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
const track = { ...item, name: z.string().max(256).optional(), artist: z.string().max(256).optional() }
const audio = {
  ...track,
  quality: z.string().max(40).optional().describe('音质由平台决定，可先查询 qualities'),
}
const platforms = z.array(platform).min(1).max(13).optional()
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
        const url = new URL('/api/v1/' + route, server.origin)
        for (const [key, value] of Object.entries(values)) {
          if (value === undefined) continue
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
          headers: { 'X-Music-Client': 'local' },
        })
        const body = await response.json()
        if (!response.ok || body.code !== 200) throw Error(body.msg || '音乐平台请求失败')
        const data = body.data
        const cap = Number(values.limit || 10)
        const rows = Array.isArray(data)
          ? data
          : (data?.songs ?? data?.albums ?? data?.playlists ?? data?.toplists)
        if (Array.isArray(rows) || route === 'music/search' || route.endsWith('/detail')) {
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
          ]
          const items = results
            .slice(0, cap)
            .map((row: Record<string, unknown>) =>
              Object.fromEntries(
                fields.filter((k) => row[k] !== undefined && row[k] !== '').map((k) => [k, row[k]]),
              ),
            )
          return JSON.stringify({
            type: data?.type,
            total: results.length,
            items,
            ...(data?.failed_sources ? { failed_sources: data.failed_sources } : {}),
            ...(!items.length ? { hint: '平台未返回结果，可更换来源重试' } : {}),
          })
        }
        if (route === 'music/lyric' && !data?.lyric) return '暂未获取到歌词'
        return JSON.stringify(data)
      },
    }
  }
  return {
    tool: {
      platforms: tool('列出音乐平台 ID、名称、专辑及榜单支持情况', {}, 'platforms'),
      search: tool(
        '用关键词搜索歌曲、专辑、歌单或解析音乐分享链接。返回的平台与 ID 可用于后续工具。',
        {
          q: z.string().trim().min(1).max(1024),
          sources: platforms,
          type: z.enum(['song', 'album', 'playlist']).optional(),
          limit,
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
      playlist: tool('获取歌单中的歌曲', { ...item, limit }, 'playlist/detail'),
      album: tool('获取专辑中的歌曲', { ...item, limit }, 'album/detail'),
      charts: tool('列出音乐排行榜及其 ID', { sources: platforms, limit }, 'ranking/toplists'),
      chart: tool('按平台和榜单 ID 读取排名歌曲', { ...item, limit }, 'ranking/toplist'),
      hot: tool('读取平台热门歌曲', { source: platform, limit }, 'ranking/hot'),
    },
  }
}
export default { id: 'music', server: music }
