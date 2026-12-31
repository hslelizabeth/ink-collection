<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
const route=useRoute(), router=useRouter(); const work=ref(null); const form=ref({written_date:new Date().toISOString().slice(0,10),version:'',note:''}); const file = ref(null)
const error = ref('')
const saving = ref(false)
onMounted(async()=>{try{work.value=await api.getWork(route.params.workId)}catch(e){error.value=e.message}})
async function save() {
  if (!file.value) { error.value = '请选择一张创作图片'; return }
  saving.value = true
  try {
    const r = await api.addWorkRecord(route.params.workId, form.value)
    await api.uploadWorkRecordImage(r.id, file.value)
    router.replace(`/works/${route.params.workId}`)
  } catch (e) { error.value = e.message || '保存失败' }
  finally { saving.value = false }
}
</script>
<template><div class="work-new"><div class="crumb"><router-link to="/works">作品集</router-link> / <router-link v-if="work" :to="`/works/${work.id}`">{{work.name}}</router-link> / <b>增加创作记录</b></div><div class="panel work-form-panel"><h3>增加创作记录</h3><p class="editor-hint">{{work?.name}} · {{work?.calligrapher||'未填写书家'}} · {{work?.script||'未填写书体'}}</p><div class="form-grid"><div class="form-item"><label>书写日期</label><input type="date" v-model="form.written_date"></div><div class="form-item"><label>版本说明</label><input v-model="form.version" placeholder="如：第四稿"></div><div class="form-item full"><label>创作笔记</label><textarea rows="4" v-model="form.note" placeholder="记录本次书写…"></textarea></div><div class="form-item full"><label>创作图片（必填，仅一张）</label><label class="upload">{{ file ? '重新选择图片' : '点击选择图片' }}<input type="file" accept=".jpg,.jpeg,.png,.webp" hidden :disabled="saving" @change="file = $event.target.files[0]"></label><div v-if="file" class="file-hint">已选择：{{ file.name }}</div></div></div><div v-if="error" class="login-error">{{error}}</div><div class="form-actions"><button class="btn" :disabled="saving" @click="save">保存记录</button><button class="btn ghost" @click="router.back()">取消</button></div></div></div></template>
