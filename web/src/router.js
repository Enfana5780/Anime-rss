import { createRouter, createWebHistory } from 'vue-router'
import SeasonPage from './pages/SeasonPage.vue'
import MoviesPage from './pages/MoviesPage.vue'
import SearchPage from './pages/SearchPage.vue'
import SubscriptionsPage from './pages/SubscriptionsPage.vue'
import DownloadsPage from './pages/DownloadsPage.vue'
import SettingsPage from './pages/SettingsPage.vue'

const routes = [
  { path: '/', redirect: '/season' },
  { path: '/season', component: SeasonPage, meta: { title: '新番周表' } },
  { path: '/movies', component: MoviesPage, meta: { title: '剧场版 · OVA · SP' } },
  { path: '/search', component: SearchPage, meta: { title: '检索' } },
  { path: '/subscriptions', component: SubscriptionsPage, meta: { title: '我的订阅' } },
  { path: '/downloads', component: DownloadsPage, meta: { title: '下载记录' } },
  { path: '/sources', redirect: { path: '/settings', query: { tab: 'sources' } } },
  { path: '/downloaders', redirect: { path: '/settings', query: { tab: 'downloaders' } } },
  { path: '/proxy', redirect: { path: '/settings', query: { tab: 'proxy' } } },
  { path: '/notifications', redirect: { path: '/settings', query: { tab: 'notifications' } } },
  { path: '/settings', component: SettingsPage, meta: { title: '设置' } },
]

export default createRouter({
  history: createWebHistory('/app/animerss/'),
  routes,
})
