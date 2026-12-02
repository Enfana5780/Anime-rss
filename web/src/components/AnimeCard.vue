<template>
  <div class="anime-card" @click="$emit('open', anime)">
    <div class="cover-wrap">
      <img v-if="!failed && anime.id" :src="coverURL(anime.id)" :alt="displayTitle" loading="lazy" @error="failed = true" />
      <div v-if="failed || !anime.id" class="cover-fallback">{{ displayTitle.slice(0, 1) }}</div>
      <div class="card-badges">
        <el-tag v-if="anime.subscribed" size="small" round>已订阅</el-tag>
        <el-tag v-else-if="anime.in_archive" size="small" type="info" round>已归档</el-tag>
        <el-tag v-if="anime.status !== 'airing' && anime.status !== 'archived'" size="small" :type="anime.status === 'finished' ? 'success' : 'warning'" round>
          {{ statusText[anime.status] || anime.status }}
        </el-tag>
      </div>
    </div>
    <div class="card-body">
      <div class="card-title" :title="displayTitle">{{ displayTitle }}</div>
      <div class="card-date">{{ anime.last_mikan_update || anime.air_start || '暂无更新信息' }}</div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { coverURL, statusText } from '../api'

const props = defineProps({ anime: { type: Object, required: true } })
defineEmits(['open'])
const failed = ref(false)
const displayTitle = computed(() => props.anime.title_cn || props.anime.title || props.anime.title_jp || '未命名番组')
</script>
