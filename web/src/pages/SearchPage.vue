<template>
  <div>
    <div class="page-head">
      <div>
        <h2>Mikan 资源检索</h2>
      </div>
      <div class="head-actions">
        <el-button :loading="loading" @click="search"><el-icon><Refresh /></el-icon>重新检索</el-button>
      </div>
    </div>

    <div class="panel panel-pad" style="margin-bottom:18px">
      <div class="row-gap">
        <el-input
          v-model="keyword"
          placeholder="输入番名或关键词"
          clearable
          size="large"
          style="max-width:500px"
          @keyup.enter="search"
        >
          <template #prefix><el-icon><Search /></el-icon></template>
        </el-input>
        <el-button type="primary" size="large" :loading="loading" @click="search">检索</el-button>
      </div>
    </div>

    <div v-if="groups.length" class="filter-bar">
      <span class="small muted">字幕组</span>
      <button
        v-for="g in groups"
        :key="g.key"
        class="day-tab"
        :class="{ active: g.key === activeKey }"
        @click="activeKey = g.key"
      >
        {{ g.name }} <span class="count">{{ g.count }}</span>
      </button>
      <div class="spacer" />
      <el-input v-model="saveTitle" placeholder="保存名称，默认使用关键词" style="width:260px" />
      <el-select v-model="downloaderID" clearable placeholder="下载器：跟随默认" style="width:190px">
        <el-option v-for="d in store.downloaders" :key="d.id" :label="d.name" :value="d.id" />
      </el-select>
      <el-button type="primary" plain :disabled="!selectedRows.length" @click="pushSelected">
        下载选中（{{ selectedRows.length }}）
      </el-button>
    </div>

    <div class="panel panel-pad">
      <div class="row-gap" style="margin-bottom:10px">
        <strong>{{ activeGroup?.name || '资源结果' }}</strong>
        <span class="small muted" v-if="loading">正在获取 Mikan 搜索页…</span>
        <span class="small muted" v-else>{{ filteredItems.length }} 条</span>
      </div>
      <el-table
        v-if="loading || filteredItems.length"
        :data="filteredItems"
        v-loading="loading"
        :empty-text="loading ? '正在加载…' : '暂无结果'"
        size="small"
        row-key="id"
        height="560"
        @selection-change="selectedRows = $event"
      >
        <el-table-column type="selection" width="42" :selectable="(row) => !row.pushed" />
        <el-table-column label="标题" min-width="420">
          <template #default="{ row }">
            <div style="font-size:12px;line-height:1.5">{{ row.raw_title }}</div>
            <div class="small muted">{{ row.subgroup_name || row.subgroup_key || '未识别字幕组' }}</div>
          </template>
        </el-table-column>
        <el-table-column label="集数" width="62">
          <template #default="{ row }">{{ row.episode ?? (row.is_batch ? '合集' : '—') }}</template>
        </el-table-column>
        <el-table-column prop="resolution" label="分辨率" width="78" />
        <el-table-column label="字幕" width="68">
          <template #default="{ row }">{{ langText[row.lang] || '未标注' }}</template>
        </el-table-column>
        <el-table-column label="发布" width="140">
          <template #default="{ row }">{{ formatTime(row.published_at_cst) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="86">
          <template #default="{ row }">
            <el-tag v-if="row.pushed" size="small" type="success">已推送</el-tag>
            <span v-else class="small muted">可下载</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="72" fixed="right">
          <template #default="{ row }">
            <el-button v-if="!row.pushed" size="small" link type="primary" :loading="pushingId === row.id" @click="pushItems([row])">推送</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="暂无结果" :image-size="70" />
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api, formatTime } from '../api'
import { store } from '../store'

const route = useRoute()
const router = useRouter()
const keyword = ref(route.query.keyword || '')
const groups = ref([])
const activeKey = ref('')
const selectedRows = ref([])
const loading = ref(false)
const pushingId = ref(0)
const saveTitle = ref('')
const downloaderID = ref(null)
const langText = { simplified: '简体', traditional: '繁体', bilingual: '双语', cantonese: '粤语' }

const activeGroup = computed(() => groups.value.find((g) => g.key === activeKey.value) || groups.value[0])
const filteredItems = computed(() => activeGroup.value?.items || [])

let searchSequence = 0
let previousKeyword = ''
async function search() {
  const q = keyword.value.trim()
  if (!q) return
  const seq = ++searchSequence
  loading.value = true
  groups.value = []
  selectedRows.value = []
  try {
    const res = await api.post('/search', { type: 'mikan', keyword: q })
    if (seq !== searchSequence) return
    groups.value = res.groups || []
    activeKey.value = groups.value[0]?.key || ''
    if (!saveTitle.value || saveTitle.value === previousKeyword) saveTitle.value = q
    previousKeyword = q
    router.replace({ path: '/search', query: { keyword: q } })
  } catch (e) {
    if (seq !== searchSequence) return
    ElMessage.error(e.message)
    groups.value = []
  } finally { if (seq === searchSequence) loading.value = false }
}

async function pushSelected() {
  await pushItems(selectedRows.value)
}

async function pushItems(list) {
  if (!list.length || pushingId.value) return
  pushingId.value = list[0].id
  try {
    const res = await api.post('/push', {
      item_ids: list.map((x) => x.id),
      save_title: saveTitle.value || keyword.value.trim(),
      downloader_id: downloaderID.value || null,
    })
    const records = res.records || []
    const ok = records.filter((r) => r.status === 'sent').length
    const dup = records.filter((r) => r.status === 'duplicate').length
    const failed = records.filter((r) => r.status === 'failed').length
    if (ok) ElMessage.success(`已推送 ${ok} 条`)
    if (dup) ElMessage.info(`跳过重复 ${dup} 条`)
    if (failed) ElMessage.error(`失败 ${failed} 条，请检查下载器或保存目录`)
    const byItem = new Map(records.filter((r) => r.rss_item_id).map((r) => [r.rss_item_id, r]))
    const byHash = new Map(records.filter((r) => r.infohash).map((r) => [r.infohash, r]))
    for (const row of list) {
      const rec = byItem.get(row.id) || byHash.get(row.info_hash)
      if (rec && ['sent', 'duplicate', 'pending', 'completed'].includes(rec.status)) row.pushed = true
    }
  } catch (e) {
    ElMessage.error(e.message)
  } finally { pushingId.value = 0 }
}

watch(activeKey, () => { selectedRows.value = [] })

watch(() => route.query.keyword, (v) => {
  const q = String(v || '').trim()
  if (q && q !== keyword.value.trim()) {
    keyword.value = q
    search()
  }
})

onMounted(() => {
  if (!store.loaded) store.refreshGlobal()
  if (keyword.value) search()
})
</script>
