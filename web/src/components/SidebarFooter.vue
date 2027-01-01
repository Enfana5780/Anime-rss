<template>
  <div class="sidebar-foot" :class="{ compact: collapsed }">
    <div class="foot-row">
      <el-tooltip :content="saveText" placement="right">
        <button
          v-if="store.status.save_root_set != null"
          type="button"
          class="foot-status"
          :class="saveRootSet ? 'ok' : 'warn'"
          @click="openSettings"
        >
          <el-icon><FolderOpened v-if="saveRootSet" /><Warning v-else /></el-icon>
          <span v-if="!collapsed">{{ saveText }}</span>
        </button>
      </el-tooltip>
      <el-tooltip content="刷新全局状态" placement="right">
        <el-button text circle class="foot-refresh" :loading="refreshing" @click="refresh">
          <el-icon><Refresh /></el-icon>
        </el-button>
      </el-tooltip>
    </div>
    <div class="foot-meta">
      <span v-if="!collapsed" class="foot-version">v{{ store.app.version || '0.5.1' }}</span>
      <el-tooltip content="GitHub 仓库" placement="right">
        <a
          class="github-link"
          href="https://github.com/Enfana5780/anime-rss"
          target="_blank"
          rel="noopener noreferrer"
          aria-label="GitHub 仓库"
        >
          <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true">
            <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z" />
          </svg>
        </a>
      </el-tooltip>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useRouter } from 'vue-router'
import { store } from '../store'

defineProps({ collapsed: Boolean })

const router = useRouter()
const refreshing = ref(false)
const saveRootSet = computed(() => !!store.status?.save_root_set)
const saveText = computed(() => (saveRootSet.value ? '保存目录已设置' : '保存目录未设置'))

function openSettings() {
  router.push('/settings')
}

async function refresh() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await store.refreshGlobal()
    if (!store.loaded) ElMessage.warning('部分信息未能刷新，已保留上次读取的设置')
    else ElMessage.success('全局状态已刷新')
  } finally {
    refreshing.value = false
  }
}
</script>
