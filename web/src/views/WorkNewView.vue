<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import { adminAuth, checkAdminAuth } from '../auth.js'
const router = useRouter(); const form = ref({ calligrapher: '', script: '', name: '', written_date: new Date().toISOString().slice(0, 10), version: '', note: '' }); const file = ref(null)
const saving = ref(false)
const error = ref('')
async function save() {
  if (!adminAuth.authenticated && !(await checkAdminAuth())) {
    router.push({ name: 'admin-login', query: { redirect: '/works/new' } })
    return
  }
  if (!form.value.name.trim()) { error.value = '请填写作品名称'; return }
  if (!file.value) { error.value = '请选择一张创作图片'; return }
  saving.value = true
  try {
    const r = await api.createWork(form.value)
    await api.uploadWorkRecordImage(r.record_id, file.value)
    router.replace(`/works/${r.id}`)
  } catch (e) { error.value = e.message || '保存失败' }
  finally { saving.value = false }
}
</script>
<template><div class="work-new"><div class="crumb"><router-link to="/works">作品集</router-link> / <b>新增作品</b></div><div class="panel work-form-panel"><h3>记录一件新作品</h3><p class="editor-hint">相同书家、书体和作品名称会自动聚合到同一个作品详情页。</p><div class="form-grid"><div class="form-item"><label>书家</label><input v-model="form.calligrapher" placeholder="如：颜真卿"></div><div class="form-item"><label>书体</label><select v-model="form.script"><option value="">请选择书体</option><option>楷书</option><option>行书</option><option>隶书</option><option>篆书</option><option>草书</option></select></div><div class="form-item full"><label>作品名称</label><input v-model="form.name" placeholder="如：祭侄文稿"></div><div class="form-item"><label>书写日期</label><input type="date" v-model="form.written_date"></div><div class="form-item"><label>版本说明</label><input v-model="form.version" placeholder="如：第一稿"></div><div class="form-item full"><label>作品备注</label><textarea rows="3" v-model="form.note" placeholder="这件作品的长期备注…"></textarea></div><div class="form-item full"><label>创作图片（必填，仅一张）</label><label class="upload">{{ file ? '重新选择图片' : '点击选择作品图片' }}<input type="file" accept=".jpg,.jpeg,.png,.webp" hidden :disabled="saving" @change="file = $event.target.files[0]"></label><div v-if="file" class="file-hint">已选择：{{ file.name }}</div></div></div><div v-if="error" class="login-error">{{ error }}</div><div class="form-actions"><button class="btn" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存记录' }}</button><button class="btn ghost" @click="router.back()">取消</button></div></div></div></template>
