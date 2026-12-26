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
            <el-tag v-if="row.template?.trim()" size="small" type="info" style="margin-left:6px">独立模板</el-tag>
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
            <el-button size="small" link type="primary" :loading="testing === row.id" :disabled="testing !== 0 || templateSaving" @click="test(row)">测试</el-button>
            <el-button size="small" link @click="openEdit(row)">编辑</el-button>
            <el-button size="small" link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="还没有通知渠道" :image-size="70" />
    </div>

    <section class="panel panel-pad style-panel" aria-labelledby="style-heading">
      <div class="row-gap">
        <strong id="style-heading">通知风格</strong>
        <span v-if="styleDirty" class="small muted">尚未保存</span>
        <div class="spacer" />
        <el-button size="small" type="primary" :disabled="!styleDirty" :loading="templateSaving" @click="saveTemplate">保存风格</el-button>
      </div>
      <div class="style-layout">
        <div>
          <div class="style-options" role="group" aria-label="选择默认通知风格">
            <button v-for="style in styles" :key="style.id" type="button" class="style-option"
              :aria-pressed="notifyStyle === style.id" :disabled="!templateReady || templateSaving" @click="notifyStyle = style.id">
              <span class="style-name"><span aria-hidden="true">{{ style.icon }}</span>{{ style.name }}</span>
              <span class="style-caption">{{ style.caption }}</span>
            </button>
          </div>
          <div v-if="notifyStyle === 'template'" class="template-editor">
            <el-input v-model="notifyTemplate" :disabled="!templateReady || templateSaving" type="textarea"
              :rows="4" aria-label="全局通知模板" placeholder="留空使用经典模板" />
            <div class="small muted">可用变量 ${emoji} ${action} ${title} ${episodeFormat} ${subgroup} ${text}</div>
          </div>
          <p class="small muted style-note">默认通知仅显示问候语和状态。渠道独立模板优先。切换风格会保留已保存的自定义模板。</p>
        </div>
        <div class="preview-panel">
          <div class="row-gap">
            <strong class="preview-label">预览</strong>
            <el-select v-model="previewEvent" size="small" aria-label="预览通知事件" :disabled="!templateReady" style="width:128px">
              <el-option v-for="(label, key) in eventLabel" :key="key" :label="label" :value="key" />
            </el-select>
            <div class="spacer" />
            <el-button v-if="examples.length > 1" link type="primary" size="small" @click="exampleIndex = (exampleIndex + 1) % examples.length">
              <el-icon><Refresh /></el-icon>换一句
            </el-button>
          </div>
          <div class="preview-message" aria-live="polite">{{ previewError || examples[exampleIndex] || (templateReady ? '正在预览…' : '等待加载通知设置') }}</div>
          <div class="small muted">仅展示示例，不会发送消息。</div>
        </div>
      </div>
    </section>
    <div class="panel panel-pad" style="margin-top:16px">
      <div class="row-gap" style="margin-bottom:8px">
        <strong>发送记录</strong>
        <div class="spacer" />
        <el-button size="small" @click="loadLogs">刷新记录</el-button>
      </div>
      <el-table :data="logs" size="small" max-height="300">
        <el-table-column label="时间" width="150"><template #default="{ row }">{{ formatTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="渠道" min-width="110"><template #default="{ row }">{{ items.find(n => n.id === row.notification_id)?.name || '#' + row.notification_id }}</template></el-table-column>
        <el-table-column label="事件" width="120"><template #default="{ row }">{{ row.event === 'test' ? '测试发送' : eventLabel[row.event] || row.event }}</template></el-table-column>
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
          <el-form-item label="Chat ID">
            <el-input v-model="form.config.chat_id" placeholder="123456789 或 @channel" />
            <div class="small muted">私聊填用户 ID；群组填负数 ID；频道填 @channelusername</div>
          </el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'email'">
          <el-form-item label="SMTP 主机"><el-input v-model="form.config.host" placeholder="smtp.example.com" /></el-form-item>
          <el-form-item label="端口"><el-input-number v-model="form.config.port" :min="1" :max="65535" controls-position="right" /></el-form-item>
          <el-form-item label="用户名"><el-input v-model="form.config.username" /></el-form-item>
          <el-form-item label="密码">
            <el-input v-model="form.config.password" type="password" show-password />
            <div class="small muted">部分邮箱需要填写授权码，而不是登录密码</div>
          </el-form-item>
          <el-form-item label="发件人">
            <el-input v-model="form.config.from" placeholder="Anime RSS <bot@example.com>" />
            <div class="small muted">支持显示名；SMTP 信封会自动使用纯地址</div>
          </el-form-item>
          <el-form-item label="收件人">
            <el-input v-model="form.config.to" placeholder="me@example.com, other@example.com" />
            <div class="small muted">多个收件人用英文或中文逗号分隔</div>
          </el-form-item>
          <el-form-item label="TLS">
            <el-select v-model="form.config.tls" style="width:160px">
              <el-option label="STARTTLS" value="starttls" />
              <el-option label="SSL" value="ssl" />
              <el-option label="无" value="none" />
            </el-select>
            <el-checkbox v-model="form.config.insecure" style="margin-left:10px">跳过证书校验</el-checkbox>
            <div class="small muted">SSL 常用 465，STARTTLS 常用 587</div>
          </el-form-item>
        </template>
        <template v-else-if="form.channel === 'serverchan' || form.channel === 'serverchan3'">
          <el-form-item label="API 地址">
            <el-input v-model="form.config.endpoint" type="password" show-password placeholder="留空自动生成，也可粘贴 SendKey 页面的完整地址" />
          </el-form-item>
          <el-form-item v-if="form.channel === 'serverchan3'" label="UID">
            <el-input v-model="form.config.uid" placeholder="留空则从 sctp 开头的 SendKey 自动提取" />
          </el-form-item>
          <el-form-item label="SendKey">
            <el-input v-model="form.config.sendkey" type="password" show-password />
            <div class="small muted">Server酱 Turbo 以 SCT 开头；Server酱³ 以 sctp 开头</div>
          </el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'bark'">
          <el-form-item label="服务器">
            <el-input v-model="form.config.server" placeholder="https://api.day.app" />
            <div class="small muted">只填服务器根地址，不要带 /push 或 Device Key</div>
          </el-form-item>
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
          <el-form-item label="请求头">
            <el-input v-model="form.config.headersText" type="textarea" :rows="2" placeholder='{"Authorization":"Bearer xxx"}' />
            <div class="small muted">Authorization、Token、Cookie 等敏感请求头会在列表中掩码显示</div>
          </el-form-item>
          <el-form-item label="正文模板">
            <div v-if="form.config.method === 'GET'" class="small muted">GET 将正文放在 text 查询参数中，内容可能进入服务器日志。</div>
            <div class="small muted">用 ${message} 插入带风格的完整通知，用 ${text} 插入原始详情。</div>
            <el-input v-model="form.config.body" type="textarea" :rows="3" placeholder="留空发送默认 JSON；可使用 ${title} ${text} 等变量" />
          </el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>
        <template v-else-if="form.channel === 'astrbot'">
          <el-form-item label="API 地址">
            <el-input v-model="form.config.url" placeholder="http://127.0.0.1:6185" />
            <div class="small muted">只填到端口即可，程序会自动补全 /api/v1/im/messages</div>
          </el-form-item>
          <el-form-item label="API Key">
            <el-input v-model="form.config.token" type="password" show-password placeholder="abk_..." />
            <div class="small muted">AstrBot WebUI → 设置 → OpenAPI 创建；发送需要 im 权限，获取 UMO 需要 data 权限</div>
          </el-form-item>
          <el-form-item label="UMO">
            <el-input v-model="form.config.umo" placeholder="aiocqhttp:FriendMessage:123456" />
            <div class="small muted">在目标会话发送 /sid 获取 UMO</div>
          </el-form-item>
          <el-form-item label="会话">
            <el-button size="small" :loading="astrbotUmoLoading" @click="loadAstrbotUmos">获取 UMO 列表</el-button>
            <el-button size="small" :loading="astrbotKeyChecking" @click="checkAstrbotKey">验证 API Key</el-button>
            <el-select v-if="astrbotUmos.length" v-model="form.config.umo" filterable style="width:100%;margin-top:8px" placeholder="选择 UMO">
              <el-option v-for="u in astrbotUmos" :key="u.umo" :label="u.display_name || u.umo" :value="u.umo">
                <span>{{ u.display_name || u.umo }}</span>
                <span class="small muted" style="margin-left:8px">{{ u.umo }}</span>
              </el-option>
            </el-select>
          </el-form-item>
          <el-form-item label="经代理"><el-switch v-model="form.config.proxy" /></el-form-item>
        </template>

        <el-form-item label="事件">
          <el-checkbox-group v-model="form.events">
            <el-checkbox v-for="(label, key) in eventLabel" :key="key" :label="key">{{ label }}</el-checkbox>
          </el-checkbox-group>
          <div class="small muted">不选表示接收全部事件</div>
        </el-form-item>
        <el-form-item label="消息模板">
          <el-input v-model="form.template" type="textarea" :rows="4" placeholder="留空跟随全局通知风格，填写后仅使用此模板。变量 ${emoji} ${action} ${title} ${episodeFormat} ${text}" />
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
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, formatTime } from '../api'

const channelLabel = {
  telegram: 'Telegram', email: '邮件 SMTP', serverchan: 'Server酱', serverchan3: 'ServerChan3',
  bark: 'Bark', webhook: 'Webhook', astrbot: 'AstrBot',
}
const eventLabel = {
  download_started: '开始下载', download_completed: '下载完成', missing: '缺集', error: '错误',
  finished: '本季完结', fish: '摸鱼检测', missed_week: '本周停更', hiatus: '疑似停更',
  downloader_error: '下载器异常', source_switched: '数据源切换',
}
const items = ref([])
const logs = ref([])
const loading = ref(false)
const saving = ref(false)
const notifyTemplate = ref('')
const templateReady = ref(false)
const templateSaving = ref(false)
const styles = [
  { id: 'cat', icon: '🐾', name: '番喵撒娇', caption: '主人，来追番喵～ · 随机' },
  { id: 'gentle', icon: '🌷', name: '温柔陪伴', caption: '轻声提醒，陪你追番 · 随机' },
  { id: 'brief', icon: '📋', name: '简洁播报', caption: '只显示状态、番名和集数' },
  { id: 'template', icon: '✏️', name: '经典 / 自定义', caption: '沿用原模板或自己编辑' },
]
const notifyStyle = ref('template')
const savedStyle = ref('template')
const savedTemplate = ref('')
const styleDirty = computed(() => templateReady.value && (notifyStyle.value !== savedStyle.value ||
  (notifyStyle.value === 'template' && notifyTemplate.value !== savedTemplate.value)))
const previewEvent = ref('download_completed')
const examples = ref([])
const exampleIndex = ref(0)
const previewError = ref('')

watch([templateReady, notifyStyle, previewEvent, notifyTemplate], ([ready, style, event, template], _, onCleanup) => {
  if (!ready) return
  examples.value = []
  exampleIndex.value = 0
  previewError.value = ''
  let active = true
  const timer = setTimeout(async () => {
    try {
      const res = await api.post('/notifications/preview', { style, event, template: style === 'template' ? template : '' })
      if (active) examples.value = res.messages
    } catch (e) {
      if (active) previewError.value = e.message
    }
  }, style === 'template' ? 250 : 0)
  onCleanup(() => { active = false; clearTimeout(timer) })
})

const testing = ref(0)
const astrbotUmos = ref([])
const astrbotUmoLoading = ref(false)
const astrbotKeyChecking = ref(false)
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
    if (!styleDirty.value && !templateSaving.value) {
      savedStyle.value = styles.some(s => s.id === res.style) ? res.style : 'template'
      savedTemplate.value = res.template || ''
      notifyStyle.value = savedStyle.value
      notifyTemplate.value = savedTemplate.value
      templateReady.value = true
    }
    loadLogs()
  } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
async function loadLogs() {
  try { logs.value = await api.get('/notifications/logs') } catch (e) { ElMessage.error(e.message) }
}
async function saveTemplate() {
  templateSaving.value = true
  try {
    const body = { style: notifyStyle.value }
    if (body.style === 'template') body.template = notifyTemplate.value
    await api.put('/notifications/template', body)
    savedStyle.value = body.style
    if (body.style === 'template') savedTemplate.value = body.template
    ElMessage.success('通知风格已保存')
  } catch (e) { ElMessage.error(e.message) } finally { templateSaving.value = false }
}
function openCreate() {
  editing.value = null
  astrbotUmos.value = []
  Object.assign(form, emptyForm())
  dialogVisible.value = true
}
function openEdit(row) {
  editing.value = row
  astrbotUmos.value = []
  const cfg = { ...(row.config || {}) }
  if (row.channel === 'astrbot' && !cfg.url) cfg.url = 'http://127.0.0.1:6185'
  if (cfg.headers && !cfg.headersText) cfg.headersText = typeof cfg.headers === 'string' ? cfg.headers : JSON.stringify(cfg.headers, null, 2)
  Object.assign(form, { ...emptyForm(), ...row, config: cfg, events: [...(row.events || [])] })
  dialogVisible.value = true
}
function onChannelChange(channel) {
  astrbotUmos.value = []
  if (channel === 'astrbot') {
    form.config = { proxy: false, url: 'http://127.0.0.1:6185', token: '', umo: '' }
  } else {
    form.config = { proxy: false, port: 587, tls: 'starttls', method: 'POST', server: 'https://api.day.app', headersText: '' }
  }
}

async function checkAstrbotKey() {
  if (!form.config.url) {
    ElMessage.warning('请先填写 API 地址')
    return
  }
  if (!form.config.token && !editing.value) {
    ElMessage.warning('请先填写 API Key')
    return
  }
  astrbotKeyChecking.value = true
  try {
    const body = { url: form.config.url, token: form.config.token || '', proxy: !!form.config.proxy }
    if (editing.value) body.id = editing.value.id
    const res = await api.post('/notifications/astrbot/check', body)
    const bots = res.bot_ids || []
    ElMessage.success(bots.length ? `API Key 有效，机器人：${bots.join(', ')}` : 'API Key 有效')
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    astrbotKeyChecking.value = false
  }
}

async function loadAstrbotUmos() {
  if (!form.config.url) {
    ElMessage.warning('请先填写 API 地址')
    return
  }
  if (!form.config.token && !editing.value) {
    ElMessage.warning('请先填写 API Key')
    return
  }
  astrbotUmoLoading.value = true
  try {
    const body = { url: form.config.url, token: form.config.token || '', proxy: !!form.config.proxy }
    if (editing.value) body.id = editing.value.id
    const res = await api.post('/notifications/astrbot/umos', body)
    astrbotUmos.value = res.umos || []
    if (!astrbotUmos.value.length) {
      ElMessage.warning('没有获取到已知会话，请在目标会话发送 /sid 后重试，或手动填写 UMO')
    } else {
      ElMessage.success(`已获取 ${astrbotUmos.value.length} 个会话`)
    }
  } catch (e) {
    ElMessage.error(e.message)
  } finally {
    astrbotUmoLoading.value = false
  }
}
async function save() {
  saving.value = true
  try {
    const cfg = { ...form.config }
    if (form.channel === 'webhook') {
      try {
        cfg.headers = JSON.parse(cfg.headersText?.trim() || '{}')
        if (!cfg.headers || typeof cfg.headers !== 'object' || Array.isArray(cfg.headers) ||
            Object.values(cfg.headers).some(value => typeof value !== 'string')) throw new Error()
      } catch {
        ElMessage.warning('请求头应为 JSON 对象，字段值请使用字符串')
        return
      }
    }
    if (form.channel === 'astrbot') {
      delete cfg.session_id
      delete cfg.target
      delete cfg.body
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
  if (styleDirty.value && !row.template?.trim()) {
    ElMessage.info('请先保存通知风格，再发送测试消息')
    return
  }
  testing.value = row.id
  try {
    await api.post(`/notifications/${row.id}/test`, {})
    ElMessage.success('测试消息已发送')
  } catch (e) { ElMessage.error(e.message) } finally { testing.value = 0; loadLogs() }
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
onMounted(load)
</script>

<style scoped>
.style-panel { margin-top: 16px; }
.style-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.08fr); gap: 20px; margin-top: 16px; }
.style-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.style-option {
  text-align: left; padding: 13px; color: var(--ink); font: inherit; cursor: pointer;
  border: 1px solid var(--line); background: var(--card); border-radius: 12px;
}
.style-option:hover, .style-option:focus-visible { border-color: var(--brand); }
.style-option[aria-pressed="true"] { background: var(--brand-soft); border-color: var(--brand); box-shadow: inset 0 0 0 1px var(--brand); }
.style-name { display: flex; gap: 6px; align-items: center; font-weight: 600; font-size: 14px; }
.style-caption { display: block; margin-top: 6px; color: var(--ink-2); line-height: 1.5; font-size: 12px; }
.style-note, .template-editor { margin: 12px 0 0; line-height: 1.7; overflow-wrap: anywhere; }
.preview-panel { background: var(--card-soft); border: 1px solid var(--line); border-radius: 14px; padding: 14px; min-width: 0; }
.preview-label { font-size: 13px; }
.preview-message {
  margin: 14px 0 10px; padding: 14px; background: var(--card); color: var(--ink);
  border: 1px solid var(--line); border-radius: 4px 14px 14px; line-height: 1.7;
  white-space: pre-wrap; overflow-wrap: anywhere; max-height: 280px; overflow-y: auto; font-size: 14px;
}
@media (max-width: 1100px) { .style-layout { grid-template-columns: minmax(0, 1fr); gap: 14px; } }
@media (max-width: 480px) { .style-option { padding: 10px; } .preview-panel { padding: 10px; } }
</style>
