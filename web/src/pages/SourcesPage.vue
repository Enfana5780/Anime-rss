<template>
  <div>
    <div class="tab-toolbar">
      <el-button :loading="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
      <el-button type="primary" :loading="saving" @click="tab === 'metadata' ? saveMetadata() : saveAll()">保存修改</el-button>
    </div>

    <el-tabs v-model="tab">
      <el-tab-pane label="订阅源" name="sources">
        <div class="panel panel-pad">
          <el-table :data="sources" v-loading="loading" row-key="id">
            <el-table-column label="启用" width="56">
              <template #default="{ row }"><el-switch v-model="row.enabled" /></template>
            </el-table-column>
            <el-table-column prop="name" label="名称" width="120">
              <template #default="{ row }">
                <div>{{ row.name }}</div>
                <el-tag v-if="row.is_default" size="small" type="success">默认</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="基础网址" min-width="250">
              <template #default="{ row }"><el-input v-model="row.base_url" size="small" /></template>
            </el-table-column>
            <el-table-column label="代理" width="84">
              <template #default="{ row }">
                <el-select v-model="row.proxy_mode" size="small">
                  <el-option label="直连" value="direct" />
                  <el-option label="代理" value="proxy" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="间隔(分)" width="86">
              <template #default="{ row }"><el-input-number v-model="row.interval_min" :min="1" size="small" controls-position="right" style="width:78px" /></template>
            </el-table-column>
            <el-table-column label="健康" width="74">
              <template #default="{ row }">
                <span :class="['status-dot', `dot-${row.health || 'unknown'}`]" />{{ healthText[row.health] || '未知' }}
              </template>
            </el-table-column>
            <el-table-column label="操作" width="112" fixed="right">
              <template #default="{ row }">
                <el-button size="small" link type="primary" :loading="testing === row.id" @click="test(row)">测试</el-button>
                <el-button size="small" link @click="editMirrors(row)">备用</el-button>
              </template>
            </el-table-column>
          </el-table>
          <div class="small muted" style="margin-top:10px">Nyaa 与 TMDB 通常需要代理；代理未运行时可在订阅源中切换为直连。</div>
        </div>
      </el-tab-pane>

      <el-tab-pane label="搜索源" name="search">
        <div class="panel panel-pad">
          <el-table :data="searchSources" row-key="id">
            <el-table-column label="启用" width="56">
              <template #default="{ row }"><el-switch v-model="row.enabled" /></template>
            </el-table-column>
            <el-table-column prop="name" label="名称" width="160" />
            <el-table-column label="检索模板" min-width="420">
              <template #default="{ row }">
                <el-input v-model="row.url_template" size="small" :placeholder="row.id === 'bangumi_moe' ? 'JSON 接口，无需模板' : '必须包含 %s'" />
              </template>
            </el-table-column>
            <el-table-column label="排序" width="100">
              <template #default="{ row }"><el-input-number v-model="row.sort" :min="0" size="small" controls-position="right" style="width:78px" /></template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <el-tab-pane label="信息源" name="metadata">
        <div class="panel panel-pad" style="max-width:760px">
          <el-form label-width="120px">
            <el-form-item label="蜜柑 API v1">
              <el-switch v-model="metadata.mikan.api_v1" />
              <div class="small muted" style="width:100%">优先通过公共接口获取周表、详情、资源和搜索结果。接口不可用时自动使用网页和 RSS。关闭后沿用旧版方式。</div>
            </el-form-item>
            <el-form-item label="Bangumi API">
              <el-input v-model="metadata.bangumi.base_url" />
            </el-form-item>
            <el-form-item label="Bangumi 连接">
              <el-select v-model="metadata.bangumi.proxy_mode">
                <el-option label="自动" value="auto" />
                <el-option label="不使用内置代理" value="direct" />
                <el-option label="仅使用内置代理" value="proxy" />
              </el-select>
              <div class="small muted" style="margin-top:4px">内置代理{{ metadata.bangumi.proxy_available ? '已启动' : '未启动' }}。自动模式访问官方站点时优先使用运行中的内置代理，连接失败后尝试直连。</div>
            </el-form-item>
            <el-form-item label="蜜柑复核">
              <el-switch v-model="metadata.mikan.archive_fallback" />
              <div class="small muted" style="width:100%">允许用蜜柑官方站点的实时总集数复核完结。启用 API v1 后优先查蜜柑，集数不明时查 Bangumi。关闭此项后由 Bangumi 确认。</div>
            </el-form-item>
            <el-form-item label="User-Agent">
              <el-input v-model="metadata.bangumi.user_agent" />
              <div class="small muted" style="margin-top:4px">Bangumi 要求自定义 User-Agent，并按 2 秒间隔缓存请求。</div>
            </el-form-item>
            <el-form-item label="字段优先级">
              <el-input v-model="metadata.priority" placeholder="bangumi,title_cn,total_episodes,air_date,cover" />
            </el-form-item>
            <el-form-item label="TMDB">
              <el-alert type="info" :closable="false" show-icon :title="metadata.tmdb?.notice || 'TMDB 支持暂未启用'" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :loading="saving" @click="saveMetadata()">保存信息源</el-button>
              <el-button :loading="saving" @click="saveMetadata(true)">保存并测试 Bangumi</el-button>
            </el-form-item>
          </el-form>
        </div>
      </el-tab-pane>
    </el-tabs>
    <el-dialog v-model="mirrorVisible" title="备用网址" width="560px">
      <p class="small muted">每行一个 http/https 地址；主地址连续失败 3 次且开启“备用网址切换”时使用。</p>
      <el-input v-model="mirrorText" type="textarea" :rows="5" placeholder="https://mirror1.example.com&#10;https://mirror2.example.com" />
      <template #footer>
        <el-button @click="mirrorVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveMirrors">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'

const tab = ref('sources')
const loading = ref(false)
const saving = ref(false)
const testing = ref('')
const sources = ref([])
const searchSources = ref([])
const metadata = reactive({ bangumi: { base_url: '', user_agent: '', proxy_mode: 'auto' }, mikan: { api_v1: true, archive_fallback: true }, tmdb: {}, priority: '' })
const healthText = { ok: '正常', degraded: '降级', unknown: '未知' }
const mirrorVisible = ref(false)
const mirrorText = ref('')
const mirrorRow = ref(null)

async function load() {
  loading.value = true
  try {
    const data = await api.get('/sources')
    sources.value = data.sources || []
    searchSources.value = data.search_sources || []
    const meta = await api.get('/metadata-sources')
    metadata.bangumi = meta.bangumi || metadata.bangumi
    metadata.mikan = meta.mikan || metadata.mikan
    metadata.tmdb = meta.tmdb || {}
    metadata.priority = meta.priority || ''
  } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
async function saveAll() {
  saving.value = true
  try {
    await api.put('/sources', { sources: sources.value })
    await api.put('/search-sources', searchSources.value)
    ElMessage.success('数据源已保存')
    load()
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function saveMetadata(test = false) {
  saving.value = true
  try {
    await api.put('/metadata-sources', metadata)
    if (test) {
      const result = await api.post('/metadata-sources/bangumi/test', {})
      ElMessage({ type: result.ok ? 'success' : 'warning', message: '已保存。' + result.message })
    } else ElMessage.success('信息源已保存')
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
function editMirrors(row) {
  mirrorRow.value = row
  mirrorText.value = (row.mirrors || []).join('\n')
  mirrorVisible.value = true
}
async function saveMirrors() {
  if (!mirrorRow.value) return
  const mirrors = mirrorText.value.split('\n').map((x) => x.trim()).filter((x) => x.startsWith('http://') || x.startsWith('https://'))
  mirrorRow.value.mirrors = mirrors
  saving.value = true
  try {
    await api.put('/sources', { sources: sources.value })
    ElMessage.success('备用网址已保存')
    mirrorVisible.value = false
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function test(row) {
  testing.value = row.id
  try {
    const res = await api.post(`/sources/${row.id}/test`, {})
    ElMessage.success(`${row.name} 连接成功（${res.latency_ms} ms）`)
    load()
  } catch (e) { ElMessage.error(e.message) } finally { testing.value = '' }
}
onMounted(load)
</script>
