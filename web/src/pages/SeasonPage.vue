<template>
  <div>
    <div class="page-head">
      <div>
        <h2>{{ data.label || '新番周表' }}</h2>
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

    <div v-loading="loading">
      <div class="day-tabs">
        <button
          v-for="row in weekdayRows"
          :key="row.day"
          class="day-tab"
          :class="{ active: activeDay === row.day }"
          @click="activeDay = row.day"
        >
          {{ row.label }}
          <span class="count">{{ row.anime?.length || 0 }}</span>
        </button>
      </div>
      <div v-if="currentRow?.anime?.length" class="anime-grid">
        <AnimeCard v-for="an in currentRow.anime" :key="an.id" :anime="an" @open="openAnime" />
      </div>
      <div v-else class="panel empty-state">
        <el-icon class="icon"><Calendar /></el-icon>
        <div>{{ loading ? '正在获取周表…' : '这一天暂无番组' }}</div>
        <div class="small" style="margin-top:6px">Mikan 周表可能尚未更新该季度，可切换其它季节查看。</div>
      </div>
    </div>

    <AnimeDialog v-model="dialogVisible" :anime-id="selectedId" @subscribed="load()" />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'
import AnimeCard from '../components/AnimeCard.vue'
import AnimeDialog from '../components/AnimeDialog.vue'

const seasons = ['冬', '春', '夏', '秋']
// Use Beijing's calendar even if the browser is in a different time zone.
const now = new Date(Date.now() + 8 * 3600_000)
const currentSeason = ['冬', '春', '夏', '秋'][Math.floor(now.getUTCMonth() / 3)]
const years = Array.from({ length: 5 }, (_, i) => now.getUTCFullYear() - 2 + i)
const year = ref(now.getUTCFullYear())
const season = ref(currentSeason)
const data = ref({ rows: [] })
const loading = ref(false)
const activeDay = ref(now.getUTCDay())
const dialogVisible = ref(false)
const selectedId = ref(0)

const weekdayRows = computed(() => (data.value.rows || []).filter((r) => r.day <= 6))
const currentRow = computed(() => (data.value.rows || []).find((r) => r.day === activeDay.value))

let sequence = 0
async function load(refresh = false) {
  const request = ++sequence
  if (!refresh) data.value = { rows: [] }
  loading.value = true
  try {
    const result = await api.get(`/season?year=${year.value}&season=${encodeURIComponent(season.value)}${refresh ? '&refresh=1' : ''}`)
    if (request !== sequence) return
    data.value = result
    if (!weekdayRows.value.some((r) => r.day === activeDay.value)) activeDay.value = 0
  } catch (e) {
    if (request === sequence) ElMessage.error(e.message)
  } finally { if (request === sequence) loading.value = false }
}
function openAnime(an) {
  selectedId.value = an.id
  dialogVisible.value = true
}
onMounted(() => load(false))
</script>
