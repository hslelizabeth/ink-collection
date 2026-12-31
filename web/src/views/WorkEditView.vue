<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'
import StateBlock from '../components/StateBlock.vue'
const route=useRoute(),router=useRouter(),work=ref(null),loading=ref(true),error=ref(''),saving=ref(false)
onMounted(async()=>{try{work.value=await api.getWork(route.params.id)}catch(e){error.value=e.message}finally{loading.value=false}})
async function save(){saving.value=true;try{await api.updateWork(route.params.id,work.value);router.replace(`/works/${route.params.id}`)}catch(e){error.value=e.message}finally{saving.value=false}}
async function deleteWork(){if(!confirm(`确定删除作品「${work.value.name}」及全部书写记录吗？`))return;try{await api.deleteWork(route.params.id);router.replace('/works')}catch(e){error.value=e.message}}
</script>
<template><StateBlock :loading="loading" :error="error"><template v-if="work"><div class="crumb"><router-link to="/works">作品集</router-link> / <b>编辑作品</b></div><div class="panel work-form-panel"><h3>编辑作品</h3><div class="form-grid"><div class="form-item"><label>书家</label><input v-model="work.calligrapher"></div><div class="form-item"><label>书体</label><input v-model="work.script"></div><div class="form-item full"><label>作品名称</label><input v-model="work.name"></div><div class="form-item full"><label>作品备注</label><textarea rows="4" v-model="work.note"></textarea></div></div><div v-if="error" class="login-error">{{error}}</div><div class="form-actions"><button class="btn" :disabled="saving" @click="save">保存作品</button><button class="btn ghost" @click="router.back()">取消</button><span class="spacer"></span><button class="btn danger" @click="deleteWork">删除作品</button></div></div></template></StateBlock></template>
