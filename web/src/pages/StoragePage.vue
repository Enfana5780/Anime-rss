<template>
  <div>
    <div class="tab-toolbar">
      <el-button :loading="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
    </div>

    <el-alert
      type="info" :closable="false" show-icon style="margin-bottom:16px"
      title="清理为手动操作"
      description="应用不会自动删除日志或封面缓存。清理后无法恢复，请按需操作。"
    />

    <div class="storage-grid">
      <div class="panel panel-pad">
        <div class="storage-head">
          <div>
            <h3 class="section-title">日志</h3>
            <div class="storage-size">{{ formatBytes(stats.logs_bytes) }}</div>
            <div class="small muted">{{ stats.logs_files }} 个文件 · 检查日志 {{ stats.check_logs }} 条 · 通知记录 {{ stats.notification_logs }} 条</div>
          </div>
          <el-button type="danger" plain :loading="clearingLogs" @click="clearLogs">清理全部日志</el-button>
        </div>
        <div v-if="stats.log_files?.length" class="storage-list">
          <div v-for="file in stats.log_files" :key="file.name" class="storage-row">
            <span class="storage-name">{{ file.name }}</span>
            <span class="small muted">{{ formatBytes(file.bytes) }}</span>
          </div>
        </div>
        <el-empty v-else description="暂无日志文件" :image-size="50" />
        <p class="small muted storage-note">包含 app.log、mihomo.log、launcher.log、轮转文件、检查日志和通知发送记录。清理时如果代理正在运行，会短暂重启代理。</p>
      </div>

      <div class="panel panel-pad">
        <div class="storage-head">
          <div>
            <h3 class="section-title">图像缓存</h3>
            <div class="storage-size">{{ formatBytes(stats.covers_bytes) }}</div>
            <div class="small muted">{{ stats.covers_files }} 个封面文件</div>
          </div>
          <el-button type="danger" plain :loading="clearingCovers" @click="clearCovers">清理全部图像缓存</el-button>
        </div>
        <div class="cover-preview">
          <el-icon :size="38"><Picture /></el-icon>
          <div class="small muted">清理后不会影响订阅和视频文件；下次打开番组时会按原封面地址重新下载。</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'

const stats = reactive({
  logs_bytes: 0, logs_files: 0, log_files: [],
  covers_bytes: 0, covers_files: 0,
  check_logs: 0, notification_logs: 0,
})
const loading = ref(false)
const clearingLogs = ref(false)
const clearingCovers = ref(false)

function formatBytes(n) {
  n = Number(n) || 0
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++ }
  return `${n.toFixed(n >= 10 || i === 0 ? 0 : 1)} ${units[i]}`
}

async function load() {
  loading.value = true
  try {
    Object.assign(stats, await api.get('/storage'))
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    loading.value = false
  }
}

async function clearLogs() {
  try {
    await ElMessageBox.confirm(
      '将删除全部日志文件、检查日志和通知发送记录，无法恢复。确定继续？',
      '清理全部日志',
      { type: 'warning', confirmButtonText: '清理' },
    )
  } catch { return }
  clearingLogs.value = true
  try {
    const res = await api.post('/storage/clear-logs', {})
    Object.assign(stats, res.storage || {})
    if (res.result?.warning) ElMessage.warning(res.result.warning)
    else if (res.result?.proxy_restarted) ElMessage.success('日志已清理，代理已重启')
    else ElMessage.success('日志已清理')
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    clearingLogs.value = false
  }
}

async function clearCovers() {
  try {
    await ElMessageBox.confirm(
      '将删除全部封面缓存，不影响订阅和视频文件。下次打开番组时会重新下载。确定继续？',
      '清理全部图像缓存',
      { type: 'warning', confirmButtonText: '清理' },
    )
  } catch { return }
  clearingCovers.value = true
  try {
    const res = await api.post('/storage/clear-covers', {})
    Object.assign(stats, res.storage || {})
    ElMessage.success(`已清理 ${res.result?.removed_files || 0} 个封面文件`)
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    clearingCovers.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.storage-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
.storage-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.storage-size { font-size: 28px; font-weight: 700; margin: 4px 0; }
.storage-list { margin-top: 16px; border-top: 1px dashed var(--line); }
.storage-row { display: flex; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px dashed var(--line); font-size: 13px; }
.storage-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.storage-note { margin: 14px 0 0; line-height: 1.6; }
.cover-preview { display: flex; align-items: center; gap: 14px; margin-top: 22px; padding: 18px; border: 1px dashed var(--line); border-radius: 12px; }
@media (max-width: 1000px) { .storage-grid { grid-template-columns: 1fr; } }
</style>
