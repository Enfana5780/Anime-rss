<template>
  <el-container class="shell">
    <el-aside :width="collapsed ? '76px' : '232px'" class="sidebar" :class="{ collapsed }">
      <div class="brand" :class="{ compact: collapsed }">
        <img class="brand-mark" :src="appIcon" alt="Anime RSS" />
        <div v-if="!collapsed" class="brand-text">
          <strong>番剧订阅</strong>
          <span>Anime RSS</span>
        </div>
      </div>
      <el-menu
        :default-active="activeMenu"
        :collapse="collapsed"
        :collapse-transition="false"
        router
        class="nav-menu"
      >
        <el-menu-item v-for="item in navItems" :key="item.path" :index="item.path" @click="mobileOpen = false">
          <el-icon><component :is="item.icon" /></el-icon>
          <template #title>{{ item.label }}<span v-if="item.badge" class="nav-badge">{{ item.badge }}</span></template>
        </el-menu-item>
      </el-menu>
      <SidebarFooter :collapsed="collapsed" />
      <el-button class="collapse-btn" text @click="collapsed = !collapsed">
        <el-icon><Expand v-if="collapsed" /><Fold v-else /></el-icon>
      </el-button>
    </el-aside>

    <el-container class="content">
      <el-main class="main">
        <el-alert
          v-if="store.loaded && !store.status.save_root_set"
          class="setup-alert"
          type="warning"
          :closable="false"
          show-icon
        >
          <template #title>
            使用前请先在飞牛应用设置中授权文件夹，然后在「设置」里选择保存根目录
          </template>
          <template #default>
            <el-button type="primary" size="small" @click="$router.push('/settings')">去设置</el-button>
          </template>
        </el-alert>
        <router-view :key="route.path" />
      </el-main>
    </el-container>
  </el-container>

  <el-button class="mobile-fab" text circle aria-label="打开菜单" @click="mobileOpen = true">
    <el-icon><Menu /></el-icon>
  </el-button>

  <el-drawer v-model="mobileOpen" direction="ltr" size="260px" :with-header="false" class="mobile-drawer">
    <div class="brand">
      <img class="brand-mark" :src="appIcon" alt="Anime RSS" />
      <div class="brand-text"><strong>番剧订阅</strong><span>Anime RSS</span></div>
    </div>
    <el-menu :default-active="activeMenu" router class="nav-menu">
      <el-menu-item v-for="item in navItems" :key="item.path" :index="item.path" @click="mobileOpen = false">
        <el-icon><component :is="item.icon" /></el-icon>
        <template #title>{{ item.label }}</template>
      </el-menu-item>
    </el-menu>
    <SidebarFooter />
  </el-drawer>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { store } from './store'
import SidebarFooter from './components/SidebarFooter.vue'
import appIcon from './assets/app-icon.png'
import { applyTheme } from './theme'

const route = useRoute()
const collapsed = ref(false)
const mobileOpen = ref(false)

const navItems = [
  { path: '/season', label: '新番周表', icon: 'Calendar' },
  { path: '/movies', label: '剧场版 · OVA · SP', icon: 'Film' },
  { path: '/search', label: '检索', icon: 'Search' },
  { path: '/subscriptions', label: '我的订阅', icon: 'Star' },
  { path: '/downloads', label: '下载记录', icon: 'Download' },
  { path: '/settings', label: '设置', icon: 'Setting' },
]

const activeMenu = computed(() => route.path)

watch(
  () => store.settings?.theme,
  (theme) => {
    if (theme) applyTheme(theme)
  },
  { immediate: true },
)

onMounted(() => {
  if (!store.loaded) store.refreshGlobal()
})
</script>
