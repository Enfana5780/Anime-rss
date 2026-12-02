<template>
  <div>
    <div class="tab-toolbar">
      <el-button :loading="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
      <el-button type="primary" @click="openCreate"><el-icon><Plus /></el-icon>添加渠道</el-button>
    </div>

    <div class="panel panel-pad">
      <el-table v-if="loading || items.length" :data="items" v-loading="loading" :empty-text="loading ? '正在加载…' : '还没有通知渠道'" row-key="id">
        <el-table-column prop="name" label="名称" min-width="140">
          <template #default="{ row }">
            <strong>{{ row.name }}</strong>
            <div class="small muted">{{ channelLabel[row.channel] || row.channel }}</div>
          </template>
        </el-table-column>
        <el-table-column label="事件" min-width="240">
          <template #default="{ row }">
            <el-tag v-for="e in row.events" :key="e" size="small" style="margin:2px">{{ eventLabel[e] || e }}</el-tag>
            <span v-if="!row.events?.length" class="small muted">全部事件</span>
          </template>
        </el-table-column>
        <el-table-column label="启用" width="64">
          <template #default="{ row }"><el-switch :model-value="row.enabled" @change="(v) => toggle(row, v)" /></template>
        </el-table-column>
        <el-table-column prop="sort" label="排序" width="64" />
        <el-table-column label="操作" width="200">
          <template #default="{ row }">
            <el-button size="small" link type="primary" :loading="testing === row.id" @click="test(row)">测试</el-button>
            <el-button size="small" link @click="openEdit(row)">编辑</el-button>
            <el-button size="small" link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="还没有通知渠道" :image-size="70" />
    </div>

    <div class="panel panel-pad" style="margin-top:16px">
      <div class="row-gap" style="margin-bottom:10px">
        <strong>通知默认模板</strong>
        <div class="spacer" />
        <el-button size="small" type="primary" :loading="templateSaving" @click="saveTemplate">保存模板</el-button>
      </div>
      <el-input
        v-model="notifyTemplate"
        type="textarea"
        :rows="5"
        placeholder="[${emoji}] ${action}
${title} 第 ${episodeFormat} 集
${subgroup}
${text}"
      />
    </div>

    <div class="panel panel-pad" style="margin-top:16px">
      <div class="row-gap" style="margin-bottom:8px">
        <strong>发送记录</strong>
        <div class="spacer" />
        <el-button size="small" @click="loadLogs">刷新记录</el-button>
      </div>
      <el-table :data="logs" size="small" max-height="300">
        <el-table-column label="时间" width="150"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
        <el-table-column prop="event" label="事件" width="120" />
        <el-table-column prop="title" label="内容" min-width="240" />
        <el-table-column label="结果" width="80">
          <template #default="{ row }"><el-tag size="small" :type="row.success ? 'success' : 'danger'">{{ row.success ? '成功' : '失败' }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="error" label="错误" min-width="200" show-overflow-tooltip />
      </el-table>
    </div>

    <el-dialog v-model="dialogVisible" :title="editing ? '编辑通知渠道' : '添加通知渠道'" width="640px">
      <el-form label-width="110px">
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="例如：Telegram 主通知" /></el-form-item>
        <el-form-item label="渠道">
          <el-select v-model="form.channel" style="width:100%" @change="onChannelChange">
            <el-option v-for="(label, key) in channelLabel" :key="key" :label="label" :value="key" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
        <el-form-item label="排序"><el-input-number v-model="form.sort" :min="0" controls-position="right" /></el-form-item>
        <el-form-item label="重试次数"><el-input-number v-model="form.retry" :min="1" :max="10" controls-position="right" /></el-form-item>

        <template v-if="form.channel === 'telegram'">
          <el-form-item label="Bot Token"><el-input v-model="form.config.bot_token" type="password" show-password /></el-form-item>
          <el-form-item label="Chat ID"><el-input v-model="form.config.chat_id" /></el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'email'">
          <el-form-item label="SMTP 主机"><el-input v-model="form.config.host" placeholder="smtp.example.com" /></el-form-item>
          <el-form-item label="端口"><el-input-number v-model="form.config.port" :min="1" :max="65535" controls-position="right" /></el-form-item>
          <el-form-item label="用户名"><el-input v-model="form.config.username" /></el-form-item>
          <el-form-item label="密码"><el-input v-model="form.config.password" type="password" show-password /></el-form-item>
          <el-form-item label="发件人"><el-input v-model="form.config.from" placeholder="Anime RSS <bot@example.com>" /></el-form-item>
          <el-form-item label="收件人"><el-input v-model="form.config.to" placeholder="me@example.com, other@example.com" /></el-form-item>
          <el-form-item label="TLS">
            <el-select v-model="form.config.tls" style="width:160px">
              <el-option label="STARTTLS" value="starttls" />
              <el-option label="SSL" value="ssl" />
              <el-option label="无" value="none" />
            </el-select>
            <el-checkbox v-model="form.config.insecure" style="margin-left:10px">跳过证书校验</el-checkbox>
          </el-form-item>
        </template>
        <template v-else-if="form.channel === 'serverchan' || form.channel === 'serverchan3'">
          <el-form-item v-if="form.channel === 'serverchan3'" label="UID"><el-input v-model="form.config.uid" /></el-form-item>
          <el-form-item label="SendKey"><el-input v-model="form.config.sendkey" type="password" show-password /></el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'bark'">
          <el-form-item label="服务器"><el-input v-model="form.config.server" placeholder="https://api.day.app" /></el-form-item>
          <el-form-item label="Device Key"><el-input v-model="form.config.device_key" type="password" show-password /></el-form-item>
          <el-form-item label="分组"><el-input v-model="form.config.group" /></el-form-item>
          <el-form-item label="铃声"><el-input v-model="form.config.sound" /></el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'webhook'">
          <el-form-item label="地址"><el-input v-model="form.config.url" placeholder="https://example.com/hook" /></el-form-item>
          <el-form-item label="方法">
            <el-select v-model="form.config.method" style="width:120px">
              <el-option label="POST" value="POST" /><el-option label="PUT" value="PUT" /><el-option label="GET" value="GET" />
            </el-select>
          </el-form-item>
          <el-form-item label="请求头"><el-input v-model="form.config.headersText" type="textarea" :rows="2" placeholder='{"Authorization":"Bearer xxx"}' /></el-form-item>
          <el-form-item label="正文模板">
            <el-input v-model="form.config.body" type="textarea" :rows="3" placeholder="留空发送默认 JSON；可使用 ${title} ${text} 等变量" />
          </el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'astrbot'">
          <el-form-item label="API 地址"><el-input v-model="form.config.url" placeholder="http://127.0.0.1:6185/api/..." /></el-form-item>
          <el-form-item label="Token"><el-input v-model="form.config.token" type="password" show-password /></el-form-item>
          <el-form-item label="Session ID"><el-input v-model="form.config.session_id" /></el-form-item>
          <el-form-item label="Target"><el-input v-model="form.config.target" /></el-form-item>
          <el-form-item label="正文模板"><el-input v-model="form.config.body" type="textarea" :rows="2" placeholder="留空发送默认 JSON" /></el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>

        <el-form-item label="事件">
          <el-checkbox-group v-model="form.events">
            <el-checkbox v-for="(label, key) in eventLabel" :key="key" :label="key">{{ label }}</el-checkbox>
          </el-checkbox-group>
          <div class="small muted">不选表示接收全部事件</div>
        </el-form-item>
        <el-form-item label="消息模板">
          <el-input v-model="form.template" type="textarea" :rows="4" placeholder="留空使用全局模板；变量 ${emoji} ${action} ${title} ${episodeFormat} ${text}" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, formatTime } from '../api'

const channelLabel = {
  telegram: 'Telegram', email: '邮件 SMTP', serverchan: 'Server酱', serverchan3: 'ServerChan3',
  bark: 'Bark', webhook: 'Webhook', astrbot: 'AstrBot',
}
const eventLabel = {
  download_started: '开始下载', download_completed: '下载完成', missing: '缺集', error: '错误',
  finished: '订阅完结', fish: '摸鱼检测', missed_week: '本周停更', hiatus: '疑似停更',
  downloader_error: '下载器异常', source_switched: '数据源切换',
}
const items = ref([])
const logs = ref([])
const loading = ref(false)
const saving = ref(false)
const notifyTemplate = ref('')
const templateSaving = ref(false)
const testing = ref(0)
const dialogVisible = ref(false)
const editing = ref(null)
const form = reactive(emptyForm())

function emptyForm() {
  return {
    name: '', channel: 'telegram', enabled: true, sort: 0, retry: 3, events: [], template: '',
    config: { proxy: false, port: 587, tls: 'starttls', method: 'POST', server: 'https://api.day.app', headersText: '' },
  }
}
async function load() {
  loading.value = true
  try {
    const res = await api.get('/notifications')
    items.value = res.items || []
    loadLogs()
  } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
async function loadLogs() {
  try { logs.value = await api.get('/notifications/logs') } catch { logs.value = [] }
}
async function loadTemplate() {
  try {
    const res = await api.get('/settings')
    notifyTemplate.value = res.settings?.notify_template || ''
  } catch (e) { ElMessage.error(e.message) }
}
async function saveTemplate() {
  templateSaving.value = true
  try {
    await api.put('/notifications/template', { template: notifyTemplate.value })
    ElMessage.success('模板已保存')
  } catch (e) { ElMessage.error(e.message) } finally { templateSaving.value = false }
}
function openCreate() {
  editing.value = null
  Object.assign(form, emptyForm())
  dialogVisible.value = true
}
function openEdit(row) {
  editing.value = row
  const cfg = { ...(row.config || {}) }
  if (cfg.headers && !cfg.headersText) cfg.headersText = typeof cfg.headers === 'string' ? cfg.headers : JSON.stringify(cfg.headers, null, 2)
  Object.assign(form, { ...emptyForm(), ...row, config: cfg, events: [...(row.events || [])] })
  dialogVisible.value = true
}
function onChannelChange() {
  form.config = { proxy: false, port: 587, tls: 'starttls', method: 'POST', server: 'https://api.day.app', headersText: '' }
}
async function save() {
  saving.value = true
  try {
    const cfg = { ...form.config }
    if (form.channel === 'webhook' && cfg.headersText) {
      try { cfg.headers = JSON.parse(cfg.headersText) } catch { delete cfg.headers }
    }
    delete cfg.headersText
    const body = { name: form.name, channel: form.channel, config: cfg, events: form.events, enabled: form.enabled, sort: form.sort, retry: form.retry, template: form.template }
    if (editing.value) await api.put(`/notifications/${editing.value.id}`, body)
    else await api.post('/notifications', body)
    ElMessage.success('已保存')
    dialogVisible.value = false
    load()
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function test(row) {
  testing.value = row.id
  try {
    await api.post(`/notifications/${row.id}/test`, {})
    ElMessage.success('测试消息已发送')
    loadLogs()
  } catch (e) { ElMessage.error(e.message) } finally { testing.value = 0 }
}
async function toggle(row, enabled) {
  try { await api.put(`/notifications/${row.id}`, { ...row, enabled }); row.enabled = enabled } catch (e) { ElMessage.error(e.message) }
}
async function remove(row) {
  try {
    await ElMessageBox.confirm('删除通知渠道后不会再发送对应事件。', '删除通知渠道', { type: 'warning' })
    await api.del(`/notifications/${row.id}`)
    ElMessage.success('已删除')
    load()
  } catch (e) { if (e !== 'cancel') ElMessage.error(e.message || '已取消') }
}
onMounted(() => { load(); loadTemplate() })
</script>
