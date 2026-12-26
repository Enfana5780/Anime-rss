<template>
  <div>
    <div class="page-head">
      <div>
        <h2>我的订阅</h2>
      </div>
      <div class="head-actions">
        <el-button :loading="checkLogLoading" @click="openCheckLogs"><el-icon><Tickets /></el-icon>检查日志</el-button>
        <el-select v-model="statusFilter" style="width:120px">
          <el-option label="进行中" value="active" />
          <el-option label="全部" value="all" />
          <el-option label="已归档" value="archived" />
        </el-select>
        <el-button :loading="loading || !!refreshing" @click="refreshTotals" title="刷新列表并重新查询缺少集数或等待归档的订阅">
          <el-icon v-if="!refreshing"><Refresh /></el-icon>{{ refreshing || '刷新' }}
        </el-button>
      </div>
    </div>

    <div class="stat-grid">
      <div class="stat-card"><div class="label">订阅总数</div><div class="value">{{ list.length }}</div></div>
      <div class="stat-card"><div class="label">连载中</div><div class="value">{{ list.filter(s => (s.anime_status || 'airing') === 'airing').length }}</div></div>
      <div class="stat-card"><div class="label">本周已更新</div><div class="value">{{ list.filter(s => s.enabled && s.anime_status !== 'archived' && s.schedule?.found_this_week).length }}</div></div>
      <div class="stat-card"><div class="label">疑似停更</div><div class="value">{{ list.filter(s => s.enabled && s.anime_status !== 'archived' && s.schedule?.state === 'HIATUS').length }}</div></div>
    </div>

    <div class="panel panel-pad">
      <el-alert v-if="networkIssues > 1" type="warning" show-icon :closable="false" style="margin-bottom:12px"
        :title="`${networkIssues} 条订阅上次未能连接 Bangumi，暂时保留订阅。可在信息源设置中检查连接方式，悬停查看各条详情。`" />
      <el-table v-if="loading || filteredList.length" :data="filteredList" v-loading="loading" :empty-text="loading ? '正在加载…' : '暂无订阅'" row-key="id">
        <el-table-column label="番名" min-width="240">
          <template #default="{ row }">
            <a v-if="row.anime_id" class="link-title" @click="openAnime(row.anime_id)">{{ row.title }}</a>
            <span v-else>{{ row.title }}</span>
            <div class="small muted">{{ row.source_id }}<span v-if="row.mode === 'keyword'"> · 关键词</span><span v-if="row.mode === 'custom_url'"> · 自定义 RSS</span></div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="86">
          <template #default="{ row }">
            <el-tag v-if="row.finale_pending" type="warning" size="small" effect="plain" title="末集已下载，正在等待总集数复核或相关任务完成">待归档</el-tag>
            <el-tag v-else :type="statusType(row.anime_status)" size="small" effect="plain">{{ statusText[row.anime_status] || row.anime_status || '连载中' }}</el-tag>
            <div v-if="row.enabled && !row.finale_pending && row.anime_status !== 'archived'" class="small muted" style="margin-top:4px">{{ scheduleText[row.schedule?.state] || '—' }}</div>
          </template>
        </el-table-column>
        <el-table-column label="进度 / 缺失" width="132">
          <template #default="{ row }">
            <div>已收录 {{ row.available_count ?? row.downloaded_count }} 集</div>
            <div v-if="row.total_episodes" class="small muted">全 {{ row.total_episodes }} 集</div>
            <div v-else-if="row.anime_id && row.source_id === 'mikan' && !row.season_note" class="small muted">总集数待确认</div>
            <el-tooltip v-if="networkIssues > 1 && networkIssue(row)" :content="row.season_note" placement="top">
              <span class="small muted" tabindex="0">{{ row.total_episodes ? '集数待复核' : '总集数待确认' }}</span>
            </el-tooltip>
            <div v-else-if="row.season_note" class="small" style="color:var(--el-color-warning-dark-2)">{{ row.season_note }}</div>
            <div v-if="row.filters?.episode_offset" class="small muted">偏移 {{ row.filters.episode_offset }}</div>
            <el-tag
              v-if="row.missing_episodes?.length"
              size="small"
              type="warning"
              style="margin-top:3px"
              :title="missingTitle(row)"
            >缺 {{ row.missing_episodes.length }} 集</el-tag>
            <span v-else class="small muted">无缺集</span>
          </template>
        </el-table-column>
        <el-table-column label="下次检查（北京）" width="164">
          <template #default="{ row }"><span class="small nowrap">{{ row.enabled && row.anime_status !== 'archived' ? formatTime(row.schedule?.next_poll_at) : '—' }}</span>
            <div v-if="row.enabled && row.schedule?.weekday_cst >= 0" class="small muted">预计{{ weekdays[row.schedule.weekday_cst] }} {{ row.schedule.t_cst }}</div>
          </template>
        </el-table-column>
        <el-table-column label="启用" width="64" align="center">
          <template #default="{ row }">
            <el-switch :disabled="row.anime_status === 'archived'" :model-value="row.enabled" @change="(v) => toggle(row, v)" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <div class="sub-actions">
              <el-button v-if="row.anime_status === 'archived'" size="small" link type="primary" @click="more('restore', row)">恢复</el-button>
              <el-button v-else size="small" link type="primary" :loading="checking.has(row.id)" @click="check(row, $event)">检查</el-button>
              <el-dropdown trigger="click" @command="(cmd) => more(cmd, row)">
                <el-button size="small" link class="more-btn">更多<el-icon><ArrowDown /></el-icon></el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="fill">补齐</el-dropdown-item>
                    <el-dropdown-item command="edit">编辑</el-dropdown-item>
                    <el-dropdown-item v-if="row.anime_status !== 'archived'" command="pause">暂停本周调度</el-dropdown-item>
                    <el-dropdown-item v-if="row.anime_status !== 'archived'" command="archive">归档</el-dropdown-item>
                    <el-dropdown-item command="delete" divided>删除订阅</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else :description="emptyDescription" :image-size="80" />
    </div>

    <AnimeDialog v-model="animeVisible" :anime-id="animeID" @subscribed="load" />

    <el-dialog v-model="fillVisible" title="补齐预览" width="820px">
      <div class="row-gap" style="margin-bottom:12px">
        <el-radio-group :disabled="fillLoading" v-model="fillMode" @change="previewFill">
          <el-radio-button label="latest">最新</el-radio-button>
          <el-radio-button label="missing">缺失</el-radio-button>
          <el-radio-button label="all">全部可用</el-radio-button>
        </el-radio-group>
        <span class="small muted">已有 {{ fill?.existing || 0 }} 集，缺失 {{ fill?.missing?.length || 0 }} 集</span>
        <div class="spacer" />
        <el-button size="small" :loading="fillLoading" @click="previewFill">刷新预览</el-button>
      </div>
      <el-table :data="fill?.entries || []" size="small" height="380" v-loading="fillLoading">
        <el-table-column label="选择" width="60">
          <template #default="{ row }"><el-checkbox v-if="row.action === 'download'" v-model="row.selected" :disabled="fillLoading" aria-label="补齐此项" /></template>
        </el-table-column>
        <el-table-column label="标题" min-width="320">
          <template #default="{ row }"><div style="font-size:12px">{{ row.item.raw_title }}</div></template>
        </el-table-column>
        <el-table-column label="集数" width="60">
          <template #default="{ row }">{{ row.item.episode ?? '—' }}</template>
        </el-table-column>
        <el-table-column label="结果" width="90">
          <template #default="{ row }">
            <el-tag v-if="row.action === 'download'" size="small" :type="row.selected ? 'success' : 'info'">{{ row.selected ? '将下载' : '跳过' }}</el-tag>
            <el-tag v-else size="small" type="info">跳过</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="reason" label="原因" width="160" />
      </el-table>
      <template #footer>
        <el-button @click="fillVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!fillIDs.length" :loading="fillLoading" @click="executeFill">补齐选中 {{ fillIDs.length }} 项</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="checkLogVisible" title="检查日志" size="min(1180px, 94vw)" class="check-log-drawer">
      <div class="check-log-body">
      <div class="row-gap check-log-toolbar" style="margin-bottom:12px">
        <el-select v-model="checkLogSub" clearable placeholder="全部订阅" style="width:240px" @change="loadCheckLogs">
          <el-option v-for="s in list" :key="s.id" :label="s.title" :value="s.id" />
        </el-select>
        <div class="spacer" />
        <el-button size="small" :loading="checkLogLoading" @click="loadCheckLogs">刷新</el-button>
        <el-button size="small" type="danger" plain @click="clearCheckLogs">清空日志</el-button>
      </div>
      <div class="check-log-table-wrap">
      <el-table v-if="checkLogLoading || checkLogs.length" :data="checkLogs" size="small" height="calc(100vh - 190px)" v-loading="checkLogLoading">
        <el-table-column label="时间" width="150">
          <template #default="{ row }"><span class="small">{{ formatTime(row.created_at) }}</span></template>
        </el-table-column>
        <el-table-column prop="title" label="订阅" min-width="180" show-overflow-tooltip />
        <el-table-column label="触发" width="80">
          <template #default="{ row }">{{ triggerText[row.trigger] || row.trigger }}</template>
        </el-table-column>
        <el-table-column label="结果" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="checkLogTag(row.status)">{{ checkLogText[row.status] || row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="抓取 / 推送" width="120">
          <template #default="{ row }">
            <span class="small">抓取 {{ row.fetched }} · 推送 {{ row.pushed }}</span>
            <div v-if="row.failed" class="small" style="color:#e6a23c">失败 {{ row.failed }}</div>
          </template>
        </el-table-column>
        <el-table-column label="耗时" width="80">
          <template #default="{ row }"><span class="small">{{ row.duration_ms }} ms</span></template>
        </el-table-column>
        <el-table-column label="下次检查（北京）" width="164">
          <template #default="{ row }"><span class="small nowrap">{{ formatTime(row.next_poll_at) }}</span></template>
        </el-table-column>
        <el-table-column label="信息" min-width="180" show-overflow-tooltip>
          <template #default="{ row }"><span class="small">{{ row.error || row.message || '—' }}</span></template>
        </el-table-column>
      </el-table>
      </div>
      <el-empty v-if="!checkLogLoading && !checkLogs.length" description="暂无检查记录" :image-size="60" />
      </div>
    </el-drawer>

    <el-dialog v-model="editVisible" title="编辑订阅" width="680px">
      <el-form v-if="editing" label-width="96px">
        <el-form-item label="名称"><el-input v-model="editForm.title" /></el-form-item>
        <el-form-item label="启用"><el-switch :disabled="editing.anime_status === 'archived'" v-model="editForm.enabled" /></el-form-item>
        <el-form-item label="通知"><el-switch v-model="editForm.notify_enabled" /><span class="small muted" style="margin-left:8px">关闭后同时跳过重命名、媒体库刷新和任务清理</span></el-form-item>
        <el-form-item label="保存模板">
          <el-select v-model="editForm.save_template" allow-create filterable style="width:100%">
            <el-option v-for="t in store.templates" :key="t.template" :label="`${t.name} · ${t.template}`" :value="t.template" />
          </el-select>
        </el-form-item>
        <el-form-item label="下载器">
          <el-select v-model="editForm.downloader_id" clearable placeholder="跟随默认" style="width:100%">
            <el-option v-for="d in store.downloaders" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="预计上传 T">
          <el-input v-model="editForm.t_cst" @input="editForm.t_locked = true" placeholder="22:00" style="width:120px" />
          <el-checkbox v-model="editForm.t_locked" style="margin-left:10px">锁定时刻</el-checkbox>
        </el-form-item>
        <el-form-item label="调度星期（北京）">
          <el-select v-model="editForm.weekday_cst" style="width:150px">
            <el-option label="自动学习" :value="-2" />
            <el-option label="每天 / 固定间隔" :value="-1" />
            <el-option v-for="(w, i) in weekdays" :key="i" :label="w" :value="i" />
          </el-select>
        </el-form-item>
        <el-form-item label="字幕组优先级">
          <el-select v-model="editForm.subgroup_keys" multiple filterable allow-create style="width:100%">
            <el-option v-for="s in editing.subgroups || []" :key="s.subgroup_key" :label="s.name" :value="s.subgroup_key" />
          </el-select>
        </el-form-item>
        <el-form-item label="分辨率">
          <el-checkbox-group v-model="editForm.filters.resolutions">
            <el-checkbox label="1080p">1080p</el-checkbox>
            <el-checkbox label="2160p">2160p</el-checkbox>
            <el-checkbox label="720p">720p</el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item label="字幕">
          <el-select v-model="editForm.filters.language" style="width:150px">
            <el-option label="不限" value="any" />
            <el-option label="简体" value="simplified" />
            <el-option label="繁体" value="traditional" />
            <el-option label="双语" value="bilingual" />
          </el-select>
        </el-form-item>
        <el-form-item label="其它">
          <el-checkbox v-model="editForm.filters.allow_batch">允许合集</el-checkbox>
          <el-checkbox v-model="editForm.filters.latest_only">只下最新</el-checkbox>
          <el-checkbox v-model="editForm.filters.skip_half_episode">跳过 .5 集</el-checkbox>
        </el-form-item>
        <el-form-item label="排除规则">
          <el-input v-model="editForm.excludeText" type="textarea" :rows="2" placeholder="每行一条正则" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEdit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, formatTime, scheduleText, statusText } from '../api'
import { store } from '../store'
import AnimeDialog from '../components/AnimeDialog.vue'

function missingTitle(row) {
  const offset = Number(row.filters?.episode_offset || 0)
  const eps = (row.missing_episodes || []).map((ep) => (
    offset > 0 ? `第 ${ep} 集（原始第 ${ep + offset} 集）` : `第 ${ep} 集`
  ))
  return `缺失：${eps.join('、')}（只统计已下载范围内的中间缺口）`
}

const list = ref([])
const statusFilter = ref('active')
const weekdays = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
const loading = ref(false)
const refreshing = ref('')
const checking = reactive(new Set())
const animeVisible = ref(false)
const animeID = ref(0)
const fillVisible = ref(false)
const fillLoading = ref(false)
const fill = ref(null)
const fillIDs = computed(() => (fill.value?.entries || []).filter(e => e.action === 'download' && e.selected).map(e => e.item.id))
let previewSequence = 0
const fillMode = ref('missing')
const fillTarget = ref(null)
const editVisible = ref(false)
const editing = ref(null)
const editForm = reactive(emptyEdit())
const saving = ref(false)
const checkLogVisible = ref(false)
const checkLogLoading = ref(false)
const checkLogs = ref([])
const checkLogSub = ref(null)
const triggerText = { created: '首次', scheduled: '定时', manual: '手动', daily_fill: '每日补齐', manual_fill: '手动补齐' }
const checkLogText = { success: '成功', partial: '部分失败', failed: '失败', skipped: '跳过' }
function checkLogTag(status) {
  return { success: 'success', partial: 'warning', failed: 'danger', skipped: 'info' }[status] || 'info'
}

function emptyEdit() {
  return {
    title: '', enabled: true, notify_enabled: true, save_template: '', downloader_id: null,
    t_cst: '22:00', weekday_cst: -1,
    subgroup_keys: [],
    filters: { resolutions: ['1080p'], language: 'any', allow_batch: false, latest_only: false, skip_half_episode: true, exclude: [] },
    excludeText: '',
  }
}
const filteredList = computed(() => {
  if (statusFilter.value === 'all') return list.value
  if (statusFilter.value === 'archived') return list.value.filter((s) => s.anime_status === 'archived')
  return list.value.filter((s) => s.anime_status !== 'archived')
})
function networkIssue(row) {
  return /^Bangumi (连接超时|域名解析失败|代理不可用|连接失败)/.test(row.season_note || '')
}
const networkIssues = computed(() => filteredList.value.filter(networkIssue).length)
const emptyDescription = computed(() => list.value.length
  ? '当前筛选条件下没有订阅'
  : '还没有订阅，去新番周表选择番组与字幕组吧')

function statusType(s) {
  return { finished: 'success', archived: 'info', hiatus: 'warning' }[s] || ''
}
async function load() {
  loading.value = true
  try { list.value = await api.get('/subscriptions') } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
function openAnime(id) { animeID.value = id; animeVisible.value = true }
async function toggle(row, enabled) {
  try { await api.post(`/subscriptions/${row.id}/enable`, { enabled }); row.enabled = enabled } catch (e) { ElMessage.error(e.message) }
}
async function refreshTotals() {
  if (refreshing.value) return
  refreshing.value = '刷新中'
  let failed = 0
  try {
    await load()
    const pending = list.value.filter(row => row.enabled && row.anime_id && row.anime_status !== 'archived' &&
      (!row.total_episodes || row.finale_pending))
    const unique = [...new Map(pending.map(row => [row.anime_id, row])).values()]
    for (const [index, row] of unique.entries()) {
      if (checking.has(row.id)) continue
      refreshing.value = `核对集数 ${index + 1}/${unique.length}`
      checking.add(row.id)
      try {
        const updated = await api.post(`/subscriptions/${row.id}/season-total`, {})
        row.total_episodes = updated.total_episodes
        row.season_note = updated.season_note
        row.anime_status = updated.anime_status
        row.enabled = updated.enabled
        row.finale_pending = updated.finale_pending
        if (updated.season_note || !updated.total_episodes) failed++
      } catch { failed++ } finally { checking.delete(row.id) }
    }
    if (unique.length) await load()
    if (failed && (networkIssues.value < 2 || failed > networkIssues.value)) ElMessage.warning(`有 ${failed} 部番剧未能完成核对，请查看进度栏`)
  } finally { refreshing.value = '' }
}

async function check(row, event) {
  if (checking.has(row.id)) return
  checking.add(row.id)
  event?.currentTarget?.blur()
  const loadingMsg = ElMessage({ message: '正在检查…', duration: 0 })
  try {
    const res = await api.post(`/subscriptions/${row.id}/check`, {})
    if (res.pushed) ElMessage.success(`已推送 ${res.pushed} 条`)
    else if (res.failed) ElMessage.error(res.message || '检查失败')
    else ElMessage.info(res.message || '没有新条目')
  } catch (e) { ElMessage.error(e.message) }
  finally { loadingMsg.close(); checking.delete(row.id); await load() }
}
async function openCheckLogs() {
  checkLogVisible.value = true
  await loadCheckLogs()
}
async function loadCheckLogs() {
  checkLogLoading.value = true
  try {
    let url = '/check-logs?limit=200'
    if (checkLogSub.value) url += `&subscription_id=${checkLogSub.value}`
    const res = await api.get(url)
    checkLogs.value = res.items || []
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    checkLogLoading.value = false
  }
}
async function clearCheckLogs() {
  try {
    await ElMessageBox.confirm('将删除全部检查日志，无法恢复。确定继续？', '清空检查日志', { type: 'warning', confirmButtonText: '清空' })
    await api.del('/check-logs')
    checkLogs.value = []
    ElMessage.success('检查日志已清空')
  } catch (e) {
    if (e !== 'cancel') ElMessage.error(e.message || '操作取消')
  }
}
async function more(cmd, row) {
  try {
    if (cmd === 'fill') {
      openFill(row)
    } else if (cmd === 'edit') {
      openEdit(row)
    } else if (cmd === 'pause') {
      await api.post(`/subscriptions/${row.id}/pause-week`, {})
      ElMessage.success('已暂停本周调度')
      load()
    } else if (cmd === 'archive') {
      await ElMessageBox.confirm('归档后停止轮询，可在归档筛选或恢复操作中找回。', '归档订阅', { type: 'warning' })
      await api.post(`/subscriptions/${row.id}/archive`, {})
      ElMessage.success('已归档'); load()
    } else if (cmd === 'restore') {
      await api.post(`/subscriptions/${row.id}/restore`, {})
      ElMessage.success('已恢复'); load()
    } else if (cmd === 'delete') {
      await ElMessageBox.confirm('删除订阅不会删除已下载文件，但会移除订阅与调度记录。', '删除订阅', { type: 'warning', confirmButtonText: '删除' })
      await api.del(`/subscriptions/${row.id}`)
      ElMessage.success('已删除'); load()
    }
  } catch (e) { if (e !== 'cancel') ElMessage.error(e.message || '操作取消') }
}
async function openFill(row) {
  fillTarget.value = row
  fillMode.value = 'missing'
  fillVisible.value = true
  await previewFill()
}
async function previewFill() {
  if (!fillTarget.value) return
  const seq = ++previewSequence
  fill.value = null
  fillLoading.value = true
  try {
    const result = await api.post(`/subscriptions/${fillTarget.value.id}/fill`, { preview: true, mode: fillMode.value })
    if (seq === previewSequence) fill.value = result
  } catch (e) {
    if (seq === previewSequence) ElMessage.error(e.message)
  } finally {
    if (seq === previewSequence) fillLoading.value = false
  }
}
async function executeFill() {
  if (fillLoading.value || !fillIDs.value.length) return
  fillLoading.value = true
  try {
    const res = await api.post(`/subscriptions/${fillTarget.value.id}/fill`, { mode: fillMode.value, item_ids: fillIDs.value })
    const records = res.records || []
    const sent = records.filter((r) => r.status === 'sent').length
    const failed = records.filter((r) => r.status === 'failed').length
    if (sent) ElMessage.success(`已推送 ${sent} 条`)
    if (failed) ElMessage.error(`失败 ${failed} 条`)
    if (!sent && !failed) ElMessage.info('没有新增推送，所选资源可能已处理或正在排队')
    fillVisible.value = false
    load()
  } catch (e) { ElMessage.error(e.message) } finally { fillLoading.value = false }
}
function openEdit(row) {
  editing.value = row
  Object.assign(editForm, emptyEdit())
  editForm.title = row.title
  editForm.enabled = row.enabled
  editForm.notify_enabled = row.notify_enabled !== false
  editForm.save_template = row.save_template || store.settings.default_template
  editForm.downloader_id = row.downloader_id || null
  editForm.t_cst = row.schedule?.t_cst || store.settings.default_t || '22:00'
  editForm.t_locked = !!row.schedule?.t_locked
  editForm.weekday_cst = row.params?.weekday_cst ?? -2
  editForm.subgroup_keys = (row.subgroups || []).map((s) => s.subgroup_key)
  editForm.filters = { ...emptyEdit().filters, ...(row.filters || {}) }
  if (!editForm.filters.fish_days) editForm.filters.fish_days = 30
  editForm.excludeText = (row.filters?.exclude || []).join('\n')
  editVisible.value = true
}
async function saveEdit() {
  if (!editing.value) return
  saving.value = true
  try {
    const filters = { ...editForm.filters, exclude: editForm.excludeText.split('\n').map((x) => x.trim()).filter(Boolean) }
    const params = { ...(editing.value.params || {}), t_cst: editForm.t_cst, t_locked: editForm.t_locked }
    if (editForm.weekday_cst === -2) delete params.weekday_cst
    else params.weekday_cst = editForm.weekday_cst
    await api.put(`/subscriptions/${editing.value.id}`, {
      title: editForm.title,
      enabled: editForm.enabled,
      notify_enabled: editForm.notify_enabled,
      save_template: editForm.save_template,
      downloader_id: editForm.downloader_id || 0,
      subgroup_keys: editForm.subgroup_keys,
      params,
      filters,
    })
    ElMessage.success('已保存')
    editVisible.value = false
    load()
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
onMounted(load)
</script>

<style scoped>
.link-title { cursor: pointer; font-weight: 600; }
.link-title:hover { color: var(--brand); }
.sub-actions { display: flex; align-items: center; gap: 10px; white-space: nowrap; }
.sub-actions .el-button { margin-left: 0; line-height: 1; }
.sub-actions .el-button.is-link:focus:not(:focus-visible) { background: transparent; box-shadow: none; }
.sub-actions .el-dropdown { display: inline-flex; align-items: center; }
.more-btn { gap: 2px; }
.check-log-body { padding: 2px 6px 8px; }
.check-log-toolbar .el-select { flex: 0 0 240px; }
.check-log-table-wrap { overflow-x: auto; }
.check-log-table-wrap :deep(.el-table) { min-width: 760px; }
@media (max-width: 900px) {
  .check-log-body { padding: 0; }
  .check-log-table-wrap :deep(.el-table) { min-width: 760px; }
  .check-log-toolbar .el-select { flex: 1 1 100%; width: 100% !important; }
  .check-log-toolbar .spacer { display: none; }
  .check-log-toolbar .el-button { flex: 1 1 0; }
}
</style>
