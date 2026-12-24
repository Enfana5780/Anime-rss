<template>
  <el-dialog v-model="visible" width="1080px" top="4vh" destroy-on-close class="anime-dialog">
    <template #header>
      <div class="row-gap">
        <span style="font-size:17px;font-weight:700">{{ title }}</span>
        <el-tag v-if="anime?.subscribed" type="success" effect="plain" size="small">已订阅</el-tag>
        <el-tag v-if="anime && anime.status !== 'airing'" type="warning" effect="plain" size="small">{{ statusText[anime.status] || anime.status }}</el-tag>
      </div>
    </template>
    <div v-loading="loading">
      <div v-if="anime" class="detail-grid">
        <div>
          <img v-if="!coverFailed" :src="coverURL(anime.id)" class="poster" @error="coverFailed = true" />
          <div v-else class="poster cover-fallback" style="display:grid;place-items:center;font-size:42px">{{ title.slice(0,1) }}</div>
          <div class="detail-meta" style="margin-top:14px">
            <div v-if="anime.title_jp"><b>日文名：</b>{{ anime.title_jp }}</div>
            <div v-if="anime.air_start"><b>放送开始：</b>{{ anime.air_start }}</div>
            <div v-if="anime.weekday_jst >= 0"><b>放送星期：</b>{{ anime.kind && anime.kind !== 'tv' ? '剧场版 / OVA' : (weekdays[anime.weekday_jst] || '未知') }}（JST）</div>
            <div v-if="anime.total_episodes"><b>话数：</b>{{ anime.total_episodes }}</div>
            <div v-if="anime.official_site">
              <b>官网：</b>
              <a v-if="safeExternal(anime.official_site)" :href="safeExternal(anime.official_site)" target="_blank" rel="noopener noreferrer">打开</a>
              <span v-else class="muted">{{ anime.official_site }}</span>
            </div>
            <div v-if="anime.bgm_subject_id"><b>Bangumi：</b><a :href="`https://bangumi.tv/subject/${anime.bgm_subject_id}`" target="_blank" rel="noreferrer">subject/{{ anime.bgm_subject_id }}</a></div>
          </div>
          <el-collapse v-if="anime.summary" style="margin-top:8px">
            <el-collapse-item title="概况介绍" name="summary">
              <div class="summary">{{ anime.summary }}</div>
            </el-collapse-item>
          </el-collapse>
        </div>
        <div>
          <div class="row-gap" style="margin-bottom:10px">
            <strong style="font-size:14px">字幕组</strong>
            <span class="small muted">选择后查看文件</span>
            <div class="spacer" />
            <el-select v-if="sources.length > 1" v-model="source" size="small" style="width:150px" @change="onSourceChange">
              <el-option v-for="s in sources" :key="s.id" :label="s.name" :value="s.id" />
            </el-select>
            <el-button size="small" :loading="refreshing" @click="refreshMeta">刷新元数据</el-button>
          </div>
          <div v-if="source !== 'mikan'" class="small muted">显示当前来源的全部资源</div>
          <div v-else-if="subgroups.length" class="subgroup-grid">
            <div
              v-for="sg in subgroups"
              :key="sg.subgroup_key"
              class="subgroup-card"
              :class="{ active: subgroup === sg.subgroup_key }"
              @click="selectSubgroup(sg)"
            >
              <div class="name">{{ sg.name }}</div>
              <div class="meta">{{ sg.latest_date || '暂无更新' }}<span v-if="sg.item_count"> · {{ sg.item_count }} 条</span></div>
            </div>
          </div>
          <el-empty v-else description="该源暂无字幕组信息" :image-size="60" />
          <div class="filter-bar" style="margin-top:16px">
            <el-checkbox v-model="onlySingle">只看单集</el-checkbox>
            <el-select v-model="resFilter" size="small" placeholder="分辨率" clearable style="width:110px">
              <el-option label="1080p" value="1080p" />
              <el-option label="2160p" value="2160p" />
              <el-option label="720p" value="720p" />
            </el-select>
            <el-select v-model="langFilter" size="small" placeholder="字幕语言" clearable style="width:120px">
              <el-option label="简体" value="simplified" />
              <el-option label="繁体" value="traditional" />
              <el-option label="双语" value="bilingual" />
            </el-select>
            <div class="spacer" />
            <span class="small muted">{{ filteredItems.length }} 条</span>
          </div>
          <el-table
            :data="filteredItems"
            height="420"
            size="small"
            row-key="id"
            @selection-change="selected = $event"
          >
            <el-table-column type="selection" width="42" :selectable="(row) => !row.pushed" />
            <el-table-column label="标题" min-width="300">
              <template #default="{ row }">
                <div style="font-size:12px;line-height:1.5">{{ row.raw_title }}</div>
                <div class="small muted">{{ row.subgroup_key }}</div>
              </template>
            </el-table-column>
            <el-table-column label="集数" width="58">
              <template #default="{ row }">
                <span>{{ row.episode ?? '合集' }}</span>
                <el-tag v-if="row.version > 1" size="small" style="margin-left:3px">v{{ row.version }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="resolution" label="分辨率" width="70" />
            <el-table-column label="字幕" width="60">
              <template #default="{ row }">{{ langText[row.lang] || '未标注' }}</template>
            </el-table-column>
            <el-table-column label="大小" width="70">
              <template #default="{ row }">{{ formatSize(row.size_bytes) }}</template>
            </el-table-column>
            <el-table-column label="发布时间" width="125">
              <template #default="{ row }">{{ formatTime(row.published_at_cst) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="76" fixed="right">
              <template #default="{ row }">
                <el-tag v-if="row.pushed" size="small" type="success">已推送</el-tag>
                <el-button v-else size="small" link type="primary" :loading="pushingId === row.id" @click="pushItems([row])">推送</el-button>
              </template>
            </el-table-column>
          </el-table>
          <div class="row-gap" style="margin-top:12px">
            <el-button :disabled="!selected.length" type="primary" plain @click="pushItems(selected)">
              下载选中（{{ selected.length }}）
            </el-button>
            <div class="spacer" />
            <el-button type="primary" @click="subscribeVisible = true">订阅此番</el-button>
          </div>
        </div>
      </div>
      <el-empty v-else-if="loaded" description="番组不存在" />
      <div v-else class="empty-state">正在加载番组信息…</div>
    </div>
    <SubscribeDialog v-if="anime" v-model="subscribeVisible" :anime="anime" :initial-subgroup="subgroup" @subscribed="onSubscribed" />
  </el-dialog>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api, coverURL, formatSize, formatTime, statusText } from '../api'
import SubscribeDialog from './SubscribeDialog.vue'

const props = defineProps({
  modelValue: Boolean,
  animeId: Number,
  initialSubgroup: String,
})
const emit = defineEmits(['update:modelValue', 'subscribed'])
const visible = computed({ get: () => props.modelValue, set: (v) => emit('update:modelValue', v) })

const anime = ref(null)
const loading = ref(false)
const loaded = ref(false)
const refreshing = ref(false)
const coverFailed = ref(false)
const subgroups = ref([])
const items = ref([])
const subgroup = ref('')
const source = ref('mikan')
const sources = ref([])
const onlySingle = ref(true)
const resFilter = ref('')
const langFilter = ref('')
const selected = ref([])
const pushingId = ref(0)
const subscribeVisible = ref(false)

const weekdays = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
function safeExternal(value) {
  try {
    const url = new URL(value, window.location.origin)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : ''
  } catch {
    return ''
  }
}
const langText = { simplified: '简体', traditional: '繁体', bilingual: '双语', cantonese: '粤语' }
const title = computed(() => anime.value?.title_cn || anime.value?.title || anime.value?.title_jp || '番组详情')
const filteredItems = computed(() => items.value.filter((it) => {
  if (onlySingle.value && it.is_batch) return false
  if (resFilter.value && it.resolution !== resFilter.value) return false
  if (langFilter.value && it.lang !== langFilter.value) return false
  return true
}))

let detailSequence = 0
let itemsSequence = 0
let metaTimer = 0
let metaPollAttempts = 0

async function load() {
  if (!props.animeId) return
  const seq = ++detailSequence
  itemsSequence++
  anime.value = null
  selected.value = []
  items.value = []
  refreshing.value = false
  loading.value = true
  loaded.value = false
  coverFailed.value = false
  cancelMetaPoll()
  try {
    const result = await api.get(`/anime/${props.animeId}`)
    if (seq !== detailSequence) return
    applyDetail(result)
    scheduleMetaPoll()
  } catch (e) {
    if (seq === detailSequence) ElMessage.error(e.message)
  } finally {
    if (seq === detailSequence) {
      loading.value = false
      loaded.value = true
    }
  }
}

function applyDetail(data, keepSelection = false) {
  const previousSource = source.value
  const previousGroup = subgroup.value
  anime.value = data
  subgroups.value = (data.subgroups || []).filter((s) => s.source === 'mikan')
  sources.value = []
  if (data.mikan_bangumi_id) sources.value.push({ id: 'mikan', name: 'Mikan' })
  if (data.moe_tag_id) sources.value.push({ id: 'bangumi_moe', name: 'bangumi.moe' })
  if (!sources.value.length) sources.value.push({ id: 'mikan', name: 'Mikan' })
  source.value = keepSelection && sources.value.some(s => s.id === previousSource) ? previousSource : sources.value[0].id
  const preferred = keepSelection ? previousGroup : props.initialSubgroup
  subgroup.value = source.value === 'mikan'
    ? subgroups.value.find(s => s.subgroup_key === preferred)?.subgroup_key || subgroups.value[0]?.subgroup_key || ''
    : ''
  loadItems()
}

function cancelMetaPoll() {
  if (metaTimer) { clearTimeout(metaTimer); metaTimer = 0 }
  metaPollAttempts = 0
}

function scheduleMetaPoll() {
  if (!anime.value?.metadata_pending || metaPollAttempts >= 4) return
  const seq = detailSequence
  metaTimer = window.setTimeout(async () => {
    if (seq !== detailSequence) return
    metaPollAttempts++
    try {
      const fresh = await api.get(`/anime/${anime.value.id}`)
      if (seq !== detailSequence) return
      applyDetail(fresh, true)
      scheduleMetaPoll()
    } catch { /* background metadata is best-effort */ }
  }, 2500)
}

function loadItems() {
  const seq = ++itemsSequence
  selected.value = []
  items.value = []
  if (!anime.value) return
  if (source.value === 'mikan') {
    const sg = subgroups.value.find((s) => s.subgroup_key === subgroup.value)
    items.value = sg?.items || []
    return
  }
  const q = new URLSearchParams({ source: source.value, subgroup: subgroup.value })
  api.get(`/anime/${anime.value.id}/items?${q}`).then((res) => {
    if (seq === itemsSequence) items.value = res.items || []
  }).catch((e) => {
    if (seq !== itemsSequence) return
    ElMessage.error(e.message)
    items.value = []
  })
}

function selectSubgroup(sg) {
  subgroup.value = sg.subgroup_key
  loadItems()
}
function onSourceChange() {
  subgroup.value = source.value === 'mikan' ? (subgroups.value[0]?.subgroup_key || '') : ''
  loadItems()
}
async function refreshMeta() {
  if (!anime.value || refreshing.value) return
  const seq = ++detailSequence
  refreshing.value = true
  cancelMetaPoll()
  try {
    const result = await api.post(`/anime/${anime.value.id}/refresh`, {})
    if (seq !== detailSequence) return
    applyDetail(result, true)
    ElMessage.success('番组详情已刷新')
    scheduleMetaPoll()
  } catch (e) { if (seq === detailSequence) ElMessage.error(e.message) } finally { if (seq === detailSequence) refreshing.value = false }
}
async function pushItems(list) {
  if (!list.length || pushingId.value) return
  pushingId.value = 1
  try {
    const res = await api.post('/push', { item_ids: list.map((x) => x.id) })
    const records = res.records || []
    const ok = records.filter((r) => r.status === 'sent').length
    const dup = records.filter((r) => r.status === 'duplicate').length
    const failed = records.filter((r) => r.status === 'failed').length
    if (ok) ElMessage.success(`已推送 ${ok} 条`)
    if (dup) ElMessage.info(`跳过重复 ${dup} 条`)
    if (failed) ElMessage.error(`失败 ${failed} 条，请检查下载器或保存目录`)
    const byItem = new Map(records.filter((r) => r.rss_item_id).map((r) => [r.rss_item_id, r]))
    const byHash = new Map(records.filter((r) => r.infohash).map((r) => [r.infohash, r]))
    for (const item of list) {
      const rec = byItem.get(item.id) || byHash.get(item.info_hash)
      if (rec && ['sent', 'duplicate', 'pending', 'completed'].includes(rec.status)) item.pushed = true
    }
  } catch (e) {
    ElMessage.error(e.message)
  } finally { pushingId.value = 0 }
}
function onSubscribed() {
  subscribeVisible.value = false
  emit('subscribed')
  ElMessage.success('订阅已创建，正在执行首次检查')
  load()
}
function closeDetail() {
  detailSequence++
  itemsSequence++
  subscribeVisible.value = false
  cancelMetaPoll()
}
watch(() => [props.modelValue, props.animeId], ([v]) => { if (v) load(); else closeDetail() })
onBeforeUnmount(closeDetail)
</script>
