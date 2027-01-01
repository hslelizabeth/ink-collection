<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import StateBlock from '../components/StateBlock.vue'

const router = useRouter()
const loading = ref(true)
const error = ref('')
const works = ref([])
const q = ref('')
const calligrapher = ref('')
const script = ref('')
const year = ref('')
const sort = ref('last_written')
const heatYear = ref(String(new Date().getFullYear()))
const heatmap = ref([])
const heatLoading = ref(false)
const activeHeatCell = ref(null)
const heatTooltipStyle = ref({})

function showHeatTooltip(cell, event) {
  activeHeatCell.value = cell
  const rect = event.currentTarget.getBoundingClientRect()
  const parent = event.currentTarget.closest('.writing-panel').getBoundingClientRect()
  const center = rect.left - parent.left + rect.width / 2
  heatTooltipStyle.value = {
    left: `${Math.max(80, Math.min(center, parent.width - 80))}px`,
    top: `${rect.top - parent.top - 34}px`
  }
}
function hideHeatTooltip() { activeHeatCell.value = null }
function localDateKey(date) {
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

const calligraphers = computed(() => [...new Set(works.value.map(w => w.calligrapher).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')))
const scripts = computed(() => [...new Set(works.value.map(w => w.script).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')))
const years = ref([])
const displayYears = computed(() => years.value.length ? years.value : [String(new Date().getFullYear())])
const heatmapGrid = computed(() => {
  const map = new Map(heatmap.value.map(d => [d.date, d.count]))
  const year = Number(heatYear.value)
  const start = new Date(year, 0, 1)
  const end = new Date(year, 11, 31)
  const first = new Date(start)
  first.setDate(first.getDate() - (first.getDay() + 6) % 7)
  const columns = []
  for (let week = new Date(first); week <= end; week.setDate(week.getDate() + 7)) {
    const cells = []
    for (let day = 0; day < 7; day++) {
      const date = new Date(week)
      date.setDate(date.getDate() + day)
      const key = localDateKey(date)
      const inYear = date.getFullYear() === year
      const count = inYear ? (map.get(key) || 0) : 0
      cells.push({ date: key, count, level: count ? Math.min(count, 4) : 0, inYear, month: date.getMonth(), day: date.getDate() })
    }
    columns.push(cells)
  }
  return columns
})
const heatMonths = computed(() => {
  const months = []
  heatmapGrid.value.forEach((week, column) => {
    const first = week.find(cell => cell.inYear && cell.day === 1)
    if (first) months.push({ label: `${first.month + 1}月`, column })
  })
  return months
})

async function loadWorks() {
  loading.value = true
  error.value = ''
  try {
    const data = await api.listWorks({ q: q.value, calligrapher: calligrapher.value, script: script.value, year: year.value, sort: sort.value })
    works.value = data.list || []
    years.value = data.years || []
  } catch (e) { error.value = e.message || '作品加载失败' } finally { loading.value = false }
}
async function loadHeatmap() {
  heatLoading.value = true
  try { heatmap.value = (await api.getWorkHeatmap(heatYear.value)).days || [] } finally { heatLoading.value = false }
}
function selectHeatYear(selected) {
  if (heatYear.value === selected) return
  heatYear.value = selected
  loadHeatmap()
}
function search() { loadWorks() }
function openWork(id) { router.push(`/works/${id}`) }
function formatRange(w) { return w.first_date === w.last_date ? w.first_date : `${w.first_date} 至 ${w.last_date}` }
onMounted(async () => {
  await loadWorks()
  if (years.value.length && !years.value.includes(heatYear.value)) heatYear.value = years.value[0]
  await loadHeatmap()
})
</script>

<template>
  <StateBlock :loading="loading && !works.length" :error="error" @retry="loadWorks">
    <div class="works-page">
      <div class="works-head">
        <div><h2>作品集</h2><p>记录每一次落笔，也记录字与时间留下的痕迹。</p></div>
        <button class="btn" @click="router.push('/works/new')">+ 记录作品</button>
      </div>

      <div class="writing-panel">
        <div class="writing-panel-head">
          <h3>书写记录</h3>
          <div class="heat-year-tabs" role="tablist" aria-label="书写年份">
            <button v-for="y in displayYears" :key="y" type="button" role="tab" class="heat-year-tab" :class="{ active: heatYear === y }" :aria-selected="heatYear === y" @click="selectHeatYear(y)">{{ y }}</button>
          </div>
        </div>
        <div v-if="activeHeatCell" class="heat-tooltip" :style="heatTooltipStyle">{{ activeHeatCell.date }} · {{ activeHeatCell.count }} 张作品</div>
        <div class="heatmap-wrap" :class="{ loading: heatLoading }" @scroll="hideHeatTooltip">
          <div class="heatmap-shell" :style="{ '--heat-weeks': heatmapGrid.length }">
            <div class="heat-months"><span v-for="month in heatMonths" :key="month.label" :style="{ gridColumn: month.column + 2 }">{{ month.label }}</span></div>
            <div class="heatmap">
              <div class="heat-weekdays"><span>一</span><span>二</span><span>三</span><span>四</span><span>五</span><span>六</span><span>日</span></div>
              <div class="heat-weeks"><div v-for="(week, wi) in heatmapGrid" :key="wi" class="heat-week"><i v-for="cell in week" :key="cell.date" class="heat-cell" :class="`l${cell.level}`" @mouseenter="showHeatTooltip(cell, $event)" @mouseleave="hideHeatTooltip"></i></div></div>
            </div>
          </div>
        </div>
        <div class="heat-legend"><span>少</span><i></i><i></i><i></i><i></i><i></i><span>多</span></div>
      </div>

      <div class="works-search-row"><input v-model="q" class="works-search" placeholder="搜索作品、书家…" @keyup.enter="search"><button class="btn" @click="search">搜索</button></div>
      <div class="works-filters">
        <span class="filter-label">书家</span><span class="chip" :class="{ active: !calligrapher }" @click="calligrapher='';loadWorks()">全部</span><span v-for="v in calligraphers" :key="v" class="chip" :class="{ active: calligrapher === v }" @click="calligrapher=v;loadWorks()">{{ v }}</span>
        <span class="filter-label">书体</span><span class="chip" :class="{ active: !script }" @click="script='';loadWorks()">全部</span><span v-for="v in scripts" :key="v" class="chip" :class="{ active: script === v }" @click="script=v;loadWorks()">{{ v }}</span>
        <span class="filter-label">年份</span><span class="chip" :class="{ active: !year }" @click="year='';loadWorks()">全部</span><span v-for="v in years" :key="v" class="chip" :class="{ active: year === v }" @click="year=v;loadWorks()">{{ v }}</span>
        <span class="filter-label">排序</span><span class="chip" :class="{ active: sort === 'last_written' }" @click="sort='last_written';loadWorks()">最新书写 ↓</span><span class="chip" :class="{ active: sort === 'calligrapher' }" @click="sort='calligrapher';loadWorks()">书家</span><span class="chip" :class="{ active: sort === 'name' }" @click="sort='name';loadWorks()">作品名</span>
      </div>

      <div class="section-title"><h3>最新书写</h3><span class="more">共 {{ works.length }} 件作品</span></div>
      <div class="works-list">
        <article v-for="work in works" :key="work.id" class="work-card" @click="openWork(work.id)">
          <div v-if="work.cover_thumb_url || work.cover_url" class="work-cover"><img :src="work.cover_thumb_url || work.cover_url" :alt="`${work.name}封面`"></div>
          <h3>{{ work.name }}</h3><div class="work-meta"><span v-if="work.calligrapher" class="tag">{{ work.calligrapher }}</span><span v-if="work.script" class="tag">{{ work.script }}</span></div>
          <div class="work-dates"><b>最新书写 · {{ work.last_date || '—' }}</b><br>{{ formatRange(work) }} <span class="work-count">{{ work.record_count }} 次记录</span></div>
        </article>
      </div>
    </div>
  </StateBlock>
</template>
