<template>
  <div>
    <div class="tab-toolbar">
      <el-button :loading="loading" @click="loadAll"><el-icon><Refresh /></el-icon>刷新</el-button>
    </div>

    <el-alert
      v-if="status && !status.binary_found"
      type="warning" :closable="false" show-icon style="margin-bottom:16px"
      title="未检测到 mihomo 内核"
      description="请将 mihomo 可执行文件放入 app/bin/ 后重启应用。构建脚本可自动下载并校验。"
    />

    <div class="panel panel-pad" style="margin-bottom:16px">
      <div class="row-gap" style="margin-bottom:12px">
        <strong>订阅链接</strong>
        <el-tag v-if="sub.configured" type="success" size="small">已配置</el-tag>
        <el-tag v-else type="info" size="small">未配置</el-tag>
        <div class="spacer" />
        <span class="small muted">只接受 https:// 地址；保存后会立即校验 YAML。</span>
      </div>
      <div class="row-gap">
        <el-input v-model="url" style="max-width:620px" :placeholder="sub.url_masked || 'https://example.com/subscribe'" clearable />
        <el-button type="primary" :loading="saving" @click="saveSubscription">保存并校验</el-button>
      </div>
    </div>

    <div class="proxy-grid">
      <div class="panel panel-pad">
        <div class="row-gap" style="margin-bottom:14px">
          <strong>运行状态</strong>
          <el-tag :type="status?.running ? (status?.starting ? 'warning' : 'success') : 'info'" size="small">{{ status?.running ? (status?.starting ? '启动中' : '运行中') : '已停止' }}</el-tag>
          <div class="spacer" />
          <el-button size="small" type="success" :disabled="status?.running" :loading="acting" @click="act('start')">启动</el-button>
          <el-button size="small" type="warning" :disabled="!status?.running" :loading="acting" @click="act('stop')">停止</el-button>
          <el-button size="small" :loading="acting" @click="act('restart')">重启</el-button>
        </div>
        <div class="kv"><span>版本</span><b>{{ status?.version || (status?.starting ? '启动中…' : '—') }}</b></div>
        <div class="kv"><span>混合端口</span><b>{{ status?.port || '—' }}</b></div>
        <div class="kv"><span>控制端口</span><b>{{ status?.controller_port || '—' }}</b></div>
        <div class="kv"><span>启动时间</span><b>{{ formatTime(status?.started_at) }}</b></div>
        <div v-if="status?.error" class="small" style="color:#e6a23c;margin-top:8px">{{ status.error }}</div>
      </div>

      <div class="panel panel-pad">
        <div class="row-gap" style="margin-bottom:12px">
          <strong>节点分组</strong>
          <div class="spacer" />
          <el-button size="small" :disabled="!status?.running" @click="loadNodes">刷新节点</el-button>
        </div>
        <div v-if="nodes.length" class="node-list">
          <div v-for="g in nodes" :key="g.name" class="node-row">
            <div style="min-width:0;flex:1">
              <div class="row-gap"><b>{{ g.name }}</b><el-tag size="small" effect="plain">{{ g.type }}</el-tag></div>
              <div class="small muted">当前：{{ g.now || '未选择' }}</div>
            </div>
            <el-select v-model="g.now" size="small" style="width:190px" @change="(v) => selectNode(g, v)">
              <el-option v-for="n in g.all || []" :key="n" :label="n" :value="n" />
            </el-select>
            <el-button size="small" :loading="delayLoading === g.name" @click="delay(g)">测当前节点</el-button>
            <span v-if="delays[g.name]" class="small" style="color:var(--brand)">{{ delays[g.name] }} ms</span>
          </div>
        </div>
        <el-empty v-else description="启动代理后可查看节点" :image-size="60" />
      </div>
    </div>

    <div class="panel panel-pad" style="margin-top:16px">
      <el-collapse>
        <el-collapse-item title="内核日志（尾部 200 行）" name="logs">
          <pre class="log-box">{{ logs.join('\n') || '暂无日志' }}</pre>
        </el-collapse-item>
      </el-collapse>
    </div>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, formatTime } from '../api'

const status = ref(null)
const sub = ref({})
const nodes = ref([])
const logs = ref([])
const url = ref('')
const loading = ref(false)
const saving = ref(false)
const acting = ref(false)
const delayLoading = ref('')
const delays = ref({})
let timer

async function loadAll() {
  loading.value = true
  try {
    const [st, sb] = await Promise.all([api.get('/proxy/status'), api.get('/proxy/subscription')])
    status.value = st
    sub.value = sb
    if (st.running) { await loadNodes(); await loadLogs() }
  } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
async function saveSubscription() {
  if (!url.value.trim()) { ElMessage.warning('请填写 https 订阅链接'); return }
  saving.value = true
  try {
    const res = await api.put('/proxy/subscription', { url: url.value.trim() })
    if (res.warning) ElMessage.warning(res.warning)
    else ElMessage.success('订阅已保存并校验通过')
    url.value = ''
    loadAll()
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function act(action) {
  acting.value = true
  try {
    await api.post(`/proxy/${action}`, {})
    ElMessage.success(action === 'start' ? '已启动' : action === 'stop' ? '已停止' : '已重启')
    await loadAll()
  } catch (e) { ElMessage.error(e.message) } finally { acting.value = false }
}
async function loadNodes() {
  try { nodes.value = await api.get('/proxy/nodes') } catch (e) { nodes.value = []; ElMessage.error(e.message) }
}
async function loadLogs() {
  try { logs.value = (await api.get('/proxy/logs?tail=200')).lines || [] } catch { logs.value = [] }
}
async function selectNode(group, node) {
  try {
    await api.put('/proxy/select', { group: group.name, node })
    ElMessage.success(`已切换到 ${node}`)
  } catch (e) { ElMessage.error(e.message); loadNodes() }
}
async function delay(group) {
  delayLoading.value = group.name
  try {
    // mihomo's /proxies/{name}/delay works for a group but returns 404 for
    // provider nodes. Test the group's current node through the group endpoint.
    const res = await api.get(`/proxy/delay?name=${encodeURIComponent(group.name)}`)
    delays.value[group.name] = res.delay
    if (!res.delay) ElMessage.warning('延迟测试失败')
  } catch (e) { ElMessage.error(e.message) } finally { delayLoading.value = '' }
}
onMounted(() => {
  loadAll()
  timer = setInterval(loadAll, 15000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.proxy-grid { display: grid; grid-template-columns: 1fr 1.35fr; gap: 16px; }
.kv { display: flex; justify-content: space-between; font-size: 13px; padding: 7px 0; border-bottom: 1px dashed var(--line); }
.kv span { color: var(--muted); }
.node-list { display: flex; flex-direction: column; gap: 10px; }
.node-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; border: 1px solid var(--line); border-radius: 12px; padding: 10px 12px; }
.log-box { background: #0f1423; color: #c9d2ff; padding: 14px; border-radius: 12px; max-height: 320px; overflow: auto; font-size: 12px; line-height: 1.6; white-space: pre-wrap; }
@media (max-width: 900px) { .proxy-grid { grid-template-columns: 1fr; } }
</style>
