import { createRouter, createWebHistory } from 'vue-router'
import { checkAdminAuth } from './auth.js'

const routes = [
  { path: '/', name: 'home', component: () => import('./views/HomeView.vue') },
  { path: '/c/:key', name: 'category', component: () => import('./views/CategoryView.vue') },
  { path: '/works', name: 'works', component: () => import('./views/WorksView.vue') },
  { path: '/works/new', name: 'work-new', component: () => import('./views/WorkNewView.vue'), meta: { requiresAuth: true } },
  { path: '/works/:id(\\d+)', name: 'work-detail', component: () => import('./views/WorkDetailView.vue') },
  { path: '/works/:id(\\d+)/edit', name: 'work-edit', component: () => import('./views/WorkEditView.vue'), meta: { requiresAuth: true } },
  { path: '/works/:workId(\\d+)/record/new', name: 'work-record-new', component: () => import('./views/WorkRecordNewView.vue'), meta: { requiresAuth: true } },
  { path: '/works/:workId(\\d+)/record/:recordId(\\d+)/edit', name: 'work-record-edit', component: () => import('./views/WorkRecordNewView.vue'), meta: { requiresAuth: true } },
  { path: '/item/new', name: 'item-new', component: () => import('./views/ItemFormView.vue'), meta: { requiresAuth: true } },
  { path: '/item/:id(\\d+)', name: 'item-detail', component: () => import('./views/ItemDetailView.vue') },
  { path: '/item/:id(\\d+)/edit', name: 'item-edit', component: () => import('./views/ItemFormView.vue'), meta: { requiresAuth: true } },
  { path: '/admin/login', name: 'admin-login', component: () => import('./views/AdminLoginView.vue') },
  { path: '/admin', name: 'admin', component: () => import('./views/AdminView.vue'), meta: { requiresAuth: true } },
  { path: '/:pathMatch(.*)*', redirect: '/' }
]

export const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 })
})

router.beforeEach(async (to) => {
  if (!to.meta.requiresAuth) return true
  if (await checkAdminAuth()) return true
  return { name: 'admin-login', query: { redirect: to.fullPath } }
})
