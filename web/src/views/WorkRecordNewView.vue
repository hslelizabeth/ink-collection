<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import { showToast } from '../store.js'

const route = useRoute()
const router = useRouter()
const work = ref(null)
const form = ref({
  written_date: new Date().toISOString().slice(0, 10),
  version: '',
  note: ''
})
const existingImages = ref([])
const newFiles = ref([])
const loading = ref(true)
const error = ref('')
const saving = ref(false)
const isEdit = computed(() => Boolean(route.params.recordId))
const pageTitle = computed(() => isEdit.value ? '编辑书写记录' : '增加书写记录')

onMounted(async () => {
  try {
    work.value = await api.getWork(route.params.workId)
    if (isEdit.value) {
      const record = work.value.records.find(r => String(r.id) === String(route.params.recordId))
      if (!record) throw new Error('书写记录不存在')
      form.value = {
        written_date: record.written_date,
        version: record.version || '',
        note: record.note || ''
      }
      existingImages.value = record.images || []
    }
  } catch (e) {
    error.value = e.message || '加载失败'
  } finally {
    loading.value = false
  }
})

function onPickImages(e) {
  for (const file of e.target.files || []) {
    newFiles.value.push({ file, preview: URL.createObjectURL(file) })
  }
  e.target.value = ''
}

function removeNewFile(index) {
  URL.revokeObjectURL(newFiles.value[index].preview)
  newFiles.value.splice(index, 1)
}

onBeforeUnmount(() => {
  for (const item of newFiles.value) URL.revokeObjectURL(item.preview)
})

async function onDeleteImage(image) {
  if (!confirm('确定删除这张图片吗？')) return
  try {
    await api.deleteWorkRecordImage(image.id)
    existingImages.value = existingImages.value.filter(x => x.id !== image.id)
    showToast('图片已删除')
  } catch (e) {
    error.value = e.message || '删除失败'
  }
}

async function onSetCover(image) {
  try {
    await api.setWorkRecordCover(route.params.recordId, image.id)
    existingImages.value = [image, ...existingImages.value.filter(x => x.id !== image.id)]
    showToast('已设为封面')
  } catch (e) {
    error.value = e.message || '设置失败'
  }
}

async function removeRecord() {
  if (!isEdit.value || saving.value) return
  if (!confirm(`确定删除 ${form.value.written_date} 这条书写记录及其全部图片吗？`)) return
  saving.value = true
  error.value = ''
  try {
    await api.deleteWorkRecord(route.params.recordId)
    showToast('书写记录已删除')
    router.replace(`/works/${route.params.workId}`)
  } catch (e) {
    error.value = e.message || '删除失败'
  } finally {
    saving.value = false
  }
}

async function save() {
  if (loading.value || !work.value) return
  if (!form.value.written_date) { error.value = '请选择书写日期'; return }
  if (!isEdit.value && !newFiles.value.length) { error.value = '请选择至少一张书写图片'; return }
  saving.value = true
  error.value = ''
  try {
    let recordId = route.params.recordId
    if (isEdit.value) {
      await api.updateWorkRecord(recordId, form.value)
    } else {
      const r = await api.addWorkRecord(route.params.workId, form.value)
      recordId = r.id
    }
    if (newFiles.value.length) {
      try {
        await api.uploadWorkRecordImages(recordId, newFiles.value.map(x => x.file))
      } catch {
        showToast('书写记录已保存，但部分图片上传失败')
        router.replace(`/works/${route.params.workId}`)
        return
      }
    }
    router.replace(`/works/${route.params.workId}`)
  } catch (e) {
    error.value = e.message || '保存失败'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="work-new">
    <div class="crumb">
      <router-link to="/works">作品集</router-link> /
      <router-link v-if="work" :to="`/works/${work.id}`">{{ work.name }}</router-link> /
      <b>{{ pageTitle }}</b>
    </div>
    <div class="panel work-form-panel">
      <h3>{{ pageTitle }}</h3>
      <p class="editor-hint">{{ work?.name }} · {{ work?.calligrapher || '未填写书家' }} · {{ work?.script || '未填写书体' }}</p>
      <div class="form-grid">
        <div class="form-item">
          <label>书写日期</label>
          <input type="date" v-model="form.written_date">
        </div>
        <div class="form-item">
          <label>版本说明</label>
          <input v-model="form.version" placeholder="如：第四稿">
        </div>
        <div class="form-item full">
          <label>书写笔记</label>
          <textarea rows="4" v-model="form.note" placeholder="记录本次书写…"></textarea>
        </div>
        <div class="form-item full">
          <label>书写图片（{{ isEdit ? '可增删' : '必填，可多张' }}）</label>
          <div v-if="existingImages.length" class="img-list" style="margin-bottom:12px">
            <div v-for="(image, index) in existingImages" :key="image.id" class="img-cell">
              <div class="box">
                <img :src="image.thumb_url" alt="书写图片">
                <span v-if="index === 0" class="cover-flag">封面</span>
              </div>
              <div class="ops">
                <button v-if="index > 0" type="button" :disabled="saving" @click="onSetCover(image)">设封面</button>
                <button type="button" :disabled="saving" @click="onDeleteImage(image)">删除</button>
              </div>
            </div>
          </div>
          <div v-if="newFiles.length" class="img-list" style="margin-bottom:12px">
            <div v-for="(item, index) in newFiles" :key="index" class="img-cell">
              <div class="box"><img :src="item.preview" alt="待上传预览"></div>
              <div class="ops"><button type="button" @click="removeNewFile(index)">移除</button></div>
            </div>
          </div>
          <label class="upload">
            点击选择图片（保存后自动上传）
            <input type="file" accept=".jpg,.jpeg,.png,.webp" multiple hidden :disabled="saving" @change="onPickImages">
          </label>
        </div>
      </div>
      <div v-if="error" class="login-error">{{ error }}</div>
      <div class="form-actions">
        <button class="btn" :disabled="saving || loading" @click="save">{{ saving ? '保存中…' : '保存记录' }}</button>
        <button class="btn ghost" :disabled="saving" @click="router.back()">取消</button>
        <template v-if="isEdit">
          <span class="spacer"></span>
          <button class="btn danger" :disabled="saving" @click="removeRecord">删除记录</button>
        </template>
      </div>
    </div>
  </div>
</template>
