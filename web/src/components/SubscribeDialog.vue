<template>
  <el-dialog v-model="visible" width="720px" title="订阅设置" append-to-body destroy-on-close>
    <el-alert v-if="store.status.save_root_set === false" type="warning" :closable="false" show-icon style="margin-bottom:14px">
      尚未设置保存根目录，请先在「设置」中完成目录授权与选择。
    </el-alert>
    <el-form label-width="104px" label-position="right">
      <el-form-item label="订阅模式">
        <el-radio-group v-model="form.mode">
          <el-radio-button label="bangumi_subgroup">番组 + 字幕组</el-radio-button>
          <el-radio-button label="keyword">关键词</el-radio-button>
          <el-radio-button label="custom_url">自定义 RSS</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item v-if="form.mode === 'bangumi_subgroup'" label="订阅源">
        <el-select v-model="form.source_id" style="width:100%">
          <el-option v-for="s in sourceOptions" :key="s.value" :label="s.label" :value="s.value" />
        </el-select>
      </el-form-item>
      <el-form-item v-if="form.mode === 'keyword'" label="关键词">
        <el-input v-model="form.keyword" placeholder="番名或关键词">
          <template #append>
            <el-select v-model="form.source_id" style="width:130px">
              <el-option label="Mikan" value="mikan" />
              <el-option label="bangumi.moe" value="bangumi_moe" />
              <el-option label="dmhy" value="dmhy" />
              <el-option label="Nyaa" value="nyaa" />
            </el-select>
          </template>
        </el-input>
      </el-form-item>
      <el-form-item v-if="form.mode === 'custom_url'" label="RSS 地址">
        <el-input v-model="form.url" placeholder="https://example.com/feed.xml" />
      </el-form-item>
      <el-form-item v-if="form.mode === 'bangumi_subgroup'" label="字幕组">
        <el-select
          v-model="form.subgroup_keys"
          multiple
          filterable
          style="width:100%"
          :placeholder="form.source_id === 'mikan' ? '请选择 Mikan 字幕组' : '可留空，按番名匹配'"
          @remove-tag="removeSubgroup"
        >
          <el-option v-for="sg in subgroupOptions" :key="sg.subgroup_key" :label="sg.name" :value="sg.subgroup_key" />
        </el-select>
        <div class="small muted" style="margin-top:6px">
          Mikan 必须至少选择一个字幕组；多个字幕组按顺序优先，界面中选择顺序即优先级。
        </div>
      </el-form-item>
      <el-form-item label="保存模板">
        <el-select v-model="form.save_template" allow-create filterable style="width:100%" @change="previewTemplate">
          <el-option v-for="t in store.templates" :key="t.template" :label="`${t.name}  ·  ${t.template}`" :value="t.template" />
        </el-select>
        <div class="template-preview" style="margin-top:8px">预览：{{ templatePreview || '—' }}</div>
      </el-form-item>
      <el-form-item label="回填策略">
        <el-radio-group v-model="form.backfill_policy">
          <el-radio label="none">不回填</el-radio>
          <el-radio label="latest">只下最新一集</el-radio>
          <el-radio label="all">全部已播集</el-radio>
        </el-radio-group>
        <el-checkbox v-if="form.backfill_policy === 'all'" v-model="form.backfill_confirmed" style="margin-left:12px">确认回填全部</el-checkbox>
      </el-form-item>
      <el-form-item label="下载器">
        <el-select v-model="form.downloader_id" clearable placeholder="跟随默认" style="width:100%">
          <el-option v-for="d in store.downloaders" :key="d.id" :label="`${d.name} (${d.kind})${d.is_default ? ' · 默认' : ''}`" :value="d.id" />
        </el-select>
      </el-form-item>
      <el-form-item label="过滤规则">
        <div style="width:100%">
          <div class="row-gap" style="margin-bottom:8px">
            <span class="small muted">分辨率</span>
            <el-checkbox-group v-model="form.filters.resolutions">
              <el-checkbox label="1080p">1080p</el-checkbox>
              <el-checkbox label="2160p">2160p</el-checkbox>
              <el-checkbox label="720p">720p</el-checkbox>
            </el-checkbox-group>
            <span class="small muted" style="margin-left:8px">字幕</span>
            <el-select v-model="form.filters.language" size="small" style="width:100px">
              <el-option label="不限" value="any" />
              <el-option label="简体" value="simplified" />
              <el-option label="繁体" value="traditional" />
              <el-option label="双语" value="bilingual" />
            </el-select>
          </div>
          <div class="row-gap" style="margin-bottom:8px">
            <el-checkbox v-model="form.filters.allow_batch">允许合集</el-checkbox>
            <el-checkbox v-model="form.filters.skip_half_episode">跳过 .5 集</el-checkbox>
            <el-checkbox v-model="form.filters.latest_only">只下载最新集</el-checkbox>
            <span class="small muted">起始集数</span>
            <el-input-number v-model="form.start_episode" :min="0" :step="1" size="small" controls-position="right" style="width:100px" />
            <span class="small muted">摸鱼天数</span>
            <el-input-number v-model="form.filters.fish_days" :min="7" :max="365" size="small" controls-position="right" style="width:110px" />
          </div>
          <div class="row-gap" style="margin-bottom:8px">
            <span class="small muted">集数偏移</span>
            <el-select v-model="form.filters.episode_offset_auto" size="small" style="width:150px">
              <el-option label="自动从 1 开始" value="from_one" />
              <el-option label="跟随正篇编号" value="bangumi" />
            </el-select>
            <el-input-number v-if="form.filters.episode_offset_auto === 'bangumi'" v-model="form.filters.episode_offset" :min="0" :step="1" size="small" controls-position="right" style="width:110px" />
            <span class="small muted">自动：按当前季话数把绝对集数换算为 1 开始</span>
          </div>
          <el-row :gutter="10">
            <el-col :span="12">
              <div class="small muted">包含规则（每行一条正则，全部满足）</div>
              <el-input v-model="form.includeText" type="textarea" :rows="2" placeholder="WebRip" />
            </el-col>
            <el-col :span="12">
              <div class="small muted">排除规则（每行一条正则，命中即过滤）</div>
              <el-input v-model="form.excludeText" type="textarea" :rows="2" placeholder="(?i)hevc" />
            </el-col>
          </el-row>
          <el-row :gutter="10" style="margin-top:8px">
            <el-col :span="12">
              <div class="small muted">全局排除（每行一条正则）</div>
              <el-input v-model="form.globalExcludeText" type="textarea" :rows="2" placeholder="(?i)预告" />
            </el-col>
            <el-col :span="12">
              <div class="small muted">字幕组限定规则（组名:正则，每行一条）</div>
              <el-input v-model="form.subgroupRulesText" type="textarea" :rows="2" placeholder="LoliHouse:(?i)hevc" />
            </el-col>
          </el-row>
        </div>
      </el-form-item>
      <el-form-item label="通知">
        <el-switch v-model="form.notify_enabled" />
        <span class="small muted" style="margin-left:8px">关闭后跳过该订阅的通知与后处理</span>
      </el-form-item>
      <el-form-item label="标签">
        <el-select v-model="form.tags" multiple filterable allow-create default-first-option style="width:100%" placeholder="可留空">
          <el-option label="新番" value="新番" />
        </el-select>
      </el-form-item>
      <el-form-item label="剧场版目录">
        <el-input v-model="form.movie_root" placeholder="留空使用设置中的剧场版目录" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit">创建订阅</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'
import { store } from '../store'

const props = defineProps({ modelValue: Boolean, anime: Object, initialSubgroup: String })
const emit = defineEmits(['update:modelValue', 'subscribed'])
const visible = computed({ get: () => props.modelValue, set: (v) => emit('update:modelValue', v) })
const saving = ref(false)
const templatePreview = ref('')
const form = reactive(defaultForm())

function defaultForm() {
  return {
    mode: 'bangumi_subgroup',
    source_id: 'mikan',
    keyword: '',
    url: '',
    subgroup_keys: [],
    save_template: store.settings.default_template || '${title}/Season ${seasonFormat}',
    backfill_policy: 'latest',
    backfill_confirmed: false,
    notify_enabled: true,
    downloader_id: null,
    movie_root: '',
    tags: [],
    start_episode: 0,
    includeText: '',
    excludeText: '',
    globalExcludeText: '',
    subgroupRulesText: '',
    filters: {
      resolutions: ['1080p'],
      language: 'any',
      allow_batch: false,
      skip_half_episode: true,
      latest_only: false,
      episode_offset_auto: 'from_one',
      episode_offset: 0,
      fish_days: 30,
      include: [],
      exclude: [],
      subgroup_rules: [],
      global_exclude: [],
    },
  }
}

const subgroupOptions = computed(() => (props.anime?.subgroups || []).filter((s) => s.source === 'mikan'))
const sourceOptions = computed(() => {
  const out = []
  if (props.anime?.mikan_bangumi_id) out.push({ value: 'mikan', label: 'Mikan（主源）' })
  out.push({ value: 'bangumi_moe', label: 'bangumi.moe（备用源）' })
  if (!out.length) out.push({ value: 'bangumi_moe', label: 'bangumi.moe' })
  return out
})

function reset() {
  Object.assign(form, defaultForm())
  form.source_id = sourceOptions.value[0]?.value || 'mikan'
  form.save_template = store.settings.default_template || '${title}/Season ${seasonFormat}'
  const mikanSubs = subgroupOptions.value
  const preferred = mikanSubs.find((sg) => sg.subgroup_key === props.initialSubgroup)
  form.subgroup_keys = preferred ? [preferred.subgroup_key] : []
  if (!mikanSubs.length) {
    form.mode = 'keyword'
    form.keyword = props.anime?.title_cn || props.anime?.title || ''
  }
  previewTemplate()
}

function removeSubgroup(key) {
  form.subgroup_keys = form.subgroup_keys.filter((item) => item !== key)
}

async function previewTemplate() {
  if (!props.anime) return
  const selected = subgroupOptions.value.find((sg) => sg.subgroup_key === form.subgroup_keys[0])
  try {
    const res = await api.post('/templates/preview', {
      template: form.save_template,
      anime_id: props.anime.id,
      episode: 10,
      subgroup: selected?.name || '',
    })
    templatePreview.value = res.path
  } catch { templatePreview.value = '' }
}

async function submit() {
  if (store.status.save_root_set == null) await store.refreshGlobal()
  if (store.status.save_root_set == null) {
    ElMessage.warning('无法读取保存目录，请稍后重试')
    return
  }
  if (!store.status.save_root_set) {
    ElMessage.warning('请先在设置中设置保存根目录')
    return
  }
  if (form.mode === 'bangumi_subgroup' && form.source_id === 'mikan' && !form.subgroup_keys.length) {
    ElMessage.warning('Mikan 订阅请至少选择一个字幕组')
    return
  }
  if (form.backfill_policy === 'all' && !form.backfill_confirmed) {
    ElMessage.warning('回填全部已播集需要先勾选确认')
    return
  }
  saving.value = true
  try {
    const params = {}
    if (form.mode === 'keyword') params.keyword = form.keyword
    if (form.mode === 'custom_url') params.url = form.url
    if (props.anime?.moe_tag_id) params.moe_tag_id = props.anime.moe_tag_id
    const filters = {
      ...form.filters,
      include: form.includeText.split('\n').map((x) => x.trim()).filter(Boolean),
      exclude: form.excludeText.split('\n').map((x) => x.trim()).filter(Boolean),
      global_exclude: form.globalExcludeText.split('\n').map((x) => x.trim()).filter(Boolean),
      subgroup_rules: form.subgroupRulesText.split('\n').map((x) => x.trim()).filter(Boolean),
      start_episode: form.start_episode > 0 ? form.start_episode : null,
      exclude_batch: !form.filters.allow_batch,
    }
    const body = {
      anime_id: props.anime?.id,
      title: props.anime?.title_cn || props.anime?.title,
      mode: form.mode,
      source_id: form.mode === 'custom_url' ? 'custom' : form.source_id,
      subgroup_keys: form.mode === 'bangumi_subgroup' ? form.subgroup_keys : [],
      params,
      filters,
      save_template: form.save_template,
      movie_root: form.movie_root,
      downloader_id: form.downloader_id || null,
      tags: form.tags,
      backfill_policy: form.backfill_policy,
      backfill_confirmed: form.backfill_confirmed,
      notify_enabled: form.notify_enabled,
    }
    await api.post('/subscriptions', body)
    ElMessage.success('订阅创建成功')
    emit('subscribed')
    visible.value = false
  } catch (e) {
    if (e.status === 409) ElMessage.warning('已存在相同的订阅')
    else ElMessage.error(e.message)
  } finally { saving.value = false }
}

watch(() => [props.modelValue, props.anime?.id, props.initialSubgroup], ([v]) => { if (v) { reset() } })
watch(() => form.save_template, previewTemplate)
watch(() => form.source_id, (v) => {
  if (v !== 'mikan') form.subgroup_keys = []
})
onMounted(() => { if (!store.loaded) store.refreshGlobal() })
</script>
