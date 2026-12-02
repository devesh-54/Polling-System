import { API_URL, clearAuth, getToken, getVoterId, request } from './client'

export const pollsApi = {
  create: (payload) => request('/api/polls', { method: 'POST', body: payload, auth: true }),
  listMine: () => request('/api/polls', { auth: true }),
  stats: () => request('/api/stats', { auth: true }),
  get: (id) => {
    const headers = { 'X-Voter-ID': getVoterId() }
    const token = getToken()
    if (token) headers.Authorization = `Bearer ${token}`
    return request(`/api/polls/${id}`, { headers })
  },
  vote: (id, payload) =>
    request(`/api/polls/${id}/vote`, {
      method: 'POST',
      body: { voter_id: getVoterId(), ...payload },
      auth: Boolean(getToken()),
    }),
  changeVote: (id, payload) =>
    request(`/api/polls/${id}/vote`, {
      method: 'PUT',
      body: { voter_id: getVoterId(), ...payload },
      auth: Boolean(getToken()),
    }),
  close: (id) => request(`/api/polls/${id}/close`, { method: 'POST', auth: true }),
}

export const commentsApi = {
  list: (pollId, page = 1, limit = 20) =>
    request(`/api/polls/${pollId}/comments?page=${page}&limit=${limit}`),
  create: (pollId, payload) =>
    request(`/api/polls/${pollId}/comments`, {
      method: 'POST',
      body: payload,
      auth: Boolean(getToken()),
    }),
  remove: (pollId, cid) =>
    request(`/api/polls/${pollId}/comments/${cid}`, { method: 'DELETE', auth: true }),
  restore: (pollId, cid) =>
    request(`/api/polls/${pollId}/comments/${cid}/restore`, { method: 'POST', auth: true }),
}

export const imagesApi = {
  url: (id) => `${API_URL}/api/images/${id}`,

  uploadWithProgress: (file, onProgress) =>
    new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.open('POST', `${API_URL}/api/images`)
      const token = getToken()
      if (token) {
        xhr.setRequestHeader('Authorization', `Bearer ${token}`)
      }
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable && onProgress) {
          onProgress(Math.round((e.loaded / e.total) * 100))
        }
      }
      xhr.onload = () => {
        let data = {}
        try {
          data = JSON.parse(xhr.responseText || '{}')
        } catch {
          data = {}
        }
        if (xhr.status === 401) {
          clearAuth()
          window.location.assign('/login?expired=1')
          reject(new Error('Session expired'))
          return
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data)
        } else {
          reject(new Error(data.error || `Upload failed (${xhr.status})`))
        }
      }
      xhr.onerror = () => reject(new Error('Network error during image upload'))

      const form = new FormData()
      form.append('file', file, file.name || 'image.webp')
      xhr.send(form)
    }),
}
