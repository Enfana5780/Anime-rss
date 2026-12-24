<template>
  <div>
    <div class="page-head">
      <div>
        <h2>剧场版 · OVA · SP</h2>
      </div>
      <div class="head-actions">
        <el-select v-model="year" style="width:100px" @change="load(false)">
          <el-option v-for="y in years" :key="y" :label="`${y} 年`" :value="y" />
        </el-select>
        <el-select v-model="season" style="width:90px" @change="load(false)">
          <el-option v-for="s in seasons" :key="s" :label="s" :value="s" />
        </el-select>
        <el-button :loading="loading" @click="load(true)"><el-icon><Refresh /></el-icon>刷新</el-button>
      </div>
    </div>

    <el-tabs v-model="tab">
      <el-tab-pane label="剧场版" name="movie" />
      <el-tab-pane label="OVA" name="ova" />
      <el-tab-pane label="SP · 番外" name="sp" />
    </el-tabs>

    <div v-loading="loading">
      <div v-if="tab !== 'sp'">
        <div v-if="items.length" class="anime-grid">
          <AnimeCard v-for="an in items" :key="an.id" :anime="an" @open="openAnime" />
        </div>
        <div v-else class="panel empty-state">
          <el-icon class="icon"><Film /></el-icon>
          <div>{{ loading ? '正在获取…' : '该季度暂无条目' }}</div>
        </div>
      </div>
      <div v-else>
        <div class="filter-bar">
          <el-input v-model="spKeyword" placeholder="搜索 SP / 番外 / 特别篇" clearable style="max-width:320px" @keyup.enter="goSearch" />
          <el-button type="primary" plain @click="goSearch"><el-icon><Search /></el-icon>检索 SP</el-button>
          <div class="spacer" />
          <el-button @click="loadSP"><el-icon><Refresh /></el-icon>刷新条目</el-button>
        </div>
        <el-table :data="spItems" v-loading="spLoading" row-key="id">
          <el-table-column label="标题" min-width="360">
            <template #default="{ row }">
              <div style="font-size:12px">{{ row.raw_title }}</div>
              <div class="small muted">{{ row.subgroup_key }}</div>
            </template>
          </el-table-column>
          <el-table-column prop="kind" label="类型" width="70" />
          <el-table-column prop="resolution" label="分辨率" width="80" />
          <el-table-column label="发布时间" width="145">
            <template #default="{ row }">{{ formatTime(row.published_at_cst) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="90" fixed="right">
            <template #default="{ row }">
              <el-tag v-if="row.pushed" size="small" type="success">已推送</el-tag>
              <el-button v-else size="small" link type="primary" @click="pushItem(row)">推送</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div v-if="!spItems.length && !spLoading" class="panel empty-state">
          <el-icon class="icon"><VideoCamera /></el-icon>
          <div>暂无 SP 条目，可先通过检索或订阅获取</div>
        </div>
      </div>
    </div>

    <AnimeDialog v-model="dialogVisible" :anime-id="selectedId" @subscribed="load()" />
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useRouter } from 'vue-router'
import { api, formatTime } from '../api'
import AnimeCard from '../components/AnimeCard.vue'
import AnimeDialog from '../components/AnimeDialog.vue'

const router = useRouter()
const seasons = ['冬', '春', '夏', '秋']
// Use Beijing's calendar even if the browser is in a different time zone.
const now = new Date(Date.now() + 8 * 3600_000)
const currentSeason = ['冬', '春', '夏', '秋'][Math.floor(now.getUTCMonth() / 3)]
const years = Array.from({ length: 5 }, (_, i) => now.getUTCFullYear() - 2 + i)
const year = ref(now.getUTCFullYear())
const season = ref(currentSeason)
const tab = ref('movie')
const rows = ref([])
const loading = ref(false)
const spItems = ref([])
const spLoading = ref(false)
const spKeyword = ref('SP')
const dialogVisible = ref(false)
const selectedId = ref(0)
const items = computed(() => {
  if (tab.value === 'movie') return (rows.value.find((r) => r.day === 7)?.anime || [])
  if (tab.value === 'ova') return (rows.value.find((r) => r.day === 8)?.anime || [])
  return []
})

let sequence = 0
async function load(refresh = false) {
  const request = ++sequence
  if (!refresh) rows.value = []
  loading.value = true
  try {
    const d = await api.get(`/season?year=${year.value}&season=${encodeURIComponent(season.value)}${refresh ? '&refresh=1' : ''}`)
    if (request === sequence) rows.value = d.rows || []
  } catch (e) { if (request === sequence) ElMessage.error(e.message) } finally { if (request === sequence) loading.value = false }
}
async function loadSP() {
  spLoading.value = true
  try {
    const d = await api.get('/sp')
    spItems.value = (d.items || []).filter((x) => x.kind === 'sp' || /(^|[^a-z])sp([^a-z]|$)/i.test(x.raw_title))
  } catch (e) { ElMessage.error(e.message) } finally { spLoading.value = false }
}
function openAnime(an) {
  selectedId.value = an.id
  dialogVisible.value = true
}
function goSearch() {
  router.push({ path: '/search', query: { keyword: spKeyword.value || 'SP' } })
}
async function pushItem(row) {
  try {
    const res = await api.post('/push', { item_ids: [row.id] })
    const rec = res.records?.[0]
    if (rec?.status === 'sent') ElMessage.success('已推送')
    else if (rec?.status === 'duplicate') ElMessage.info('已推送过')
    else ElMessage.warning(rec?.reason || rec?.error || '推送失败')
    loadSP()
  } catch (e) { ElMessage.error(e.message) }
}
watch(tab, (v) => { if (v === 'sp') loadSP() })
onMounted(() => load(false))
</script>
