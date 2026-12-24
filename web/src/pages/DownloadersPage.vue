<template>
  <div>
    <div class="tab-toolbar">
      <el-button :loading="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</el-button>
      <el-button type="primary" @click="openCreate"><el-icon><Plus /></el-icon>添加下载器</el-button>
    </div>

    <div v-loading="loading" class="downloader-grid">
      <div v-for="d in list" :key="d.id" class="panel downloader-card">
        <div class="row-gap">
          <div class="dl-icon">{{ kindIcon[d.kind] }}</div>
          <div style="min-width:0;flex:1">
            <div class="row-gap">
              <strong>{{ d.name }}</strong>
              <el-tag v-if="d.is_default" size="small" type="success">默认</el-tag>
              <el-tag v-if="!d.enabled" size="small" type="info">已禁用</el-tag>
            </div>
            <div class="small muted wrap">{{ kindLabel[d.kind] || d.kind }} · {{ d.url }}</div>
          </div>
        </div>
        <div class="dl-meta">
          <span>保存根目录：{{ d.save_root || '跟随全局设置' }}</span>
          <span v-if="d.max_concurrent">同时下载：{{ d.max_concurrent }}</span>
          <span>密码：{{ d.has_password ? '已保存（不回显）' : '无' }}</span>
          <span v-if="d.delay_seconds">延迟：{{ d.delay_seconds }} 秒</span>
          <span v-if="d.auto_delete_completed">完成后自动删除任务（保留文件）</span>
          <span v-if="d.first_priority">优先下载首尾分块（qB）</span>
        </div>
        <div class="row-gap">
          <el-button size="small" @click="test(d)" :loading="testing === d.id">测试连接</el-button>
          <el-button size="small" @click="openEdit(d)">编辑</el-button>
          <el-button v-if="d.enabled && !d.is_default" size="small" @click="setDefault(d)">设为默认</el-button>
          <el-button size="small" type="danger" plain @click="remove(d)">删除</el-button>
          <span v-if="versions[d.id]" class="small" style="color:var(--brand)">{{ versions[d.id] }}</span>
        </div>
      </div>
      <div v-if="!list.length && !loading" class="panel empty-state" style="grid-column:1/-1">
        <el-icon class="icon"><Box /></el-icon>
        <div>尚未添加下载器，可在首次使用流程中跳过，之后再来配置。</div>
      </div>
    </div>

    <el-dialog v-model="dialogVisible" :title="editing ? '编辑下载器' : '添加下载器'" width="560px">
      <el-form label-width="112px">
        <el-form-item label="类型">
          <el-select v-model="form.kind" style="width:100%">
            <el-option label="qBittorrent" value="qbittorrent" />
            <el-option label="qBittorrent Enhanced Edition" value="qbittorrent_enhanced" />
            <el-option label="Transmission" value="transmission" />
            <el-option label="aria2" value="aria2" />
          </el-select>
        </el-form-item>
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="例如：客厅 NAS" /></el-form-item>
        <el-form-item label="地址">
          <el-input v-model="form.url" :placeholder="form.kind === 'aria2' ? 'http://127.0.0.1:6800' : 'http://127.0.0.1:8080'" />
        </el-form-item>
        <el-form-item v-if="form.kind !== 'aria2'" label="用户名"><el-input v-model="form.username" /></el-form-item>
        <el-form-item :label="form.kind === 'aria2' ? 'RPC 密钥' : '密码'">
          <el-input v-model="form.password" type="password" show-password :placeholder="editing ? '留空表示不修改' : ''" />
          <div class="small muted" style="margin-top:4px">密码只写，不会通过接口回显；数据库中使用 AES-GCM 加密。</div>
        </el-form-item>
        <el-form-item label="保存根目录">
          <el-input v-model="form.save_root" placeholder="同一目录在下载器中的绝对路径，留空跟随全局设置" />
        </el-form-item>
        <el-form-item label="同时下载上限">
          <el-input-number v-model="form.max_concurrent" :min="0" :max="100" controls-position="right" />
          <span class="small muted" style="margin-left:8px">0 表示使用下载器默认</span>
        </el-form-item>
        <el-form-item label="延迟下载">
          <el-input-number v-model="form.delay_seconds" :min="0" :max="86400" controls-position="right" />
          <span class="small muted" style="margin-left:8px">秒；0 表示立即推送</span>
        </el-form-item>
        <el-form-item label="自动清理任务">
          <el-switch v-model="form.auto_delete_completed" />
          <span class="small muted" style="margin-left:8px">完成后删除下载器任务，不删除文件</span>
        </el-form-item>
        <el-form-item v-if="form.kind.startsWith('qbittorrent')" label="首尾分块优先">
          <el-switch v-model="form.first_priority" />
          <span class="small muted" style="margin-left:8px">仅 qBittorrent；启用 firstLastPiecePrio</span>
        </el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
        <el-form-item label="设为默认"><el-switch :disabled="!form.enabled" v-model="form.is_default" /></el-form-item>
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
import { api } from '../api'
import { store } from '../store'

const list = ref([])
const loading = ref(false)
const saving = ref(false)
const testing = ref(0)
const versions = reactive({})
const dialogVisible = ref(false)
const editing = ref(null)
const kindIcon = { qbittorrent: 'qB', qbittorrent_enhanced: 'qBE', transmission: 'Tr', aria2: 'a2' }
const kindLabel = { qbittorrent: 'qBittorrent', qbittorrent_enhanced: 'qBittorrent Enhanced Edition', transmission: 'Transmission', aria2: 'aria2' }
const form = reactive(emptyForm())

function emptyForm() {
  return { kind: 'qbittorrent', name: '', url: '', username: '', password: '', save_root: '', max_concurrent: 0, delay_seconds: 0, auto_delete_completed: false, first_priority: false, enabled: true, is_default: false }
}
async function load() {
  loading.value = true
  try {
    list.value = await api.get('/downloaders')
    store.downloaders = list.value
  } catch (e) { ElMessage.error(e.message) } finally { loading.value = false }
}
function openCreate() {
  editing.value = null
  Object.assign(form, emptyForm())
  dialogVisible.value = true
}
function openEdit(d) {
  editing.value = d
  Object.assign(form, {
    kind: d.kind, name: d.name, url: d.url, username: d.username || '', password: '',
    save_root: d.save_root || '', max_concurrent: d.max_concurrent || 0,
    delay_seconds: d.delay_seconds || 0, auto_delete_completed: !!d.auto_delete_completed, first_priority: !!d.first_priority,
    enabled: d.enabled, is_default: d.is_default,
  })
  dialogVisible.value = true
}
async function save() {
  saving.value = true
  try {
    if (!form.enabled) form.is_default = false
    if (editing.value) {
      await api.put(`/downloaders/${editing.value.id}`, form)
      delete versions[editing.value.id]
    }
    else await api.post('/downloaders', form)
    ElMessage.success('已保存')
    dialogVisible.value = false
    load()
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function test(d) {
  testing.value = d.id
  try {
    const res = await api.post(`/downloaders/${d.id}/test`, {})
    versions[d.id] = res.version
    ElMessage.success(`连接成功：${res.version}`)
  } catch (e) { ElMessage.error(e.message) } finally { testing.value = 0 }
}
async function setDefault(d) {
  try { await api.post(`/downloaders/${d.id}/default`, {}); ElMessage.success('已设为默认'); load() } catch (e) { ElMessage.error(e.message) }
}
async function remove(d) {
  try {
    await ElMessageBox.confirm('删除实例不会删除远端任务与已下载文件。', '删除下载器', { type: 'warning' })
    await api.del(`/downloaders/${d.id}`)
    ElMessage.success('已删除')
    load()
  } catch (e) { if (e !== 'cancel') ElMessage.error(e.message || '已取消') }
}
onMounted(load)
</script>

<style scoped>
.downloader-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(340px, 100%), 1fr)); gap: 16px; }
.downloader-card { padding: 18px; display: flex; flex-direction: column; gap: 14px; }
.dl-icon {
  width: 46px; height: 46px; border-radius: 13px; display: grid; place-items: center;
  background: linear-gradient(135deg, var(--brand-soft), var(--accent-soft)); color: var(--brand-deep); font-weight: 800; border: 1px solid var(--line);
}
.dl-meta { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--muted); border-top: 1px solid var(--line); padding-top: 10px; }
</style>
