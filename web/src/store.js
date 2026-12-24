import { reactive } from 'vue'
import { api } from './api'

let refreshInFlight

export const store = reactive({
  loaded: false,
  status: {},
  settings: {},
  app: {},
  authorizedPaths: [],
  downloaders: [],
  templates: [],
  season: null,
  refreshGlobal() {
    if (!refreshInFlight) refreshInFlight = this.loadGlobal().finally(() => { refreshInFlight = null })
    return refreshInFlight
  },
  async loadGlobal() {
    const [status, settingsRes, downloaders, templates] = await Promise.allSettled([
      api.get('/status'),
      api.get('/settings'),
      api.get('/downloaders'),
      api.get('/templates'),
    ])
    if (status.status === 'fulfilled') this.status = status.value || {}
    if (settingsRes.status === 'fulfilled') {
      this.settings = settingsRes.value?.settings || {}
      this.app = settingsRes.value?.app || {}
      this.authorizedPaths = settingsRes.value?.authorized_paths || []
    }
    if (downloaders.status === 'fulfilled') this.downloaders = downloaders.value || []
    if (templates.status === 'fulfilled') this.templates = templates.value || []
    this.loaded = [status, settingsRes, downloaders, templates].every((r) => r.status === 'fulfilled')
  },
})
