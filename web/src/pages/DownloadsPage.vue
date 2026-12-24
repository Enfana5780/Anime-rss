<template>
  <div>
    <div class="page-head">
      <div>
        <h2>下载记录</h2>
      </div>
      <div class="head-actions">
        <el-select v-model="status" clearable placeholder="全部状态" style="width:130px" @change="load">
          <el-option v-for="(label, key) in downloadStatusText" :key="key" :label="label" :value="key" />
        </el-select>
        <el-select v-model="downloader" clearable placeholder="全部下载器" style="width:150px" @change="load">
          <el-option v-for="d in store.downloaders" :key="d.id" :label="d.name" :value="String(d.id)" />
        </el-select>
        <el-button @click="openImport"><el-icon><Upload /></el-icon>合集导入</el-button>
        <el-button :loading="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
      </div>
    </div>
    <div class="panel panel-pad">
      <el-table v-if="loading || list.length" :data="list" v-loading="loading" :empty-text="loading ? '正在加载…' : '暂无下载记录'" row-key="id" size="small">
        <el-table-column label="时间" width="120">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="番名 / 集数" min-width="280">
          <template #default="{ row }">
            <div>{{ row.anime_title || '—' }} <span v-if="row.episode" class="muted">第 {{ row.episode }} 集</span></div>
            <div class="small muted">{{ row.reason || row.raw_title }}</div>
            <div v-if="row.status === 'pending' && row.not_before" class="small muted">最早推送 {{ formatTime(row.not_before) }}</div>
            <div v-if="row.status === 'completed' && row.completed_at" class="small muted">完成于 {{ formatTime(row.completed_at) }}</div>
            <div v-if="row.postprocess_status === 'failed'" class="small wrap" style="color:var(--el-color-danger)">后处理失败，{{ row.postprocess_error }}</div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="70">
          <template #default="{ row }">
            <el-tag size="small" :type="statusType(row.status)">{{ downloadStatusText[row.status] || row.status }}</el-tag>
          </template>
        </el-table-column>
        
        <el-table-column label="保存路径 / 下载器" min-width="190">
          <template #default="{ row }">
            <div class="small wrap">{{ row.savepath || '—' }}</div>
            <div class="small muted">{{ row.downloader_name || '未指定下载器' }}</div>
          </template>
        </el-table-column>
        
        
        <el-table-column label="操作" width="58" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'failed' || row.status === 'pending'" size="small" link type="primary" @click="retry(row)">重试</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="暂无下载记录" :image-size="80" />
    </div>

    <el-dialog v-model="importVisible" destroy-on-close title="合集导入" width="820px">
      <el-form label-width="88px">
        <el-form-item label="种子文件">
          <el-upload :auto-upload="false" :limit="1" accept=".torrent" :on-change="onTorrentFile" :on-remove="resetTorrent">
            <el-button>选择 .torrent</el-button>
          </el-upload>
        </el-form-item>
        <el-form-item label="标题">
          <el-input v-model="importTitle" placeholder="留空使用种子名称" />
        </el-form-item>
        <el-form-item label="关联番组">
          <el-select v-model="importAnime" clearable filterable placeholder="可选" style="width:100%">
            <el-option v-for="s in subscriptionOptions" :key="s.id" :label="s.title" :value="s.anime_id" />
          </el-select>
        </el-form-item>
        <el-form-item label="下载器">
          <el-select v-model="importDownloader" clearable placeholder="跟随默认" style="width:100%">
            <el-option v-for="d in store.downloaders" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <div v-if="torrentInfo">
        <div class="row-gap" style="margin-bottom:8px">
          <strong>{{ torrentInfo.name }}</strong>
          <span class="small muted">{{ torrentInfo.files?.length }} 个文件 · {{ formatSize(torrentInfo.total) }}</span>
          <div class="spacer" />
          <span class="small muted">已选 {{ importSelected.length }} 个文件</span>
        </div>
        <el-table ref="importTable" :data="torrentInfo.files" size="small" max-height="300" row-key="index" @selection-change="importSelected = $event">
          <el-table-column type="selection" width="42" />
          <el-table-column prop="path" label="文件" min-width="420" show-overflow-tooltip />
          <el-table-column label="大小" width="100"><template #default="{ row }">{{ formatSize(row.length) }}</template></el-table-column>
        </el-table>
      </div>
      <el-empty v-else description="选择种子后预览文件" :image-size="60" />
      <template #footer>
        <el-button @click="importVisible = false">取消</el-button>
        <el-button type="primary" :loading="importing" :disabled="!torrentFile || !torrentInfo || !importSelected.length" @click="pushImport">推送选中文件</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { nextTick, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, downloadStatusText, formatSize, formatTime } from '../api'
import { store } from '../store'

const list = ref([])
const loading = ref(false)
const status = ref('')
const downloader = ref('')
const importVisible = ref(false)
const torrentFile = ref(null)
const torrentInfo = ref(null)
const importTitle = ref('')
const importAnime = ref(null)
const importDownloader = ref(null)
const importSelected = ref([])
let inspectSequence = 0
const importing = ref(false)
const subscriptionOptions = ref([])
const importTable = ref()

function statusType(s) {
  return { sent: 'success', completed: 'success', failed: 'danger', duplicate: 'info', skipped: 'info', pending: 'warning' }[s] || ''
}
let listSequence = 0
async function load() {
  const seq = ++listSequence
  loading.value = true
  try {
    const q = new URLSearchParams()
    if (status.value) q.set('status', status.value)
    if (downloader.value) q.set('downloader', downloader.value)
    const result = await api.get(`/downloads?${q}`)
    if (seq === listSequence) list.value = result || []
  } catch (e) { if (seq === listSequence) ElMessage.error(e.message) } finally { if (seq === listSequence) loading.value = false }
}
async function openImport() {
  importVisible.value = true
  importAnime.value = null
  importDownloader.value = null
  resetTorrent()
  try {
    const list = await api.get('/subscriptions')
    subscriptionOptions.value = (list || []).filter((s) => s.anime_id)
  } catch { subscriptionOptions.value = [] }
}
function resetTorrent() {
  torrentFile.value = null
  torrentInfo.value = null
  importSelected.value = []
  importTitle.value = ''
  inspectSequence++
}
async function onTorrentFile(uploadFile) {
  resetTorrent()
  const sequence = inspectSequence
  torrentFile.value = uploadFile.raw
  const fd = new FormData()
  fd.append('torrent', uploadFile.raw)
  try {
    const info = await api.post('/torrents/inspect', fd)
    if (sequence !== inspectSequence) return
    torrentInfo.value = info
    importTitle.value = info.name || ''
    await nextTick()
    if (sequence === inspectSequence) importTable.value?.toggleAllSelection()
  } catch (e) {
    if (sequence === inspectSequence) ElMessage.error(e.message)
  }
}
async function pushImport() {
  if (importing.value || !torrentFile.value || !torrentInfo.value || !importSelected.value.length) return
  importing.value = true
  try {
    const fd = new FormData()
    fd.append('torrent', torrentFile.value)
    fd.append('title', importTitle.value || torrentInfo.value.name || '')
    if (importAnime.value) fd.append('anime_id', String(importAnime.value))
    if (importDownloader.value) fd.append('downloader_id', String(importDownloader.value))
    const indices = importSelected.value.map((x) => x.index)
    fd.append('files', JSON.stringify(indices))
    await api.post('/torrents/push', fd)
    ElMessage.success('合集已推送')
    importVisible.value = false
    load()
  } catch (e) { ElMessage.error(e.message) } finally { importing.value = false }
}
async function retry(row) {
  try {
    await api.post(`/downloads/${row.id}/retry`, {})
    ElMessage.success('已重试')
    load()
  } catch (e) { ElMessage.error(e.message) }
}
onMounted(async () => { if (!store.loaded) await store.refreshGlobal(); load() })
</script>
