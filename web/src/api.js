// 后端 API 封装（契约见项目说明）
async function request(path, options = {}, notifyAuth = true) {
  let res
  try {
    res = await fetch(path, options)
  } catch (e) {
    throw new Error('网络连接失败，请检查服务是否在线')
  }
  if (!res.ok) {
    let msg = `请求失败（${res.status}）`
    try {
      const data = await res.json()
      if (data && data.error) msg = data.error
    } catch { /* 非 JSON 响应 */ }
    if (res.status === 401 && notifyAuth) {
      window.dispatchEvent(new CustomEvent('admin-auth-required'))
    }
    const err = new Error(msg)
    err.status = res.status
    throw err
  }
  if (res.status === 204) return null
  return res.json()
}

function jsonOptions(method, body) {
  return {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body)
  }
}

export const api = {
  // 管理认证
  authStatus: () => request('/api/auth/status'),
  login: (data) => request('/api/auth/login', jsonOptions('POST', data), false),
  logout: () => request('/api/auth/logout', { method: 'POST' }, false),
  changePassword: (data) => request('/api/auth/password', jsonOptions('POST', data)),
  downloadBackup: async () => {
    const res = await fetch('/api/backup')
    if (!res.ok) {
      let msg = `请求失败（${res.status}）`
      try {
        const data = await res.json()
        if (data?.error) msg = data.error
      } catch { /* 非 JSON 响应 */ }
      if (res.status === 401) window.dispatchEvent(new CustomEvent('admin-auth-required'))
      const err = new Error(msg)
      err.status = res.status
      throw err
    }
    const blob = await res.blob()
    const disposition = res.headers.get('Content-Disposition') || ''
    const filename = disposition.match(/filename="?([^";]+)"?/i)?.[1] || 'collection-backup.db'
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    link.click()
    URL.revokeObjectURL(url)
  },

  // 品类
  listCategories: () => request('/api/categories'),
  createCategory: (data) => request('/api/categories', jsonOptions('POST', data)),
  updateCategory: (id, data) => request(`/api/categories/${id}`, jsonOptions('PUT', data)),
  deleteCategory: (id) => request(`/api/categories/${id}`, { method: 'DELETE' }),

  // 藏品
  listItems: (params = {}) => {
    const qs = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) {
      if (Array.isArray(v)) {
        for (const item of v) qs.append(k, item)
      } else if (v !== undefined && v !== null && v !== '') {
        qs.set(k, v)
      }
    }
    const s = qs.toString()
    return request(`/api/items${s ? '?' + s : ''}`)
  },
  getItem: (id) => request(`/api/items/${id}`),
  createItem: (data) => request('/api/items', jsonOptions('POST', data)),
  updateItem: (id, data) => request(`/api/items/${id}`, jsonOptions('PUT', data)),
  deleteItem: (id) => request(`/api/items/${id}`, { method: 'DELETE' }),

  // 图片
  uploadImages: (itemId, files) => {
    const fd = new FormData()
    for (const f of files) fd.append('files', f)
    return request(`/api/items/${itemId}/images`, { method: 'POST', body: fd })
  },
  deleteImage: (id) => request(`/api/images/${id}`, { method: 'DELETE' }),
  setCover: (itemId, imageId) =>
    request(`/api/items/${itemId}/cover`, jsonOptions('PUT', { image_id: imageId })),

  // 筛选 / 统计
  getFilters: (categoryId) => request(`/api/filters?category_id=${categoryId}`),
  getStats: () => request('/api/stats'),
  getSpending: () => request('/api/spending'),

  // 书法作品集
  listWorks: (params = {}) => {
    const qs = new URLSearchParams(params)
    const s = qs.toString()
    return request(`/api/works${s ? '?' + s : ''}`)
  },
  getWorkHeatmap: (year = '') => request(`/api/works/heatmap${year ? '?year=' + year : ''}`),
  getWork: (id) => request(`/api/works/${id}`),
  createWork: (data) => request('/api/works', jsonOptions('POST', data)),
  addWorkRecord: (id, data) => request(`/api/works/${id}/records`, jsonOptions('POST', data)),
  updateWorkRecord: (id, data) => request(`/api/work-records/${id}`, jsonOptions('PUT', data)),
  uploadWorkRecordImages: (recordId, files) => {
    const fd = new FormData()
    for (const f of files) fd.append('files', f)
    return request(`/api/work-records/${recordId}/images`, { method: 'POST', body: fd })
  },
  setWorkRecordCover: (recordId, imageId) => request(`/api/work-records/${recordId}/cover`, jsonOptions('PUT', { image_id: imageId })),
  deleteWorkRecordImage: (imageId) => request(`/api/work-record-images/${imageId}`, { method: 'DELETE' }),
  updateWork: (id, data) => request(`/api/works/${id}`, jsonOptions('PUT', data)),
  deleteWork: (id) => request(`/api/works/${id}`, { method: 'DELETE' }),
  deleteWorkRecord: (id) => request(`/api/work-records/${id}`, { method: 'DELETE' })
}
