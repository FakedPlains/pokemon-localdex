/**
 * 数据 API 层 —— 小程序端
 *
 * 通过 Go 后端统一 JSON 响应信封（`{ code, msg, data }`）获取数据，
 * 请求/响应契约对齐 `@pokemon-localdex/store-types`。
 */

import Taro from '@tarojs/taro'
import { apiBaseUrl } from './config'

function getHeaderCaseInsensitive(headers, name) {
  if (!headers || typeof headers !== 'object') return ''
  const target = name.toLowerCase()
  for (const [k, v] of Object.entries(headers)) {
    if (k.toLowerCase() === target) return String(v || '')
  }
  return ''
}

function mapStatusMessage(statusCode) {
  if (statusCode === 429) return '请求过于频繁，请稍后重试'
  if (statusCode === 413) return '请求体过大'
  if (statusCode === 404) return '请求的接口不存在'
  if (statusCode === 502 || statusCode === 503 || statusCode === 504 || statusCode >= 520) {
    return '服务暂时不可用，请稍后重试'
  }
  return `请求失败 (${statusCode})`
}

/**
 * 通用 API 请求封装
 * @param {string} path API 路径（如 /api/pokemon）
 * @param {object} options 请求选项
 * @returns {Promise<any>} 解析后的 JSON 响应
 */
async function request(path, options = {}) {
  const { method = 'GET', params, body } = options

  // 构建查询参数
  let url = `${apiBaseUrl}/api${path}`
  if (params) {
    const query = Object.entries(params)
      .filter(([, v]) => v !== undefined && v !== null && v !== '')
      .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
      .join('&')
    if (query) url += `?${query}`
  }

  const header = {}
  if (body !== undefined) {
    header['Content-Type'] = 'application/json'
  }

  try {
    const res = await Taro.request({
      url,
      method,
      header,
      data: body !== undefined ? (typeof body === 'string' ? body : JSON.stringify(body)) : undefined
    })

    if (res.statusCode < 200 || res.statusCode >= 300) {
      console.error('[API]', res.statusCode)
      const jsonMsg =
        res.data && typeof res.data === 'object' && !Array.isArray(res.data) && typeof res.data.msg === 'string' && res.data.msg.trim()
          ? res.data.msg.trim()
          : ''
      throw new Error(jsonMsg || mapStatusMessage(res.statusCode))
    }

    const contentType = getHeaderCaseInsensitive(res.header, 'content-type').toLowerCase()
    if (contentType && !contentType.includes('application/json') && !contentType.includes('+json')) {
      throw new Error('服务返回格式异常，请稍后重试')
    }

    const envelope = res.data
    if (!envelope || typeof envelope !== 'object' || Array.isArray(envelope)) {
      throw new Error('服务返回格式异常，请稍后重试')
    }
    if (typeof envelope.code === 'number' && envelope.code !== 0) {
      const err = new Error(envelope.msg || '请求失败')
      err.code = envelope.code
      throw err
    }

    return envelope
  } catch (err) {
    console.error('[API request failed]', path, err)
    throw err
  }
}

// ── Pokemon 列表 ──

function buildPokemonListParams({ q, type, generation, view, limit, offset } = {}) {
  const params = {}
  if (q) params.q = q
  if (type) params.type = type
  if (generation) params.generation = generation
  if (view) params.view = view
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset
  return params
}

export async function fetchPokemonList({ q, type, generation, view, limit, offset } = {}) {
  const params = buildPokemonListParams({ q, type, generation, view, limit, offset })
  const res = await request('/pokemon', { params })
  return res
}

export async function fetchPokemonCards({ q, type, generation, limit, offset } = {}) {
  const params = buildPokemonListParams({ q, type, generation, limit, offset })
  const res = await request('/pokemon', { params })
  return res
}

// ── Pokemon 详情 ──

export async function fetchPokemonDetail(idOrSlug) {
  const res = await request(`/pokemon/${encodeURIComponent(idOrSlug)}`)
  return res
}

/** 轻量摘要（不含 evolutionChain、generations） */
export async function fetchPokemonSummary(idOrSlug) {
  const res = await request(`/pokemon/${encodeURIComponent(idOrSlug)}/summary`)
  return res
}

/** 独立进化链 */
export async function fetchPokemonEvolution(pokemonId) {
  const res = await request(`/pokemon/${encodeURIComponent(pokemonId)}/evolution`)
  return res
}

// ── Pokemon Learnset Meta ──

export async function fetchLearnsetMeta(pokemonId) {
  const res = await request(`/pokemon/${encodeURIComponent(pokemonId)}/learnset/meta`)
  return res
}

// ── Pokemon Learnset ──

export async function fetchPokemonLearnset(pokemonId, generation, formId, gameVersionCode, { limit, offset, method } = {}) {
  const params = {}
  if (generation !== undefined) params.generation = generation
  if (formId != null) params.formId = formId
  if (gameVersionCode !== undefined) params.version = gameVersionCode
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset
  if (method) params.method = method

  const res = await request(`/pokemon/${encodeURIComponent(pokemonId)}/learnset`, { params })
  return res
}

// ── Moves 列表 ──

export async function fetchMovesList({ q, type, category, generation, limit, offset } = {}) {
  const params = {}
  if (q) params.q = q
  if (type) params.type = type
  if (category) params.category = category
  if (generation) params.generation = generation
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset

  const res = await request('/moves', { params })
  return res
}

// ── Move 详情 ──

export async function fetchMoveDetail(idOrSlug) {
  const res = await request(`/moves/${encodeURIComponent(idOrSlug)}`)
  return res
}

// ── Abilities 列表 ──

export async function fetchAbilitiesList({ q, generation, limit, offset } = {}) {
  const params = {}
  if (q) params.q = q
  if (generation) params.generation = generation
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset

  const res = await request('/abilities', { params })
  return res
}

// ── Ability 详情 ──

export async function fetchAbilityDetail(idOrSlug) {
  const res = await request(`/abilities/${encodeURIComponent(idOrSlug)}`)
  return res
}

// ── Items 列表 ──

export async function fetchItemsList({ q, category, limit, offset } = {}) {
  const params = {}
  if (q) params.q = q
  if (category) params.category = category
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset

  const res = await request('/items', { params })
  return res
}

// ── Item 详情 ──

export async function fetchItemDetail(idOrSlug) {
  const res = await request(`/items/${encodeURIComponent(idOrSlug)}`)
  return res
}

// ── 招式反查宝可梦 ──

export async function fetchPokemonByMove(moveId, { limit, offset } = {}) {
  const params = {}
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset
  const res = await request(`/moves/${encodeURIComponent(moveId)}/pokemon`, { params })
  return res
}

// ── 特性反查宝可梦 ──

export async function fetchPokemonByAbility(abilityId, { limit, offset } = {}) {
  const params = {}
  if (limit !== undefined) params.limit = limit
  if (offset !== undefined) params.offset = offset
  const res = await request(`/abilities/${encodeURIComponent(abilityId)}/pokemon`, { params })
  return res
}

// ── 伤害计算 ──

/**
 * 调用后端伤害计算接口（字段契约见 `@pokemon-localdex/store-types/battle` 的 `DamageCalcRequest`）
 * @param {import('@pokemon-localdex/store-types').DamageCalcRequest} payload
 */
export async function calculateDamage(payload) {
  const res = await request('/battle/damage', { method: 'POST', body: payload })
  return res
}
