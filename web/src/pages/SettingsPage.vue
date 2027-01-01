<template>
  <div>
    <div class="page-head">
      <div>
        <h2>设置</h2>
      </div>
    </div>

    <el-tabs v-model="tab" class="settings-tabs">
      <el-tab-pane label="常规" name="general">
        <div class="tab-toolbar">
          <el-button :loading="loading" :disabled="saving" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
          <el-button type="primary" :loading="saving" :disabled="loading || !ready" @click="save">保存设置</el-button>
        </div>

        <el-skeleton v-if="loading" animated :rows="6" />
        <el-alert v-else-if="!ready" title="暂时无法读取设置，请点击刷新重试" type="error" :closable="false" show-icon />
        <template v-else>
        <el-alert v-if="!form.save_root" type="warning" :closable="false" show-icon style="margin-bottom:16px"
      title="尚未设置保存根目录"
      description="请先在飞牛应用设置中授权文件夹，然后选择保存根目录。未设置前无法创建订阅。" />

    <div class="settings-grid">
      <div class="panel panel-pad">
        <h3 class="section-title">保存与模板</h3>
        <el-form label-width="130px">
          <el-form-item label="保存根目录">
            <el-select v-model="form.save_root" allow-create filterable clearable placeholder="从授权目录中选择" style="width:100%">
              <el-option v-for="p in authorized" :key="p.path" :label="p.writable !== false ? p.path : `${p.path}（只读）`" :value="p.path" :disabled="p.writable === false" />
            </el-select>
            <div class="small muted" style="margin-top:4px">目录来自飞牛授权（TRIM_DATA_ACCESSIBLE_PATHS），保存前会做写入测试。</div>
          </el-form-item>
          <el-form-item label="剧场版根目录">
            <el-input v-model="form.movie_root" placeholder="留空使用 保存根目录/剧场版" />
          </el-form-item>
          <el-form-item label="默认模板">
            <el-select v-model="form.default_template" allow-create filterable style="width:100%" @change="preview">
              <el-option v-for="t in store.templates" :key="t.template" :label="`${t.name} · ${t.template}`" :value="t.template" />
            </el-select>
            <div class="template-preview" style="margin-top:8px">预览：{{ templatePreview || '—' }}</div>
          </el-form-item>
        </el-form>
      </div>

      <div class="panel panel-pad">
        <h3 class="section-title">调度默认值</h3>
        <el-form label-width="140px">
          <el-form-item label="日常检查时刻"><el-input v-model="form.daily_check" placeholder="21:00" style="width:120px" /></el-form-item>
          <el-form-item label="预计上传 T"><el-input v-model="form.default_t" placeholder="22:00" style="width:120px" /></el-form-item>
          <el-form-item label="高频间隔">
            <el-select v-model="form.high_interval_min" style="width:120px">
              <el-option :value="15" label="15 分钟" />
              <el-option :value="30" label="30 分钟" />
            </el-select>
          </el-form-item>
          <el-form-item label="连续停更周数"><el-input-number v-model="form.hiatus_weeks" :min="1" :max="12" controls-position="right" /></el-form-item>
          <el-form-item label="请求超时（秒）"><el-input-number v-model="form.request_timeout_sec" :min="6" :max="60" controls-position="right" /></el-form-item>
          <el-form-item label="种子下载限速"><el-input-number v-model="form.torrent_rate_per_min" :min="1" :max="60" controls-position="right" /><span class="small muted" style="margin-left:8px">次/分钟</span></el-form-item>
        </el-form>
      </div>

      <div class="panel panel-pad">
        <h3 class="section-title">界面与其他</h3>
        <el-form label-width="130px">
          <el-form-item label="日志级别">
            <el-select v-model="form.log_level" style="width:140px">
              <el-option label="debug" value="debug" />
              <el-option label="info" value="info" />
              <el-option label="warn" value="warn" />
              <el-option label="error" value="error" />
            </el-select>
          </el-form-item>
          <el-form-item label="主题">
            <el-select v-model="form.theme" style="width:160px" @change="previewTheme">
              <el-option label="浅色 · 天空蓝" value="light" />
              <el-option label="深色 · 深海蓝" value="dark" />
            </el-select>
          </el-form-item>
          <el-form-item label="备用网址切换">
            <el-switch v-model="form.auto_switch_mirrors" />
          </el-form-item>
        </el-form>
      </div>

      <div class="panel panel-pad">
        <h3 class="section-title">后处理与媒体库（M2）</h3>
        <el-form label-width="140px">
          <el-form-item label="启用后处理">
            <el-switch v-model="form.postprocess_enabled" />
            <span class="small muted" style="margin-left:8px">下载完成后执行重命名、Emby 刷新等</span>
          </el-form-item>
          <el-form-item label="重命名方式">
            <el-select v-model="form.rename_mode" style="width:180px">
              <el-option label="pn（推荐）" value="pn" />
              <el-option label="advance" value="advance" />
              <el-option label="自定义模板" value="custom" />
              <el-option label="不重命名" value="off" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="form.rename_mode === 'custom'" label="重命名模板">
            <el-input v-model="form.rename_template" placeholder="${title} - S${seasonFormat}E${episodeFormat}" />
          </el-form-item>
          <el-form-item label="Emby 地址"><el-input v-model="form.emby_url" placeholder="http://127.0.0.1:8096" /></el-form-item>
          <el-form-item label="Emby API Key">
            <el-input v-model="form.emby_api_key" type="password" show-password placeholder="留空/******** 表示不修改" />
          </el-form-item>
          <el-form-item label="媒体库 ID"><el-input v-model="form.emby_library_ids" placeholder="可选，多个用逗号分隔" /></el-form-item>
          <el-form-item label="刷新延迟（秒）"><el-input-number v-model="form.emby_delay_sec" :min="0" :max="300" controls-position="right" /></el-form-item>
          <el-form-item label="完结目录">
            <el-input v-model="form.completed_root" placeholder="留空使用 保存根目录/已完结" />
          </el-form-item>
          <el-form-item label="完结模板"><el-input v-model="form.completed_template" placeholder="${title}" /></el-form-item>
          <el-form-item label="自动完结迁移">
            <el-switch v-model="form.auto_migrate_finished" />
            <span class="small muted" style="margin-left:8px">番组完结后移动到完结目录（可能耗时，默认关闭）</span>
          </el-form-item>
          <el-form-item label="自动洗版">
            <el-switch v-model="form.auto_replace" />
            <span class="small muted" style="margin-left:8px">同集出现更高版本时自动替换文件（默认关闭，开启前请确认）</span>
          </el-form-item>
        </el-form>
      </div>

      <div class="panel panel-pad">
        <h3 class="section-title">备份与恢复</h3>
        <p class="small muted">导出配置与订阅（不含密码、代理订阅链接等敏感字段）。</p>
        <div class="row-gap">
          <el-button @click="exportBackup"><el-icon><Download /></el-icon>导出备份</el-button>
          <el-upload :show-file-list="false" :http-request="importBackup" accept="application/json">
            <el-button><el-icon><Upload /></el-icon>导入备份</el-button>
          </el-upload>
        </div>
      </div>
    </div>

        <div class="panel panel-pad" style="margin-top:16px">
          <h3 class="section-title">免责声明</h3>
          <p class="summary">本工具为中立的技术辅助工具，不存储或分发任何内容。所有订阅源、下载器与代理均由用户自行配置，用户对内容的合法使用负责。应用只读取公开 RSS、搜索页与元数据接口，不登录任何第三方站点账号。</p>
        </div>
        </template>
      </el-tab-pane>

      <el-tab-pane label="数据源" name="sources" lazy>
        <SourcesPage />
      </el-tab-pane>
      <el-tab-pane label="下载器" name="downloaders" lazy>
        <DownloadersPage />
      </el-tab-pane>
      <el-tab-pane label="代理" name="proxy" lazy>
        <ProxyPage />
      </el-tab-pane>
      <el-tab-pane label="通知" name="notifications" lazy>
        <NotificationsPage />
      </el-tab-pane>
      <el-tab-pane label="存储与日志" name="storage" lazy>
        <StoragePage />
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { store } from '../store'
import SourcesPage from './SourcesPage.vue'
import DownloadersPage from './DownloadersPage.vue'
import ProxyPage from './ProxyPage.vue'
import NotificationsPage from './NotificationsPage.vue'
import StoragePage from './StoragePage.vue'
import { applyTheme } from '../theme'

const route = useRoute()
const router = useRouter()
const tabNames = ['general', 'sources', 'downloaders', 'proxy', 'notifications', 'storage']
const initialTab = tabNames.includes(String(route.query.tab)) ? String(route.query.tab) : 'general'
const tab = ref(initialTab)
const loading = ref(true)
const ready = ref(false)
let disposed = false
const saving = ref(false)
const authorized = ref([])
const templatePreview = ref('')
const form = reactive({})

function previewTheme(value) {
  applyTheme(value)
}

watch(tab, (name) => {
  if (route.path === '/settings' && String(route.query.tab || 'general') === name) return
  const query = { ...route.query }
  if (name === 'general') delete query.tab
  else query.tab = name
  router.replace({ path: '/settings', query })
})

watch(() => route.query.tab, (v) => {
  const name = tabNames.includes(String(v)) ? String(v) : 'general'
  if (name !== tab.value) tab.value = name
})

function fillForm(settings) {
  const defaults = {
    save_root: '', movie_root: '', default_template: '${title}/Season ${seasonFormat}',
    daily_check: '21:00', default_t: '22:00', high_interval_min: 15, hiatus_weeks: 3,
    request_timeout_sec: 15, torrent_rate_per_min: 6, log_level: 'info', theme: 'light',
    auto_switch_mirrors: false, onboarding_done: false,
    postprocess_enabled: false, rename_mode: 'pn', rename_template: '${title} - S${seasonFormat}E${episodeFormat}',
    emby_url: '', emby_api_key: '', emby_library_ids: '', emby_delay_sec: 10,
    completed_root: '', completed_template: '${title}', auto_migrate_finished: false, auto_replace: false,
  }
  Object.assign(form, defaults, settings || {})
}
async function load() {
  loading.value = true
  ready.value = false
  try {
    const s = await api.get('/settings')
    if (disposed) return
    if (typeof s?.settings?.save_root !== 'string') throw new Error('设置数据不完整，请重新读取')
    fillForm(s.settings)
    store.settings = s.settings
    store.app = s.app
    store.status.save_root_set = !!s.settings.save_root
    authorized.value = (s.authorized_paths || []).map(path => ({ path }))
    ready.value = true
    preview()
    // A sleeping disk must not prevent showing the saved configuration.
    api.get('/paths/authorized').then(paths => {
      if (!disposed) authorized.value = paths.paths || []
    }).catch(() => {
      if (!disposed) ElMessage.warning('目录权限检查未完成，保存时会再次验证')
    })
  } catch (e) {
    if (!disposed) ElMessage.error(e.message)
  } finally { loading.value = false }
}
async function preview() {
  try {
    const res = await api.post('/templates/preview', { template: form.default_template, title: '示例番名', episode: 10, subgroup: '字幕组' })
    templatePreview.value = res.path
  } catch { templatePreview.value = '' }
}
async function save() {
  if (!ready.value || loading.value || saving.value) return
  saving.value = true
  try {
    const res = await api.put('/settings', form)
    store.settings = res.settings
    ElMessage.success('设置已保存')
    await store.refreshGlobal()
    load()
  } catch (e) {
    ElMessage.error(e.message)
    applyTheme(store.settings?.theme || 'light')
  } finally { saving.value = false }
}
async function exportBackup() {
  try {
    const res = await fetch('/app/animerss/api/backup/export')
    if (!res.ok) throw new Error('导出失败')
    const blob = await res.blob()
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = 'anime-rss-backup.json'
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) { ElMessage.error(e.message) }
}
async function importBackup({ file }) {
  try {
    const text = await file.text()
    const data = JSON.parse(text)
    await api.post('/backup/import', data)
    ElMessage.success('导入完成，请检查设置与订阅')
    load()
  } catch (e) { ElMessage.error(e.message || '导入失败') }
}
onMounted(load)
onBeforeUnmount(() => {
  disposed = true
  applyTheme(store.settings?.theme || 'light')
})
</script>

<style scoped>
.settings-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
.section-title { margin: 0 0 14px; font-size: 15px; }
@media (max-width: 1000px) { .settings-grid { grid-template-columns: 1fr; } }
</style>
