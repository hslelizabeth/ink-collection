<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import StateBlock from '../components/StateBlock.vue'
import CatIcon from '../components/CatIcon.vue'
import { adminAuth, checkAdminAuth } from '../auth.js'

const route = useRoute()
const router = useRouter()
const work = ref(null)
const loading = ref(true)
const error = ref('')
const lightboxUrl = ref('')

async function load() {
  try { work.value = await api.getWork(route.params.id) }
  catch (e) { error.value = e.message || '作品加载失败' }
  finally { loading.value = false }
}
async function ensureAdmin() {
  if (adminAuth.authenticated) return true
  if (await checkAdminAuth()) return true
  router.push({ name: 'admin-login', query: { redirect: route.fullPath } })
  return false
}
async function deleteRecord(record) {
  if (!(await ensureAdmin())) return
  if (!confirm(`确定删除 ${record.written_date} 这条创作记录吗？`)) return
  try { await api.deleteWorkRecord(record.id); await load() } catch (e) { error.value = e.message || '删除失败' }
}
async function deleteWork() {
  if (!(await ensureAdmin())) return
  if (!confirm(`确定删除作品「${work.value.name}」及全部创作记录吗？`)) return
  try { await api.deleteWork(work.value.id); router.replace('/works') } catch (e) { error.value = e.message || '删除失败' }
}
onMounted(load)
</script>

<template>
  <StateBlock :loading="loading" :error="error" @retry="load">
    <template v-if="work">
      <div class="crumb"><router-link to="/works">作品集</router-link> / <b>{{ work.name }}</b></div>
      <div class="work-detail-head">
        <div><h2>{{ work.name }}</h2><div class="work-meta"><span v-if="work.calligrapher" class="tag">{{ work.calligrapher }}</span><span v-if="work.script" class="tag">{{ work.script }}</span></div></div>
        <div class="work-head-actions"><button class="btn ghost" @click="router.push(`/works/${work.id}/edit`)">编辑作品</button></div>
      </div>
      <div class="work-detail-grid">
        <div class="panel"><h3>作品信息</h3><div class="d-fields"><div class="d-field"><span>书家</span><b>{{ work.calligrapher || '—' }}</b></div><div class="d-field"><span>书体</span><b>{{ work.script || '—' }}</b></div><div class="d-field"><span>首次记录</span><b>{{ work.records.at(-1)?.written_date || '—' }}</b></div><div class="d-field"><span>最近更新</span><b>{{ work.records[0]?.written_date || '—' }}</b></div><div class="d-field"><span>记录次数</span><b>{{ work.records.length }} 次</b></div></div></div>
        <div class="panel work-note-panel"><h3>作品备注</h3><p>{{ work.note || '暂无作品备注' }}</p></div>
      </div>
      <div class="section-title"><h3>创作记录</h3><button class="btn" @click="router.push(`/works/${work.id}/record/new`)">增加创作记录</button></div>
      <div class="work-timeline">
        <div v-for="r in work.records" :key="r.id" class="timeline-item"><time>{{ r.written_date }}</time><div class="record-thumb" @click="r.images?.[0] && (lightboxUrl = r.images[0].url)"><img v-if="r.images?.[0]" :src="r.images[0].thumb_url" alt="作品缩略图"><CatIcon v-else name="brush" /></div><div><b>{{ r.version || '创作记录' }}</b><p>{{ r.note || '暂无创作笔记' }}</p></div><button class="btn danger" @click="deleteRecord(r)">删除</button></div>
      </div>
    </template>
  </StateBlock>
  <div v-if="lightboxUrl" class="lightbox" @click="lightboxUrl = ''"><img :src="lightboxUrl" alt="作品图片"></div>
</template>
